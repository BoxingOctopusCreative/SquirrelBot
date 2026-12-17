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
	// ErrApplicationReviewed means another moderator already decided.
	ErrApplicationReviewed = errors.New("That application was already reviewed.")
	// ErrNotAnApplication means nobody is waiting for review under that member.
	ErrNotAnApplication = errors.New("That member has no application waiting.")
	// ErrNoReviewPost means the review post was deleted or predates the dashboard.
	ErrNoReviewPost = errors.New("no review post")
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
	sent, err := b.session.ChannelMessageSendComplex(channelID, &discordgo.MessageSend{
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
		ReviewChannelID: channelID, ReviewMessageID: sent.ID,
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
	reply, err := b.DecideApplication(ctx, i.GuildID, userID, action, reviewerName, i.Message)
	if err != nil {
		reply = err.Error()
	}
	followupEphemeral(s, i, reply)
}

// DecideApplication approves or rejects an application that is waiting for review.
// The Discord buttons and the dashboard both use it. message is the review post when
// the decision came from its buttons; otherwise the saved review post is updated.
// The reply and any error text are written for the moderator.
func (b *Bot) DecideApplication(ctx context.Context, guildID, userID, action, reviewerName string, message *discordgo.Message) (string, error) {
	if action != "approve" && action != "reject" {
		return "", errors.New("Choose approve or reject.")
	}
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
	saved, err := b.store.GetGateMember(ctx, guildID, userID)
	if errors.Is(err, store.ErrNotFound) {
		return "", ErrNotAnApplication
	}
	if err != nil {
		b.log.Error("application review load", "guild", guildID, "err", err)
		return "", errors.New("I could not load that application.")
	}
	finish := func() { b.finishApplicationReview(guildID, saved, message, title, color, decision) }
	claimed, err := b.store.ClaimGateReview(ctx, guildID, userID, next)
	if err != nil {
		b.log.Error("application review claim", "guild", guildID, "err", err)
		return "", errors.New("I could not record that decision.")
	}
	if !claimed {
		if saved.Status == "review" || saved.Status == "cleared" || saved.Status == "kicking" || saved.Status == "kicked" {
			return "", ErrApplicationReviewed
		}
		return "", ErrNotAnApplication
	}
	if action == "reject" {
		gate, _ := b.store.GetGate(ctx, guildID)
		name := userID
		if saved.UserName != "" {
			name = saved.UserName
		}
		if err := b.removeForGate(ctx, guildID, userID, name, domain.ApplicationRejectReason(), gate.LogChannelID, domain.ApplicationRejectLog(userID)); err != nil {
			if statusOf(err) == 404 {
				_ = b.store.SetGateStatus(ctx, guildID, userID, "left")
				finish()
				return "They are no longer in the server.", nil
			}
			_ = b.store.SetGateStatus(ctx, guildID, userID, "review")
			b.log.Warn("application reject", "guild", guildID, "user", userID, "err", err)
			return "", errors.New("I could not remove them.")
		}
		finish()
		return "Rejected. They were removed.", nil
	}
	gate, err := b.store.GetGate(ctx, guildID)
	if err != nil {
		_ = b.store.SetGateStatus(ctx, guildID, userID, "review")
		b.log.Error("application approval roles", "guild", guildID, "err", err)
		return "", errors.New("I could not load the application.")
	}
	if err := b.applyApprovalRoles(guildID, userID, gate.AssignRoleIDs, gate.UnassignRoleIDs); err != nil {
		if statusOf(err) == 404 {
			if _, merr := b.session.GuildMember(guildID, userID); statusOf(merr) == 404 {
				_ = b.store.SetGateStatus(ctx, guildID, userID, "left")
				finish()
				return "They are no longer in the server.", nil
			}
		}
		_ = b.store.SetGateStatus(ctx, guildID, userID, "review")
		b.log.Warn("application approval roles", "guild", guildID, "user", userID, "err", err)
		return "", errors.New("I could not change their roles. Check that the roles still exist and that my role is above them.")
	}
	b.dm(userID, fmt.Sprintf("A moderator approved your application for %s.", b.guildName(guildID)))
	finish()
	if len(gate.AssignRoleIDs) > 0 || len(gate.UnassignRoleIDs) > 0 {
		return "Approved. Their roles were updated.", nil
	}
	return "Approved.", nil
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

// finishApplicationReview marks the review post decided and drops its buttons.
// Without the post from a button press, it loads the one saved with the application.
func (b *Bot) finishApplicationReview(guildID string, saved store.GateMember, message *discordgo.Message, title string, color int, decision string) {
	if b.session == nil {
		return
	}
	if message == nil || message.ChannelID == "" || message.ID == "" {
		if saved.ReviewChannelID == "" || saved.ReviewMessageID == "" {
			return
		}
		loaded, err := b.session.ChannelMessage(saved.ReviewChannelID, saved.ReviewMessageID)
		if err != nil {
			if statusOf(err) != 404 {
				b.log.Warn("application review load post", "guild", guildID, "err", err)
			}
			return
		}
		message = loaded
		if message.ChannelID == "" {
			message.ChannelID = saved.ReviewChannelID
		}
	}
	embeds := message.Embeds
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
	edit := discordgo.NewMessageEdit(message.ChannelID, message.ID)
	edit.Components = &empty
	edit.Embeds = &embeds
	edit.AllowedMentions = noMentions
	if _, err := b.session.ChannelMessageEditComplex(edit); err != nil {
		b.log.Warn("application review edit", "guild", guildID, "err", err)
	}
}

// ApplicationAnswers reads the answers back from the review post in Discord.
// They are not stored, so a deleted post means they are gone.
func (b *Bot) ApplicationAnswers(saved store.GateMember) ([]domain.GateAnswer, error) {
	if saved.ReviewChannelID == "" || saved.ReviewMessageID == "" {
		return nil, ErrNoReviewPost
	}
	message, err := b.session.ChannelMessage(saved.ReviewChannelID, saved.ReviewMessageID)
	if err != nil {
		if statusOf(err) == 404 {
			return nil, ErrNoReviewPost
		}
		return nil, err
	}
	return reviewAnswers(message), nil
}

// reviewAnswers is the inverse of applicationReviewEmbed.
func reviewAnswers(message *discordgo.Message) []domain.GateAnswer {
	answers := []domain.GateAnswer{}
	if message == nil || len(message.Embeds) == 0 || message.Embeds[0] == nil {
		return answers
	}
	for n, field := range message.Embeds[0].Fields {
		if field == nil || (n == 0 && field.Name == "Member") || field.Name == "Decision" {
			continue
		}
		answers = append(answers, domain.GateAnswer{Question: field.Name, Answer: field.Value})
	}
	return answers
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
