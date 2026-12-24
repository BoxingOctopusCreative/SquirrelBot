package discord

import (
	"context"
	"fmt"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) cacheMessage(m *discordgo.MessageCreate) {
	if m == nil || m.GuildID == "" || m.ID == "" || m.Author == nil {
		return
	}
	content := m.Content
	if m.Author.Bot {
		content = ""
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	if err := b.store.CacheMessage(ctx, store.CachedMessage{
		MessageID: m.ID,
		GuildID:   m.GuildID,
		ChannelID: m.ChannelID,
		AuthorID:  m.Author.ID,
		AuthorBot: m.Author.Bot,
		Content:   content,
	}); err != nil {
		b.log.Warn("cache message", "guild", m.GuildID, "message", m.ID, "err", err)
	}
}

func (b *Bot) onDelete(s *discordgo.Session, event *discordgo.MessageDelete) {
	if event.GuildID == "" {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	// Drop the copy first, so it goes even when the bot removed the message and nothing is logged.
	cached, cachedErr := b.store.PopCachedMessage(ctx, event.ID)
	if b.muted.seen(event.ID) {
		return
	}
	if b.restoreIntroButton(event.ChannelID, event.ID) {
		return
	}
	logs, err := b.store.GetLogConfig(ctx, event.GuildID)
	if err != nil || !logs.Enabled || !logs.MessageDelete {
		return
	}
	channel := b.logChannel(ctx, event.GuildID, logs.ChannelID)
	author := "Unknown"
	content := "(content was not cached)"
	source := event.BeforeDelete
	if source == nil {
		source = event.Message
	}
	if source != nil && source.Author != nil {
		if source.Author.Bot {
			return
		}
		author = "<@" + source.Author.ID + ">"
		if strings.TrimSpace(source.Content) != "" {
			content = trimLog(source.Content)
		}
	} else if cachedErr == nil {
		if cached.AuthorBot {
			return
		}
		if cached.AuthorID != "" {
			author = "<@" + cached.AuthorID + ">"
		}
		if strings.TrimSpace(cached.Content) != "" {
			content = trimLog(cached.Content)
		}
	} else if source != nil && strings.TrimSpace(source.Content) != "" {
		content = trimLog(source.Content)
	}
	b.sendLog(channel, &discordgo.MessageEmbed{
		Title:       "Message deleted",
		Description: fmt.Sprintf("%s in <#%s>\n%s", author, event.ChannelID, content),
		Color:       colorMist,
	})
}

func (b *Bot) onEdit(s *discordgo.Session, event *discordgo.MessageUpdate) {
	if event.GuildID == "" || event.Author != nil && event.Author.Bot {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	before := ""
	after := trimLog(event.Content)
	if event.BeforeUpdate != nil {
		before = trimLog(event.BeforeUpdate.Content)
		if event.BeforeUpdate.Author != nil && event.BeforeUpdate.Author.Bot {
			return
		}
	} else if cached, err := b.store.GetCachedMessage(ctx, event.ID); err == nil {
		if cached.AuthorBot {
			return
		}
		before = trimLog(cached.Content)
	}
	if event.ID != "" && event.Content != "" {
		if event.Author != nil {
			_ = b.store.CacheMessage(ctx, store.CachedMessage{
				MessageID: event.ID,
				GuildID:   event.GuildID,
				ChannelID: event.ChannelID,
				AuthorID:  event.Author.ID,
				AuthorBot: event.Author.Bot,
				Content:   event.Content,
			})
		} else {
			_ = b.store.UpdateCachedMessage(ctx, event.ID, event.Content)
		}
	}
	if before == "" && after == "" || before == after {
		return
	}
	logs, err := b.store.GetLogConfig(ctx, event.GuildID)
	if err != nil || !logs.Enabled || !logs.MessageEdit {
		return
	}
	author := "Someone"
	if event.Author != nil {
		author = "<@" + event.Author.ID + ">"
	}
	b.sendLog(b.logChannel(ctx, event.GuildID, logs.ChannelID), &discordgo.MessageEmbed{
		Title:       "Message edited",
		Description: fmt.Sprintf("%s in <#%s>\nBefore: %s\nAfter: %s", author, event.ChannelID, emptyLog(before), emptyLog(after)),
		Color:       colorMist,
	})
}

func (b *Bot) onBulkDelete(s *discordgo.Session, event *discordgo.MessageDeleteBulk) {
	if event.GuildID == "" {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	_ = b.store.DeleteCachedMessages(ctx, event.Messages)
	for _, id := range event.Messages {
		if b.muted.seen(id) {
			return
		}
	}
	logs, err := b.store.GetLogConfig(ctx, event.GuildID)
	if err != nil || !logs.Enabled || !logs.MessageDelete {
		return
	}
	b.sendLog(b.logChannel(ctx, event.GuildID, logs.ChannelID), &discordgo.MessageEmbed{
		Title:       "Messages deleted",
		Description: fmt.Sprintf("%d messages were removed in <#%s>.", len(event.Messages), event.ChannelID),
		Color:       colorMist,
	})
}

func (b *Bot) onBan(s *discordgo.Session, event *discordgo.GuildBanAdd) {
	if event.User == nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	logs, err := b.store.GetLogConfig(ctx, event.GuildID)
	if err != nil || !logs.Enabled || !logs.MemberBan {
		return
	}
	b.sendLog(b.logChannel(ctx, event.GuildID, logs.ChannelID), &discordgo.MessageEmbed{
		Title:       "Member banned",
		Description: fmt.Sprintf("<@%s> · %s", event.User.ID, event.User.Username),
		Color:       colorBerry,
	})
}

func (b *Bot) logChannel(ctx context.Context, guildID, configured string) string {
	if configured != "" {
		return configured
	}
	guild, err := b.store.GetGuild(ctx, guildID)
	if err != nil {
		return ""
	}
	return guild.ModLogChannelID
}

func trimLog(content string) string {
	content = strings.TrimSpace(content)
	if len(content) > 500 {
		return content[:500] + "..."
	}
	return content
}

func emptyLog(content string) string {
	if content == "" {
		return "(empty)"
	}
	return content
}
