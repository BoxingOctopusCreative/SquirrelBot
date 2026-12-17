package discord

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) ticketTranscript(item store.Ticket, closedBy, reason string, copyFiles bool) (string, []*confessionFile) {
	lines, note, files := b.ticketLines(item, copyFiles)
	return domain.FormatTicketTranscript(domain.TicketTranscript{
		Number: item.Number, ChannelName: item.ChannelName, ChannelPurpose: item.ChannelPurpose,
		OpenerName: item.OpenerName, Subject: item.Subject, Body: item.Body,
		ClosedBy: closedBy, Reason: reason, Note: note, Lines: lines,
	}), files
}

func (b *Bot) ticketLines(item store.Ticket, copyFiles bool) ([]string, string, []*confessionFile) {
	if item.ChannelID == "" {
		return nil, "The channel was already gone.", nil
	}
	messages, err := b.session.ChannelMessages(item.ChannelID, 100, "", "", "")
	if err != nil {
		b.log.Warn("ticket messages", "guild", item.GuildID, "channel", item.ChannelID, "err", err)
		return nil, "The channel messages could not be read.", nil
	}
	lines := make([]string, 0, len(messages))
	var files []*confessionFile
	used := map[string]int{}
	skipped := 0
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg == nil || msg.ID == item.ControlMessageID {
			continue
		}
		text := ticketMessageText(msg.Content, msg.Attachments)
		if text != "" {
			cleaned, err := domain.CleanTicketField(text, 4000, "", false)
			if err != nil || cleaned == "" {
				cleaned = "[message omitted]"
			}
			author := "unknown"
			if msg.Author != nil {
				author = clipName(display(msg.Author, msg.Member))
			}
			lines = append(lines, msg.Timestamp.UTC().Format("2006-01-02 15:04")+" "+author+": "+cleaned)
		}
		if !copyFiles {
			continue
		}
		for _, file := range msg.Attachments {
			if file == nil || file.URL == "" || file.Filename == "" {
				continue
			}
			if len(files) >= 9 || file.Size > maxConfessionBytes {
				skipped++
				continue
			}
			downloaded, err := b.downloadConfessionFile(fileRef{
				URL: file.URL, Name: file.Filename, ContentType: file.ContentType, Size: file.Size, Authorized: true,
			})
			if err != nil {
				skipped++
				continue
			}
			downloaded.Name = uniqueAttachmentName(downloaded.Name, used)
			files = append(files, downloaded)
		}
	}
	var notes []string
	if len(messages) == 100 {
		notes = append(notes, "This copy includes the latest 100 messages.")
	}
	if skipped > 0 {
		notes = append(notes, "Some files were too large or could not be copied.")
	}
	return lines, strings.Join(notes, " "), files
}

func ticketMessageText(content string, attachments []*discordgo.MessageAttachment) string {
	text := strings.TrimSpace(content)
	for _, file := range attachments {
		if file == nil || file.Filename == "" {
			continue
		}
		name := cleanAttachmentName(file.Filename)
		if text != "" {
			text += " "
		}
		text += "[file: " + name + "]"
	}
	return text
}

func (b *Bot) postTicketTranscript(channelID string, item store.Ticket, transcript string, files []*confessionFile) error {
	summary := fmt.Sprintf("Ticket %d is closed.\nOpened by %s.\nClosed by %s.\nReason: %s\nThe transcript is attached.",
		item.Number, item.OpenerName, item.ClosedByName, item.CloseReason)
	if len(files) > 0 {
		summary += "\nFiles from the ticket are attached too."
	}
	_, err := b.session.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content: summary,
		Files: []*discordgo.File{{
			Name:        fmt.Sprintf("ticket-%d.txt", item.Number),
			ContentType: "text/plain; charset=utf-8",
			Reader:      strings.NewReader(transcript),
		}},
		AllowedMentions: noMentions,
	})
	if err != nil {
		return err
	}
	if err := b.postTicketFiles(channelID, "Files from the ticket.", files); err != nil {
		b.log.Warn("ticket transcript files", "channel", channelID, "err", err)
	}
	return nil
}

func (b *Bot) downloadTicketFiles(refs []fileRef) ([]*confessionFile, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	if len(refs) > maxTicketFiles {
		return nil, errors.New("Attach up to 4 files.")
	}
	out := make([]*confessionFile, 0, len(refs))
	used := map[string]int{}
	for _, ref := range refs {
		file, err := b.downloadConfessionFile(ref)
		if err != nil {
			return nil, err
		}
		file.Name = uniqueAttachmentName(file.Name, used)
		out = append(out, file)
	}
	return out, nil
}

func (b *Bot) postTicketFiles(channelID, intro string, files []*confessionFile) error {
	batches := batchTicketFiles(files, maxConfessionBytes)
	for i, batch := range batches {
		content := ""
		if i == 0 {
			content = intro
		}
		uploads := make([]*discordgo.File, 0, len(batch))
		for _, file := range batch {
			uploads = append(uploads, &discordgo.File{
				Name:        file.Name,
				ContentType: file.ContentType,
				Reader:      bytes.NewReader(file.Data),
			})
		}
		_, err := b.session.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
			Content: content, Files: uploads, AllowedMentions: noMentions,
		})
		if err != nil {
			switch statusOf(err) {
			case 403:
				return errors.New("I need permission to send files in that channel.")
			case 404:
				return errors.New("I cannot see that channel.")
			default:
				return errors.New("Discord refused those files.")
			}
		}
	}
	return nil
}

func batchTicketFiles(files []*confessionFile, limit int) [][]*confessionFile {
	if limit <= 0 {
		limit = maxConfessionBytes
	}
	var batches [][]*confessionFile
	var batch []*confessionFile
	size := 0
	flush := func() {
		if len(batch) == 0 {
			return
		}
		batches = append(batches, batch)
		batch = nil
		size = 0
	}
	for _, file := range files {
		if file == nil || len(file.Data) == 0 {
			continue
		}
		n := len(file.Data)
		if len(batch) > 0 && size+n > limit {
			flush()
		}
		batch = append(batch, file)
		size += n
	}
	flush()
	return batches
}
