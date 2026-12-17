package discord

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/automodai"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/script"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

type spamTracker struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newSpamTracker() *spamTracker {
	return &spamTracker{hits: map[string][]time.Time{}}
}

func (t *spamTracker) burst(guildID, userID, content string, now time.Time) bool {
	content = strings.ToLower(strings.TrimSpace(content))
	if len(content) < 4 {
		return false
	}
	key := guildID + "\n" + userID + "\n" + content
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.hits) > 4000 {
		t.hits = map[string][]time.Time{}
	}
	cutoff := now.Add(-8 * time.Second)
	kept := make([]time.Time, 0, 6)
	for _, at := range t.hits[key] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	kept = append(kept, now)
	t.hits[key] = kept
	return len(kept) >= 5
}

type recentIDs struct {
	mu  sync.Mutex
	ids map[string]time.Time
}

func newRecentIDs() *recentIDs {
	return &recentIDs{ids: map[string]time.Time{}}
}

func (r *recentIDs) mark(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.ids) > 2000 {
		r.ids = map[string]time.Time{}
	}
	r.ids[id] = time.Now()
}

func (r *recentIDs) seen(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	at, ok := r.ids[id]
	if !ok {
		return false
	}
	if time.Since(at) > 2*time.Minute {
		delete(r.ids, id)
		return false
	}
	delete(r.ids, id)
	return true
}

func (b *Bot) onMessage(s *discordgo.Session, m *discordgo.MessageCreate) {
	b.cacheMessage(m)
	b.armSelfDestruct(m)
	if m.Author == nil || m.Author.Bot || m.GuildID == "" {
		return
	}
	if b.customCommand(s, m) {
		return
	}
	if b.automod(s, m) {
		return
	}
	b.awardMessageXP(m)
}

func (b *Bot) customCommand(s *discordgo.Session, m *discordgo.MessageCreate) bool {
	ctx, cancel := contextTimeout()
	defer cancel()
	guild, err := b.store.GetGuild(ctx, m.GuildID)
	if err != nil {
		return false
	}
	selfID := ""
	if s.State != nil && s.State.User != nil {
		selfID = s.State.User.ID
	}
	body, ok := commandBody(m.Content, guild.Prefix, selfID)
	if !ok {
		return false
	}
	name, args, argsText, ok := splitCommand(body, "")
	if !ok || !domain.ValidCommandName(name) {
		return false
	}
	cmd, err := b.store.GetCommand(ctx, m.GuildID, name)
	if err != nil {
		return false
	}
	if cmd.Kind != script.KindLua {
		return sendPlain(s, m.ChannelID, cmd.Response) == nil
	}
	allowed, err := b.commandRoles(m.GuildID, cmd.RoleIDs)
	if err != nil {
		b.log.Warn("custom command roles", "guild", m.GuildID, "name", name, "err", err)
		_ = sendPlain(s, m.ChannelID, "That command failed. I could not read this server's roles.")
		return true
	}
	authorName, display, roles := commandAuthor(m)
	timers, err := b.store.CountCommandTimers(ctx, m.GuildID, name, m.Author.ID)
	if err != nil {
		b.log.Warn("custom command timers", "guild", m.GuildID, "name", name, "err", err)
	}
	effects, err := script.Run(ctx, script.Input{
		Source:        cmd.Response,
		Kind:          cmd.Kind,
		Prefix:        guild.Prefix,
		Args:          args,
		ArgsText:      argsText,
		AuthorID:      m.Author.ID,
		AuthorName:    authorName,
		AuthorDisplay: display,
		AuthorRoleIDs: roles,
		ChannelID:     m.ChannelID,
		GuildID:       m.GuildID,
		GuildName:     guild.Name,
		Allowed:       allowed,
		Mentions:      commandMentions(m),
		Timers:        timers,
	})
	if err != nil {
		b.log.Warn("custom command", "guild", m.GuildID, "name", name, "err", err)
		_ = sendPlain(s, m.ChannelID, "That command failed. "+script.ErrorText(err))
		return true
	}
	for _, effect := range effects {
		if err := b.applyCommandEffect(s, m, name, effect); err != nil {
			b.log.Warn("custom command", "guild", m.GuildID, "name", name, "op", effect.Op, "err", err)
			_ = sendPlain(s, m.ChannelID, "That command failed. "+publicEffectError(err))
			return true
		}
	}
	return true
}

func (b *Bot) automod(s *discordgo.Session, m *discordgo.MessageCreate) bool {
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, err := b.store.GetAutomod(ctx, m.GuildID)
	if err != nil || !cfg.Enabled {
		return false
	}
	if domain.ContainsID(cfg.IgnoredChannelIDs, m.ChannelID) {
		return false
	}
	if m.Member != nil && overlaps(m.Member.Roles, cfg.IgnoredRoleIDs) {
		return false
	}
	if b.memberIsStaff(m) {
		return false
	}
	rules := domain.AutomodConfig{
		Enabled: cfg.Enabled, BlockInvites: cfg.BlockInvites, MentionLimit: cfg.MentionLimit,
		CapsPercent: cfg.CapsPercent, CapsMinLength: cfg.CapsMinLength, BadWords: cfg.BadWords,
	}
	hit, ok := domain.DetectAutomod(m.Content, len(m.Mentions), len(m.MentionRoles), m.MentionEveryone, rules)
	if !ok && cfg.BlockSpam && b.spam.burst(m.GuildID, m.Author.ID, m.Content, time.Now()) {
		hit = domain.AutomodHit{Rule: "spam", Detail: "repeated the same message"}
		ok = true
	}
	if !ok && cfg.AIEnabled && b.automodAI != nil {
		// The model can take up to 45 seconds, longer than this handler's timeout,
		// so classify in the background and let the handler return.
		classifier := b.automodAI
		b.goSafe("automod ai", func() { b.finishAutomodAI(s, m, cfg, classifier) })
		return true
	}
	if !ok {
		return false
	}
	b.muted.mark(m.ID)
	if err := s.ChannelMessageDelete(m.ChannelID, m.ID); err != nil {
		b.log.Warn("automod delete", "guild", m.GuildID, "err", err)
	}
	b.punishAutomod(m, cfg, hit)
	return true
}

type automodClassifier interface {
	Classify(ctx context.Context, content string) (automodai.Verdict, error)
}

func (b *Bot) finishAutomodAI(s *discordgo.Session, m *discordgo.MessageCreate, cfg store.Automod, classifier automodClassifier) {
	verdict, err := classifier.Classify(context.Background(), m.Content)
	if err != nil {
		b.log.Warn("automod ai", "guild", m.GuildID, "err", err)
		b.awardMessageXP(m)
		return
	}
	if !verdict.Unsafe || automodai.Ignored(verdict.Categories, cfg.IgnoredAICategories) {
		b.awardMessageXP(m)
		return
	}
	hit := domain.AutomodHit{Rule: "ai", Detail: aiDetail(verdict.Categories)}
	b.muted.mark(m.ID)
	if err := s.ChannelMessageDelete(m.ChannelID, m.ID); err != nil {
		b.log.Warn("automod delete", "guild", m.GuildID, "err", err)
	}
	b.punishAutomod(m, cfg, hit)
}

func aiDetail(categories []string) string {
	if len(categories) == 0 {
		return "flagged by AI moderation"
	}
	return "flagged by AI moderation (" + strings.Join(categories, ", ") + ")"
}

func (b *Bot) memberIsStaff(m *discordgo.MessageCreate) bool {
	if m.Member == nil {
		return false
	}
	if domain.HasPermission(m.Member.Permissions, domain.PermManageMessages) {
		return true
	}
	guild, err := b.session.State.Guild(m.GuildID)
	if err != nil {
		guild, err = b.session.Guild(m.GuildID)
	}
	if err == nil && guild != nil {
		if guild.OwnerID == m.Author.ID {
			return true
		}
		var bits int64
		for _, role := range guild.Roles {
			if role.ID == m.GuildID || domain.ContainsID(m.Member.Roles, role.ID) {
				bits |= role.Permissions
			}
		}
		if domain.HasPermission(bits, domain.PermManageMessages) {
			return true
		}
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	settings, err := b.store.GetGuild(ctx, m.GuildID)
	if err != nil {
		return false
	}
	return (settings.ModRoleID != "" && domain.ContainsID(m.Member.Roles, settings.ModRoleID)) ||
		(settings.AdminRoleID != "" && domain.ContainsID(m.Member.Roles, settings.AdminRoleID))
}

func (b *Bot) punishAutomod(m *discordgo.MessageCreate, cfg store.Automod, hit domain.AutomodHit) {
	ctx, cancel := contextTimeout()
	defer cancel()
	reason := "Automod: " + hit.Detail
	action := cfg.Action
	var duration *int
	switch action {
	case "timeout":
		seconds := cfg.TimeoutSeconds
		if seconds < 60 {
			seconds = 60
		}
		if seconds > int(domain.MaxDiscordTimeout.Seconds()) {
			seconds = int(domain.MaxDiscordTimeout.Seconds())
		}
		until := time.Now().Add(time.Duration(seconds) * time.Second)
		if err := b.session.GuildMemberTimeout(m.GuildID, m.Author.ID, &until); err != nil {
			b.log.Warn("automod timeout", "guild", m.GuildID, "err", err)
			action = "delete"
		} else {
			duration = &seconds
		}
	case "kick":
		if err := b.session.GuildMemberDeleteWithReason(m.GuildID, m.Author.ID, reason); err != nil {
			b.log.Warn("automod kick", "guild", m.GuildID, "err", err)
			action = "delete"
		}
	case "warn":
		b.dm(m.Author.ID, "A message you sent in "+b.guildName(m.GuildID)+" was removed. "+hit.Detail)
	default:
		action = "delete"
	}
	self := "0"
	if b.session.State.User != nil {
		self = b.session.State.User.ID
	}
	if _, err := b.store.CreateCase(ctx, store.NewCase{
		GuildID: m.GuildID, Action: "automod_" + action, TargetID: m.Author.ID,
		TargetName: display(m.Author, m.Member), ModeratorID: self, ModeratorName: "SquirrelBot",
		Reason: reason, DurationSeconds: duration,
	}); err != nil {
		b.log.Warn("automod case", "guild", m.GuildID, "err", err)
	}
	guild, err := b.store.GetGuild(ctx, m.GuildID)
	if err != nil {
		b.log.Warn("automod log", "guild", m.GuildID, "err", err)
		return
	}
	detail := hit.Detail
	if excerpt := trimLog(m.Content); excerpt != "" {
		detail += "\n" + excerpt
	}
	embed := &discordgo.MessageEmbed{
		Title:       "Automod · " + hit.Rule,
		Description: "<@" + m.Author.ID + "> in <#" + m.ChannelID + ">\n" + detail,
		Color:       colorCopper,
	}
	channels := b.automodLogChannels(ctx, m.GuildID, guild.ModLogChannelID)
	if len(channels) == 0 {
		b.log.Warn("automod log", "guild", m.GuildID, "err", "no log channel is set")
		return
	}
	for _, channelID := range channels {
		b.sendLog(channelID, embed)
	}
}

// automodLogChannels posts to the logging channel when logging is on,
// and to the mod log channel when that is a different channel.
func (b *Bot) automodLogChannels(ctx context.Context, guildID, modLog string) []string {
	logs, err := b.store.GetLogConfig(ctx, guildID)
	if err != nil || !logs.Enabled {
		return automodLogChannelIDs(false, "", modLog)
	}
	channel := logs.ChannelID
	if channel == "" {
		channel = modLog
	}
	return automodLogChannelIDs(true, channel, modLog)
}

func automodLogChannelIDs(loggingOn bool, loggingChannel, modLog string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	if loggingOn {
		add(loggingChannel)
	}
	add(modLog)
	return out
}
