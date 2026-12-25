package discord

import (
	"context"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

// releaseCheckEvery keeps the bot well inside GitHub's limit of 60 requests an hour.
const releaseCheckEvery = 5 * time.Minute

type releaseFeed interface {
	Recent(ctx context.Context) ([]domain.Release, error)
}

// SetReleaseFeed attaches the source of release notes. Without one, none are posted.
// Set it before the scheduler starts.
func (b *Bot) SetReleaseFeed(feed releaseFeed) { b.releases = feed }

// checkReleases runs on every scheduler tick. Only its own job loop touches nextReleaseCheck.
func (b *Bot) checkReleases(ctx context.Context) {
	if now := time.Now(); !now.Before(b.nextReleaseCheck) {
		b.nextReleaseCheck = now.Add(releaseCheckEvery)
		b.PostReleaseNotes(ctx)
	}
}

// PostReleaseNotes posts each new release in the servers that asked for them. A post
// Discord refuses is tried again on the next check, until the release is a day old.
func (b *Bot) PostReleaseNotes(ctx context.Context) {
	if b.releases == nil {
		return
	}
	configs, err := b.store.ListActiveReleaseNotes(ctx)
	if err != nil {
		b.log.Error("list release note settings", "err", err)
		return
	}
	if len(configs) == 0 {
		return
	}
	recent, err := b.releases.Recent(ctx)
	if err != nil {
		b.log.Warn("read releases", "err", err)
		return
	}
	for _, cfg := range configs {
		for _, release := range domain.DueReleases(recent, cfg.PostedThrough, time.Now()) {
			if _, err := b.session.ChannelMessageSendComplex(cfg.ChannelID, releaseMessage(cfg, release)); err != nil {
				b.log.Warn("post release notes", "guild", cfg.GuildID, "release", release.Tag, "err", err)
				break
			}
			if err := b.store.MarkReleasePosted(ctx, cfg.GuildID, release.PublishedAt); err != nil {
				b.log.Error("record release notes", "guild", cfg.GuildID, "release", release.Tag, "err", err)
				break
			}
		}
	}
}

func releaseMessage(cfg store.ReleaseNoteConfig, release domain.Release) *discordgo.MessageSend {
	message := &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{{
			Title:       "SquirrelBot " + release.Tag,
			URL:         release.URL,
			Description: domain.ReleaseNotes(release.Body),
			Color:       colorCopper,
			Timestamp:   release.PublishedAt.Format(time.RFC3339),
			Footer:      &discordgo.MessageEmbedFooter{Text: "Release notes"},
		}},
		AllowedMentions: noMentions,
	}
	if cfg.RoleID != "" {
		message.Content = "<@&" + cfg.RoleID + ">"
		message.AllowedMentions = &discordgo.MessageAllowedMentions{Roles: []string{cfg.RoleID}}
	}
	return message
}
