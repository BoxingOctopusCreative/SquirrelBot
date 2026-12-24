package discord

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

const (
	threadBatch = 5
	// threadActionBudget and threadPageBudget bound one sweep, so a big backlog in one
	// channel does not hold up the others. The rest waits for the next sweep.
	threadActionBudget = 25
	threadPageBudget   = 5
	threadPageSize     = 100
	threadLogNames     = 10
)

// RunDueThreadCleanups archives, closes, or deletes threads that have been idle too long.
// The scheduler calls this. Tests call it directly.
func (b *Bot) RunDueThreadCleanups(ctx context.Context) {
	items, err := b.store.ClaimDueThreadCleanups(ctx, threadBatch)
	if err != nil {
		b.log.Error("claim thread cleanups", "err", err)
		return
	}
	for _, item := range items {
		b.sweepThreads(ctx, item)
	}
}

// threadSweep is one pass over a channel's threads.
type threadSweep struct {
	bot    *Bot
	rule   store.ThreadCleanup
	cutoff time.Time
	tried  int
	names  []string
	result store.ThreadSweep
	// stopped is set when the rule was removed, changed, or paused mid-sweep.
	stopped bool
}

func (b *Bot) sweepThreads(ctx context.Context, rule store.ThreadCleanup) {
	sweep := &threadSweep{
		bot: b, rule: rule,
		cutoff: time.Now().Add(-time.Duration(rule.IdleSeconds) * time.Second),
		result: store.ThreadSweep{ScanPrivate: rule.ScanPrivate, ScanBefore: rule.ScanBefore},
	}
	parent, err := b.session.Channel(rule.ChannelID)
	if err != nil {
		if missing, _ := purgeFailure(err); missing {
			if err := b.store.MissThreadCleanup(ctx, rule.GuildID, rule.ChannelID); err != nil {
				b.log.Error("record missing thread channel", "guild", rule.GuildID, "channel", rule.ChannelID, "err", err)
			}
			return
		}
	} else {
		err = sweep.run(ctx, parent)
	}
	if err != nil {
		sweep.result.Error = threadFailure(err)
		b.log.Warn("thread cleanup", "guild", rule.GuildID, "channel", rule.ChannelID, "err", err)
	}
	if err := b.store.FinishThreadSweep(ctx, rule, sweep.result); err != nil {
		b.log.Error("finish thread cleanup", "guild", rule.GuildID, "channel", rule.ChannelID, "err", err)
	}
	b.logThreadSweep(ctx, sweep)
}

func (t *threadSweep) run(ctx context.Context, parent *discordgo.Channel) error {
	active, err := t.bot.session.GuildThreadsActive(t.rule.GuildID)
	if err != nil {
		return err
	}
	for _, thread := range active.Threads {
		if thread.ParentID != t.rule.ChannelID {
			continue
		}
		if t.spent() {
			t.result.More = true
			return nil
		}
		if err := t.visit(ctx, thread); err != nil || t.stopped {
			return err
		}
	}
	// Discord archives quiet threads by itself, so they are already where an archive rule
	// wants them. Close and delete rules still have to find them there.
	if t.rule.Action == domain.ThreadArchive {
		return nil
	}
	return t.runArchived(ctx, parent)
}

// runArchived reads a few pages of archived threads, newest first, from where the last
// sweep stopped. Private threads only exist in text channels and have their own list.
func (t *threadSweep) runArchived(ctx context.Context, parent *discordgo.Channel) error {
	for page := 0; page < threadPageBudget; page++ {
		list := t.bot.session.ThreadsArchived
		if t.result.ScanPrivate {
			list = t.bot.session.ThreadsPrivateArchived
		}
		before := t.result.ScanBefore
		found, err := list(t.rule.ChannelID, before, threadPageSize)
		if err != nil {
			return err
		}
		for _, thread := range found.Threads {
			if t.spent() {
				t.result.More = true
				return nil
			}
			if err := t.visit(ctx, thread); err != nil || t.stopped {
				return err
			}
			if thread.ThreadMetadata != nil {
				t.result.ScanBefore = scanCursor(before, thread.ThreadMetadata.ArchiveTimestamp)
			}
		}
		if found.HasMore && len(found.Threads) > 0 {
			continue
		}
		t.result.ScanBefore = nil
		if t.result.ScanPrivate || parent.Type != discordgo.ChannelTypeGuildText {
			t.result.ScanPrivate = false
			return nil
		}
		t.result.ScanPrivate = true
	}
	t.result.More = true
	return nil
}

// scanCursor is the before= time for the page after one ending at last. discordgo sends whole
// seconds, so it rounds up and reads that second again rather than skipping threads in it.
// When that would not move past the previous cursor, it steps back a second.
func scanCursor(previous *time.Time, last time.Time) *time.Time {
	next := last.UTC().Truncate(time.Second).Add(time.Second)
	if previous != nil && !next.Before(*previous) {
		next = previous.UTC().Add(-time.Second)
	}
	return &next
}

func (t *threadSweep) spent() bool { return t.tried >= threadActionBudget }

// due reports whether the rule applies to a thread. A pinned forum post is kept on purpose,
// and a thread already archived and locked is as closed as it gets.
func (t *threadSweep) due(thread *discordgo.Channel) bool {
	if thread.Flags&discordgo.ChannelFlagPinned != 0 || thread.ThreadMetadata == nil {
		return false
	}
	meta := thread.ThreadMetadata
	if meta.Archived && (t.rule.Action == domain.ThreadArchive || t.rule.Action == domain.ThreadClose && meta.Locked) {
		return false
	}
	last := domain.ThreadLastActive(thread.ID, thread.LastMessageID, meta.Archived, meta.ArchiveTimestamp)
	return !last.IsZero() && last.Before(t.cutoff)
}

// visit acts on one thread if it is due. It reads the thread again first, since someone may
// have posted since the list was read. An error ends the sweep; a thread Discord alone
// objects to is noted and skipped, so it cannot block the rest.
func (t *threadSweep) visit(ctx context.Context, thread *discordgo.Channel) error {
	if !t.due(thread) {
		return nil
	}
	stands, err := t.bot.store.ThreadCleanupStands(ctx, t.rule)
	if err != nil {
		return err
	}
	if !stands {
		t.stopped = true
		return nil
	}
	t.tried++
	fresh, err := t.bot.session.Channel(thread.ID)
	if err == nil {
		if !t.due(fresh) {
			return nil
		}
		err = t.bot.cleanThread(fresh, t.rule)
	}
	switch status := statusOf(err); {
	case err == nil:
		t.result.Handled++
		t.names = append(t.names, fresh.Name)
	case status == 404:
		// Someone deleted it first.
	case status == 400:
		t.result.Error = fmt.Sprintf("Discord refused to %s %q.", t.rule.Action, thread.Name)
		t.bot.log.Warn("clean thread", "guild", t.rule.GuildID, "thread", thread.ID, "err", err)
	default:
		return err
	}
	return nil
}

func (b *Bot) cleanThread(thread *discordgo.Channel, rule store.ThreadCleanup) error {
	reason := discordgo.WithAuditLogReason(domain.AuditReason(
		"Thread cleanup: idle for " + domain.ThreadIdleLabel(time.Duration(rule.IdleSeconds)*time.Second)))
	yes, no := true, false
	switch rule.Action {
	case domain.ThreadDelete:
		_, err := b.session.ChannelDelete(thread.ID, reason)
		return err
	case domain.ThreadClose:
		// Discord only edits open threads, so an archived one is opened and locked, then archived.
		if thread.ThreadMetadata.Archived {
			if _, err := b.session.ChannelEdit(thread.ID, &discordgo.ChannelEdit{Archived: &no, Locked: &yes}, reason); err != nil {
				return err
			}
		}
		_, err := b.session.ChannelEdit(thread.ID, &discordgo.ChannelEdit{Archived: &yes, Locked: &yes}, reason)
		return err
	default:
		_, err := b.session.ChannelEdit(thread.ID, &discordgo.ChannelEdit{Archived: &yes}, reason)
		return err
	}
}

func threadFailure(err error) string {
	if statusOf(err) == 403 {
		return "Discord refused that. I need View Channel, Read Message History, Send Messages in Threads, and Manage Threads there."
	}
	return "Discord refused that action."
}

func threadActionDone(action string) string {
	switch action {
	case domain.ThreadDelete:
		return "Deleted"
	case domain.ThreadClose:
		return "Closed"
	default:
		return "Archived"
	}
}

func (b *Bot) logThreadSweep(ctx context.Context, sweep *threadSweep) {
	if len(sweep.names) == 0 {
		return
	}
	guild, err := b.store.GetGuild(ctx, sweep.rule.GuildID)
	if err != nil {
		return
	}
	noun := "threads"
	if len(sweep.names) == 1 {
		noun = "thread"
	}
	lines := []string{fmt.Sprintf("%s %d %s in <#%s> after %s idle.", threadActionDone(sweep.rule.Action), len(sweep.names), noun,
		sweep.rule.ChannelID, domain.ThreadIdleLabel(time.Duration(sweep.rule.IdleSeconds)*time.Second))}
	for i, name := range sweep.names {
		if i == threadLogNames {
			lines = append(lines, fmt.Sprintf("and %d more", len(sweep.names)-i))
			break
		}
		lines = append(lines, "• "+name)
	}
	b.sendLog(guild.ModLogChannelID, &discordgo.MessageEmbed{
		Title: "Thread cleanup", Description: strings.Join(lines, "\n"), Color: colorMist,
	})
}

func (b *Bot) threadCleanupCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	guild, ok := b.permit(i, access{perm: domain.PermManageThreads, mod: true, admin: true})
	if !ok {
		return
	}
	sub, opts := commandSub(i)
	if sub == nil {
		_ = respondEphemeral(s, i, "Choose an action.")
		return
	}
	switch sub.Name {
	case "set":
		b.threadCleanupSet(s, i, guild, opts)
	case "remove":
		b.threadCleanupRemove(s, i, opts)
	case "list":
		b.threadCleanupList(s, i, guild)
	default:
		_ = respondEphemeral(s, i, "I don't know that action.")
	}
}

func subString(opts []*discordgo.ApplicationCommandInteractionDataOption, name string) string {
	opt := findOpt(opts, name)
	if opt == nil {
		return ""
	}
	value, _ := opt.Value.(string)
	return strings.TrimSpace(value)
}

const threadCleanupPaused = "Thread cleanup is off for this server, so nothing runs until someone turns it on in the dashboard."

func (b *Bot) threadCleanupSet(s *discordgo.Session, i *discordgo.InteractionCreate, guild store.Guild, opts []*discordgo.ApplicationCommandInteractionDataOption) {
	idle, err := domain.ParseThreadIdle(subString(opts, "idle"))
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	action, err := domain.ParseThreadAction(subString(opts, "action"))
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	if err := deferReply(s, i, true); err != nil {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	rule, err := b.SaveThreadCleanup(ctx, i.GuildID, subString(opts, "channel"), action, idle)
	if err != nil {
		if domain.KindOf(err) == domain.KindInvalid {
			editReply(s, i, err.Error())
			return
		}
		b.log.Error("save thread cleanup", "guild", i.GuildID, "err", err)
		editReply(s, i, "I could not save that rule.")
		return
	}
	reply := "Saved. " + threadRuleLine(rule)
	if action == domain.ThreadDelete {
		reply += "\nThat includes threads Discord already archived, and deleted threads can't be recovered. " +
			"The first check is in 10 minutes. Use `/thread-cleanup remove` before then to call it off."
	}
	if !guild.ThreadCleanupEnabled {
		reply += "\n" + threadCleanupPaused
	}
	editReply(s, i, reply)
}

func (b *Bot) threadCleanupRemove(s *discordgo.Session, i *discordgo.InteractionCreate, opts []*discordgo.ApplicationCommandInteractionDataOption) {
	channelID := subString(opts, "channel")
	ctx, cancel := contextTimeout()
	defer cancel()
	switch err := b.store.DeleteThreadCleanup(ctx, i.GuildID, channelID); err {
	case nil:
		_ = respondEphemeral(s, i, fmt.Sprintf("Thread cleanup is off in <#%s>.", channelID))
	case store.ErrNotFound:
		_ = respondEphemeral(s, i, "That channel has no thread cleanup rule.")
	default:
		b.log.Error("delete thread cleanup", "guild", i.GuildID, "err", err)
		_ = respondEphemeral(s, i, "I could not remove that rule.")
	}
}

func (b *Bot) threadCleanupList(s *discordgo.Session, i *discordgo.InteractionCreate, guild store.Guild) {
	ctx, cancel := contextTimeout()
	defer cancel()
	rules, err := b.store.ListThreadCleanups(ctx, i.GuildID)
	if err != nil {
		b.log.Error("list thread cleanups", "guild", i.GuildID, "err", err)
		_ = respondEphemeral(s, i, "I could not load thread cleanup.")
		return
	}
	if len(rules) == 0 {
		_ = respondEphemeral(s, i, "No channels have thread cleanup yet. Add one with `/thread-cleanup set`.")
		return
	}
	lines := []string{}
	if !guild.ThreadCleanupEnabled {
		lines = append(lines, threadCleanupPaused)
	}
	size := 0
	for n, rule := range rules {
		line := threadRuleLine(rule)
		if rule.Error != "" {
			line += " ⚠️ " + rule.Error
		}
		// A Discord message holds 2000 characters.
		if size += len(line) + 1; size > 1700 {
			lines = append(lines, fmt.Sprintf("and %d more in the dashboard", len(rules)-n))
			break
		}
		lines = append(lines, line)
	}
	_ = respondEphemeral(s, i, strings.Join(lines, "\n"))
}

func threadRuleLine(rule store.ThreadCleanup) string {
	verb := strings.ToUpper(rule.Action[:1]) + rule.Action[1:]
	return fmt.Sprintf("%s threads in <#%s> after %s idle.", verb, rule.ChannelID,
		domain.ThreadIdleLabel(time.Duration(rule.IdleSeconds)*time.Second))
}

// SaveThreadCleanup checks that a channel in this server can hold threads, then saves its rule.
// The dashboard and /thread-cleanup both use it.
func (b *Bot) SaveThreadCleanup(ctx context.Context, guildID, channelID, action string, idle time.Duration) (store.ThreadCleanup, error) {
	const wrong = "Choose a text, announcement, forum, or media channel."
	if !domain.ValidSnowflake(channelID) {
		return store.ThreadCleanup{}, domain.Invalid(wrong)
	}
	channel, err := b.session.Channel(channelID)
	if err != nil && statusOf(err) == 403 {
		return store.ThreadCleanup{}, domain.Invalid("I can't see that channel. Give me View Channel there first.")
	}
	if err != nil || channel.GuildID != guildID || !domain.ThreadParentAllowed(int(channel.Type)) {
		return store.ThreadCleanup{}, domain.Invalid(wrong)
	}
	return b.store.SaveThreadCleanup(ctx, guildID, channelID, action, idle)
}
