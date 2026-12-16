package discord

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

var (
	errApplicationWaiting = errors.New("application already waiting")
	errApplicationCleared = errors.New("application already cleared")
	errNoReviewChannel    = errors.New("no review channel")
)

func (b *Bot) postApplication(ctx context.Context, guildID, userID, userName string, member *discordgo.Member, gate store.RoleGate, answers []domain.GateAnswer) error {
	existing, err := b.store.GetGateMember(ctx, guildID, userID)
	if err == nil {
		switch existing.Status {
		case "review":
			return errApplicationWaiting
		case "cleared":
			return errApplicationCleared
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	modLog := ""
	modRole := ""
	if guild, gerr := b.store.GetGuild(ctx, guildID); gerr == nil {
		modLog = guild.ModLogChannelID
		modRole = guild.ModRoleID
	}
	channelID := domain.GateReviewChannel(gate.ReviewChannelID, gate.LogChannelID, modLog)
	if channelID == "" {
		return errNoReviewChannel
	}
	content, mentions := reviewMention(modRole)
	_, err = b.session.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
		Content:         content,
		Embeds:          []*discordgo.MessageEmbed{applicationReviewEmbed(userID, userName, answers, "")},
		Components:      gateReviewButtons(userID),
		AllowedMentions: mentions,
	})
	if err != nil {
		return err
	}
	joined := time.Now()
	if member != nil && !member.JoinedAt.IsZero() {
		joined = member.JoinedAt
	}
	if err := b.store.MarkGateReview(ctx, store.GateMember{
		GuildID: guildID, UserID: userID, UserName: userName,
		JoinedAt: joined, DeadlineAt: joined,
	}); err != nil {
		b.log.Error("application review record", "guild", guildID, "user", userID, "err", err)
		return err
	}
	return nil
}

func (b *Bot) reviewApplication(s *discordgo.Session, i *discordgo.InteractionCreate) {
	action, userID, ok := domain.ParseGateReview(i.MessageComponentData().CustomID)
	if !ok {
		_ = respondEphemeral(s, i, "That button is not an application.")
		return
	}
	if _, allowed := b.permit(i, access{perm: domain.PermModerateMembers, mod: true, admin: true}); !allowed {
		return
	}
	if err := deferComponent(s, i); err != nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	_, reviewerName := actor(i)
	decision := "Approved by " + clipName(reviewerName)
	next := "cleared"
	title := "Application approved"
	color := colorFoxfire
	if action == "reject" {
		decision = "Rejected by " + clipName(reviewerName)
		next = "kicking"
		title = "Application rejected"
		color = colorBerry
	}
	claimed, err := b.store.ClaimGateReview(ctx, i.GuildID, userID, next)
	if err != nil {
		b.log.Error("application review claim", "guild", i.GuildID, "err", err)
		followupEphemeral(s, i, "I could not record that decision.")
		return
	}
	if !claimed {
		followupEphemeral(s, i, "That application was already reviewed.")
		return
	}
	if action == "reject" {
		gate, _ := b.store.GetGate(ctx, i.GuildID)
		name := userID
		if member, err := b.store.GetGateMember(ctx, i.GuildID, userID); err == nil && member.UserName != "" {
			name = member.UserName
		}
		if err := b.removeForGate(ctx, i.GuildID, userID, name, domain.ApplicationRejectReason(), gate.LogChannelID, domain.ApplicationRejectLog(userID)); err != nil {
			if statusOf(err) == 404 {
				_ = b.store.SetGateStatus(ctx, i.GuildID, userID, "left")
				b.finishApplicationReview(i, title, color, decision)
				followupEphemeral(s, i, "They are no longer in the server.")
				return
			}
			_ = b.store.SetGateStatus(ctx, i.GuildID, userID, "review")
			b.log.Warn("application reject", "guild", i.GuildID, "user", userID, "err", err)
			followupEphemeral(s, i, "I could not remove them.")
			return
		}
		b.finishApplicationReview(i, title, color, decision)
		followupEphemeral(s, i, "Rejected. They were removed.")
		return
	}
	gate, err := b.store.GetGate(ctx, i.GuildID)
	if err != nil {
		_ = b.store.SetGateStatus(ctx, i.GuildID, userID, "review")
		b.log.Error("application approval roles", "guild", i.GuildID, "err", err)
		followupEphemeral(s, i, "I could not load the application.")
		return
	}
	if err := b.applyApprovalRoles(i.GuildID, userID, gate.AssignRoleIDs, gate.UnassignRoleIDs); err != nil {
		if statusOf(err) == 404 {
			if _, merr := b.session.GuildMember(i.GuildID, userID); statusOf(merr) == 404 {
				_ = b.store.SetGateStatus(ctx, i.GuildID, userID, "left")
				b.finishApplicationReview(i, title, color, decision)
				followupEphemeral(s, i, "They are no longer in the server.")
				return
			}
		}
		_ = b.store.SetGateStatus(ctx, i.GuildID, userID, "review")
		b.log.Warn("application approval roles", "guild", i.GuildID, "user", userID, "err", err)
		followupEphemeral(s, i, "I could not change their roles. Check that the roles still exist and that my role is above them.")
		return
	}
	b.dm(userID, fmt.Sprintf("A moderator approved your application for %s.", b.guildName(i.GuildID)))
	b.finishApplicationReview(i, title, color, decision)
	reply := "Approved."
	if len(gate.AssignRoleIDs) > 0 || len(gate.UnassignRoleIDs) > 0 {
		reply = "Approved. Their roles were updated."
	}
	followupEphemeral(s, i, reply)
}

func (b *Bot) applyApprovalRoles(guildID, userID string, assign, unassign []string) error {
	if len(assign) == 0 && len(unassign) == 0 {
		return nil
	}
	reason := discordgo.WithAuditLogReason(domain.AuditReason("Application approved"))
	for _, roleID := range assign {
		if err := b.session.GuildMemberRoleAdd(guildID, userID, roleID, reason); err != nil {
			return err
		}
	}
	for _, roleID := range unassign {
		if err := b.session.GuildMemberRoleRemove(guildID, userID, roleID, reason); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bot) finishApplicationReview(i *discordgo.InteractionCreate, title string, color int, decision string) {
	if b.session == nil || i == nil || i.Message == nil || i.Message.ChannelID == "" || i.Message.ID == "" {
		return
	}
	embeds := i.Message.Embeds
	if len(embeds) == 0 || embeds[0] == nil {
		embeds = []*discordgo.MessageEmbed{{
			Title:  title,
			Color:  color,
			Fields: []*discordgo.MessageEmbedField{{Name: "Decision", Value: decision}},
		}}
	} else {
		embeds[0].Title = title
		embeds[0].Color = color
		embeds[0].Fields = append(embeds[0].Fields, &discordgo.MessageEmbedField{Name: "Decision", Value: decision})
	}
	empty := []discordgo.MessageComponent{}
	edit := discordgo.NewMessageEdit(i.Message.ChannelID, i.Message.ID)
	edit.Components = &empty
	edit.Embeds = &embeds
	edit.AllowedMentions = noMentions
	if _, err := b.session.ChannelMessageEditComplex(edit); err != nil {
		b.log.Warn("application review edit", "guild", i.GuildID, "err", err)
	}
}

func gateReviewButtons(userID string) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{
				Label:    "Approve",
				Style:    discordgo.SuccessButton,
				CustomID: domain.GateReviewCustomID("approve", userID),
			},
			discordgo.Button{
				Label:    "Reject",
				Style:    discordgo.DangerButton,
				CustomID: domain.GateReviewCustomID("reject", userID),
			},
		}},
	}
}

func applicationReviewEmbed(userID, userName string, answers []domain.GateAnswer, decision string) *discordgo.MessageEmbed {
	title := "Application waiting"
	color := colorCopper
	switch {
	case decision != "" && len(decision) >= 8 && decision[:8] == "Approved":
		title = "Application approved"
		color = colorFoxfire
	case decision != "" && len(decision) >= 8 && decision[:8] == "Rejected":
		title = "Application rejected"
		color = colorBerry
	}
	fields := []*discordgo.MessageEmbedField{{
		Name:  "Member",
		Value: fmt.Sprintf("%s (<@%s>)", clipName(userName), userID),
	}}
	for _, answer := range answers {
		fields = append(fields, &discordgo.MessageEmbedField{
			Name:  clipField(answer.Question, 256),
			Value: clipField(answer.Answer, 1024),
		})
	}
	if decision != "" {
		fields = append(fields, &discordgo.MessageEmbedField{Name: "Decision", Value: decision})
	}
	return &discordgo.MessageEmbed{Title: title, Color: color, Fields: fields}
}

func clipField(value string, max int) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\n", " "))
	if value == "" {
		return "-"
	}
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	return string([]rune(value)[:max])
}
