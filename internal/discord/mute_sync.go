package discord

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

const (
	muteSyncTimeout  = 10 * time.Minute
	muteSyncChannels = 4
	// A channel the bot can't edit won't change by itself, so checks on a mute that still
	// counts stop after this many. Undoing a mute is never given up on.
	maxMuteChecks = 10
)

// muteUserGuards keeps two changes to one member's Muted role apart.
var muteUserGuards sync.Map

func lockGuard(guards *sync.Map, key string) (unlock func()) {
	value, _ := guards.LoadOrStore(key, &sync.Mutex{})
	guard := value.(*sync.Mutex)
	guard.Lock()
	return guard.Unlock
}

// mutePass makes Discord match the mutes in the database for one server.
type mutePass struct {
	bot     *Bot
	ctx     context.Context
	guildID string
	cfg     store.MuteConfig
	roleID  string
	roles   map[string]*discordgo.Role
	mutes   []store.Mute
	priors  map[string][]domain.MutePrior

	mu      sync.Mutex
	members map[string]muteMember
	// leaks holds the channels a mute could not close, by mute id.
	leaks map[int64][]string
	// stuck and late hold members with something left to undo, and to check again.
	stuck map[string]bool
	late  map[string]bool
}

type muteMember struct {
	roles []string
	base  int64
	here  bool
	err   error
}

func (b *Bot) newMutePass(ctx context.Context, guildID string) (*mutePass, error) {
	p := &mutePass{
		bot: b, ctx: ctx, guildID: guildID, roles: map[string]*discordgo.Role{}, members: map[string]muteMember{},
		leaks: map[int64][]string{}, stuck: map[string]bool{}, late: map[string]bool{},
	}
	var err error
	if p.cfg, err = b.store.GetMuteConfig(ctx, guildID); err != nil {
		return nil, err
	}
	if p.mutes, err = b.store.ListMutes(ctx, guildID); err != nil {
		return nil, err
	}
	p.priors, err = b.store.MutePriors(ctx, guildID, "")
	return p, err
}

func (p *mutePass) setRoles(roles []*discordgo.Role) {
	for _, role := range roles {
		p.roles[role.ID] = role
	}
	if p.roles[p.cfg.RoleID] != nil {
		p.roleID = p.cfg.RoleID
	}
}

func (p *mutePass) idle() bool {
	return len(p.mutes) == 0 && len(p.priors) == 0 && !(p.cfg.Enabled && p.cfg.RoleID != "")
}

// syncMutes checks every channel in a server, and the Muted role of the given members.
// Nil means every muted member.
func (b *Bot) syncMutes(ctx context.Context, guildID string, users []string) (*mutePass, error) {
	p, err := b.newMutePass(ctx, guildID)
	if err != nil {
		b.log.Error("load mutes", "guild", guildID, "err", err)
		return p, err
	}
	if p.idle() {
		return p, nil
	}
	if users == nil {
		for _, item := range p.mutes {
			if !slices.Contains(users, item.UserID) {
				users = append(users, item.UserID)
			}
		}
	}
	if err := p.run(users); err != nil {
		b.log.Warn("check mutes", "guild", guildID, "err", err)
		for _, id := range users {
			p.late[id] = true
		}
		p.settle(users)
		return p, err
	}
	p.settle(users)
	return p, nil
}

func (p *mutePass) run(users []string) error {
	roles, err := p.bot.session.GuildRoles(p.guildID, discordgo.WithContext(p.ctx))
	if err != nil {
		return err
	}
	p.setRoles(roles)
	for _, id := range users {
		p.fixRole(id)
	}
	channels, err := p.bot.session.GuildChannels(p.guildID, discordgo.WithContext(p.ctx))
	if err != nil {
		return err
	}
	here := map[string]bool{"": true}
	var wg sync.WaitGroup
	slots := make(chan struct{}, muteSyncChannels)
	for _, channel := range channels {
		here[channel.ID] = true
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer p.bot.recoverPanic("mute channel")
			defer wg.Done()
			defer func() { <-slots }()
			p.fixChannel(channel)
		}()
	}
	wg.Wait()
	gone := map[string]bool{}
	for id := range p.priors {
		gone[id] = !here[id]
	}
	for _, item := range p.mutes {
		gone[item.ChannelID] = !here[item.ChannelID]
	}
	for id, missing := range gone {
		if missing {
			p.bot.forgetMuteChannel(p.ctx, p.guildID, id)
		}
	}
	return p.ctx.Err()
}

func (b *Bot) forgetMuteChannel(ctx context.Context, guildID, channelID string) {
	if err := b.store.ForgetMuteChannel(ctx, guildID, channelID); err != nil {
		b.log.Error("forget muted channel", "guild", guildID, "channel", channelID, "err", err)
	}
}

func (p *mutePass) remember(userID string, member *discordgo.Member, err error) muteMember {
	out := muteMember{err: err}
	if err == nil {
		out.here, out.roles = true, slices.Clone(member.Roles)
		for id, role := range p.roles {
			if id == p.guildID || slices.Contains(out.roles, id) {
				out.base |= role.Permissions
			}
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.members[userID] = out
	if err != nil && statusOf(err) != 404 {
		p.late[userID] = true
	}
	return out
}

func (p *mutePass) member(userID string) muteMember {
	p.mu.Lock()
	known, ok := p.members[userID]
	p.mu.Unlock()
	if ok {
		return known
	}
	member, err := p.bot.session.GuildMember(p.guildID, userID, discordgo.WithContext(p.ctx))
	return p.remember(userID, member, err)
}

func (p *mutePass) flag(set map[string]bool, userID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	set[userID] = true
}

// fixRole gives the Muted role to a member muted across the server, and takes it back
// from one who no longer is.
func (p *mutePass) fixRole(userID string) {
	defer lockGuard(&muteUserGuards, p.guildID+userID)()
	rows, err := p.bot.store.UserMutes(p.ctx, p.guildID, userID)
	if err != nil {
		p.bot.log.Error("load mute", "guild", p.guildID, "user", userID, "err", err)
		p.flag(p.late, userID)
		return
	}
	index := slices.IndexFunc(rows, func(m store.Mute) bool { return m.ChannelID == "" })
	if index < 0 {
		return
	}
	row := rows[index]
	session, at := p.bot.session, discordgo.WithContext(p.ctx)
	member, err := session.GuildMember(p.guildID, userID, at)
	known := p.remember(userID, member, err)
	if !known.here {
		return
	}
	active := row.Active(time.Now())
	if active && p.roleID == "" {
		return
	}
	if active && !slices.Contains(known.roles, p.roleID) {
		if err := session.GuildMemberRoleAdd(p.guildID, userID, p.roleID, at, discordgo.WithAuditLogReason("Muted")); err != nil {
			p.bot.log.Warn("give muted role", "guild", p.guildID, "user", userID, "err", err)
			p.flag(p.late, userID)
			return
		}
		member.Roles = append(member.Roles, p.roleID)
	}
	if active && row.RoleID == p.roleID {
		p.remember(userID, member, nil)
		return
	}
	if old := row.RoleID; p.roles[old] != nil && slices.Contains(member.Roles, old) {
		if err := session.GuildMemberRoleRemove(p.guildID, userID, old, at, discordgo.WithAuditLogReason("Mute ended")); err != nil && statusOf(err) != 404 {
			p.bot.log.Warn("take muted role", "guild", p.guildID, "user", userID, "err", err)
			p.flag(p.stuck, userID)
			return
		}
		member.Roles = slices.DeleteFunc(member.Roles, func(id string) bool { return id == old })
	}
	p.remember(userID, member, nil)
	if active {
		if err := p.bot.store.SetMuteRole(p.ctx, row.ID, p.roleID); err != nil {
			p.flag(p.late, userID)
		}
	}
}

// plan adds the current mutes to a channel's rules. plain has no mutes in it, and old is
// what is saved about the members muted there now.
func (p *mutePass) plan(channel *discordgo.Channel, plain []domain.ChannelRule, mutes []store.Mute, old []domain.MutePrior) ([]domain.ChannelRule, []domain.MutePrior) {
	now := time.Now()
	roleID := ""
	if p.cfg.Enabled || slices.ContainsFunc(mutes, func(m store.Mute) bool { return m.ChannelID == "" && m.Active(now) }) {
		roleID = p.roleID
	}
	base, _ := domain.ApplyMutes(plain, roleID, nil)
	// New channels copy their category, so it gets the role too. Members are left out: a
	// copied member rule would look like one somebody set on purpose.
	if channel.Type == discordgo.ChannelTypeGuildCategory {
		return base, nil
	}
	var users []string
	for _, item := range mutes {
		if !item.Active(now) || slices.Contains(users, item.UserID) {
			continue
		}
		had := slices.ContainsFunc(old, func(prior domain.MutePrior) bool { return prior.UserID == item.UserID })
		if item.ChannelID == channel.ID || item.ChannelID == "" && p.needsOwnRule(base, roleID, item.UserID, had) {
			users = append(users, item.UserID)
		}
	}
	slices.Sort(users)
	return domain.ApplyMutes(plain, roleID, users)
}

// needsOwnRule reports whether the Muted role alone leaves a member able to talk.
func (p *mutePass) needsOwnRule(rules []domain.ChannelRule, roleID, userID string, had bool) bool {
	p.mu.Lock()
	_, known := p.members[userID]
	p.mu.Unlock()
	if !known && !had && roleID != "" && !slices.ContainsFunc(rules, func(rule domain.ChannelRule) bool {
		return rule.Allow&domain.ChannelLockPerms != 0 && rule.ID != p.guildID && (!rule.Member || rule.ID == userID)
	}) {
		return false
	}
	member := p.member(userID)
	// Someone who left keeps the rule they had, so it is there if they come back.
	if !member.here || domain.HasPermission(member.base, domain.PermAdministrator) {
		return had
	}
	return domain.RawChannelPermissions(member.base, p.guildID, userID, member.roles, domain.Overwrites(rules))&domain.ChannelLockPerms != 0
}

func (p *mutePass) fixChannel(channel *discordgo.Channel) {
	if channel.IsThread() {
		return
	}
	old, rules := p.priors[channel.ID], channelRules(channel)
	want, next := p.plan(channel, domain.StripMutes(rules, old), p.mutes, old)
	if sameRules(rules, want) && samePriors(old, next) {
		return
	}
	// Something differs. Look again with nobody else changing this channel.
	defer lockGuard(&channelLockGuards, channel.ID)()
	st := p.bot.store
	current, err := p.bot.session.Channel(channel.ID, discordgo.WithContext(p.ctx))
	if statusOf(err) == 404 {
		return
	}
	mutes, mutesErr := st.ListMutes(p.ctx, p.guildID)
	saved, priorsErr := st.MutePriors(p.ctx, p.guildID, channel.ID)
	if err := errors.Join(err, mutesErr, priorsErr); err != nil {
		p.report(channel, rules, want, p.mutes, old, err)
		return
	}
	channel, old, rules = current, saved[channel.ID], channelRules(current)
	want, next = p.plan(channel, domain.StripMutes(rules, old), mutes, old)
	// Saved first, so a crash halfway can still be undone.
	both := mergePriors(old, next)
	if !samePriors(old, both) {
		if err := st.SaveMutePriors(p.ctx, p.guildID, channel.ID, both); err != nil {
			p.report(channel, rules, want, mutes, old, err)
			return
		}
	}
	have, err := p.write(channel.ID, rules, want)
	if err != nil {
		p.report(channel, have, want, mutes, both, err)
		return
	}
	if !samePriors(both, next) {
		if err := st.SaveMutePriors(p.ctx, p.guildID, channel.ID, next); err != nil {
			p.report(channel, have, nil, mutes, both, err)
		}
	}
}

// write changes only the rules that differ, and returns the rules the channel has after.
func (p *mutePass) write(channelID string, rules, want []domain.ChannelRule) ([]domain.ChannelRule, error) {
	session, have := p.bot.session, slices.Clone(rules)
	options := []discordgo.RequestOption{discordgo.WithContext(p.ctx), discordgo.WithAuditLogReason("Mutes")}
	var failed error
	for _, rule := range want {
		index := slices.IndexFunc(have, func(item domain.ChannelRule) bool { return item.ID == rule.ID })
		if index >= 0 && have[index] == rule {
			continue
		}
		kind := discordgo.PermissionOverwriteTypeRole
		if rule.Member {
			kind = discordgo.PermissionOverwriteTypeMember
		}
		if err := session.ChannelPermissionSet(channelID, rule.ID, kind, rule.Allow, rule.Deny, options...); err != nil {
			failed = err
		} else if index >= 0 {
			have[index] = rule
		} else {
			have = append(have, rule)
		}
	}
	for _, rule := range rules {
		if slices.ContainsFunc(want, func(item domain.ChannelRule) bool { return item.ID == rule.ID }) {
			continue
		}
		if err := session.ChannelPermissionDelete(channelID, rule.ID, options...); err != nil && statusOf(err) != 404 {
			failed = err
		} else {
			have = slices.DeleteFunc(have, func(item domain.ChannelRule) bool { return item.ID == rule.ID })
		}
	}
	return have, failed
}

// report works out what a failed change means for each member.
func (p *mutePass) report(channel *discordgo.Channel, have, want []domain.ChannelRule, mutes []store.Mute, old []domain.MutePrior, cause error) {
	p.bot.log.Warn("mute channel", "guild", p.guildID, "channel", channel.ID, "err", cause)
	now := time.Now()
	for _, prior := range old {
		same := func(item domain.ChannelRule) bool { return item.Member && item.ID == prior.UserID }
		a, b := slices.IndexFunc(have, same), slices.IndexFunc(want, same)
		if want == nil || (a < 0) != (b < 0) || a >= 0 && have[a] != want[b] {
			p.flag(p.stuck, prior.UserID)
		}
	}
	if channel.Type == discordgo.ChannelTypeGuildCategory {
		return
	}
	for _, item := range mutes {
		if !item.Active(now) {
			continue
		}
		open := false
		switch item.ChannelID {
		case channel.ID:
			open = !slices.ContainsFunc(have, func(rule domain.ChannelRule) bool {
				return rule.Member && rule.ID == item.UserID && rule.Deny&domain.ChannelLockPerms == domain.ChannelLockPerms && rule.Allow&domain.ChannelLockPerms == 0
			})
		case "":
			member := p.member(item.UserID)
			bits := domain.ChannelPermissions(member.base, p.guildID, item.UserID, member.roles, domain.Overwrites(have))
			open = member.here && !domain.HasPermission(member.base, domain.PermAdministrator) && bits&domain.ChannelLockPerms != 0
		}
		if open {
			p.mu.Lock()
			p.leaks[item.ID] = append(p.leaks[item.ID], channel.ID)
			p.mu.Unlock()
		}
	}
}

// settle records which mutes are finished with and which need another look.
func (p *mutePass) settle(users []string) {
	// The pass may have run out of time, and this still has to be saved.
	ctx, cancel := contextTimeout()
	defer cancel()
	for _, item := range p.mutes {
		if item.SyncAt == nil || !slices.Contains(users, item.UserID) {
			continue
		}
		ended, now := item.EndedAt != nil, time.Now()
		if !ended && !item.Active(now) {
			continue
		}
		done := !p.late[item.UserID] && (ended && !p.stuck[item.UserID] || !ended && len(p.leaks[item.ID]) == 0)
		if ended && item.Notify {
			p.bot.noteMuteEnded(ctx, item, p.othersFor(item), done)
		}
		var err error
		if done || !ended && item.Attempts >= maxMuteChecks {
			err = p.bot.store.SettleMute(ctx, item)
		} else {
			err = p.bot.store.RetryMute(ctx, item.ID)
		}
		if err != nil {
			p.bot.log.Error("settle mute", "guild", p.guildID, "user", item.UserID, "err", err)
		}
	}
}

// othersFor returns the mutes a member still has besides one.
func (p *mutePass) othersFor(item store.Mute) []store.Mute {
	var out []store.Mute
	now := time.Now()
	for _, other := range p.mutes {
		if other.UserID == item.UserID && other.ChannelID != item.ChannelID && other.Active(now) {
			out = append(out, other)
		}
	}
	return out
}

// requeue asks the scheduler to come back for whatever a single channel's check left open.
func (p *mutePass) requeue() {
	for _, item := range p.mutes {
		if len(p.leaks[item.ID]) == 0 && !p.stuck[item.UserID] && !p.late[item.UserID] {
			continue
		}
		if err := p.bot.store.RetryMute(p.ctx, item.ID); err != nil {
			p.bot.log.Error("requeue mute", "guild", p.guildID, "err", err)
		}
	}
}

// syncMuteChannel puts mutes back on one channel after something rewrote its permissions.
func (b *Bot) syncMuteChannel(guildID, channelID string) {
	ctx, cancel := contextTimeout()
	defer cancel()
	p, err := b.newMutePass(ctx, guildID)
	if err != nil {
		b.log.Error("load mutes", "guild", guildID, "err", err)
		return
	}
	if p.idle() {
		return
	}
	channel, err := b.session.Channel(channelID, discordgo.WithContext(ctx))
	if err == nil {
		b.checkMuteChannel(p, channel, nil)
		return
	}
	b.log.Warn("mute channel", "guild", guildID, "channel", channelID, "err", err)
	if statusOf(err) != 404 {
		_ = b.store.RecheckMutes(ctx, guildID)
	}
}

func (b *Bot) checkMuteChannel(p *mutePass, channel *discordgo.Channel, roles []*discordgo.Role) {
	if len(roles) == 0 {
		var err error
		if roles, err = b.session.GuildRoles(p.guildID, discordgo.WithContext(p.ctx)); err != nil {
			b.log.Warn("mute channel", "guild", p.guildID, "channel", channel.ID, "err", err)
			_ = b.store.RecheckMutes(p.ctx, p.guildID)
			return
		}
	}
	p.setRoles(roles)
	p.fixChannel(channel)
	p.requeue()
}

// muteChannelEvent checks a channel Discord says is new or changed. The bot's own changes
// come back as events too, so this asks Discord as little as it can when nothing is off.
func (b *Bot) muteChannelEvent(channel *discordgo.Channel) {
	if channel == nil || channel.GuildID == "" || channel.IsThread() {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	p, err := b.newMutePass(ctx, channel.GuildID)
	if err != nil {
		b.log.Error("load mutes", "guild", channel.GuildID, "err", err)
		return
	}
	if p.idle() {
		return
	}
	var roles []*discordgo.Role
	if guild, err := b.session.State.Guild(channel.GuildID); err == nil {
		b.session.State.RLock()
		roles = slices.Clone(guild.Roles)
		b.session.State.RUnlock()
	}
	b.checkMuteChannel(p, channel, roles)
}

func (b *Bot) onChannelCreate(_ *discordgo.Session, event *discordgo.ChannelCreate) {
	if event != nil {
		b.muteChannelEvent(event.Channel)
	}
}

func (b *Bot) onChannelDelete(_ *discordgo.Session, event *discordgo.ChannelDelete) {
	if event == nil || event.Channel == nil || event.GuildID == "" {
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	b.forgetMuteChannel(ctx, event.GuildID, event.Channel.ID)
}

// onRoleDelete falls back to a rule for each muted member when the Muted role is deleted.
func (b *Bot) onRoleDelete(_ *discordgo.Session, event *discordgo.GuildRoleDelete) {
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, err := b.store.GetMuteConfig(ctx, event.GuildID)
	if err == nil && cfg.RoleID == event.RoleID {
		err = b.store.RecheckMutes(ctx, event.GuildID)
	}
	if err != nil {
		b.log.Error("muted role deleted", "guild", event.GuildID, "err", err)
	}
}

// keepMuted checks a member who joined, or whose roles changed. A new role may let a
// muted member talk somewhere, and leaving the server drops the Muted role.
func (b *Bot) keepMuted(guildID, userID string, joined bool) {
	ctx, cancel := context.WithTimeout(context.Background(), muteSyncTimeout)
	defer cancel()
	rows, err := b.store.UserMutes(ctx, guildID, userID)
	if err != nil {
		b.log.Error("load mutes", "guild", guildID, "user", userID, "err", err)
		return
	}
	now := time.Now()
	if slices.ContainsFunc(rows, func(m store.Mute) bool { return m.Active(now) && (joined || m.ChannelID == "") }) {
		// Queued first, so a failure here is picked up by the scheduler.
		if err := b.store.RecheckUserMutes(ctx, guildID, userID); err != nil {
			b.log.Error("queue mutes", "guild", guildID, "user", userID, "err", err)
		}
		_, _ = b.syncMutes(ctx, guildID, []string{userID})
	}
}

// SyncMutes checks every mute in a server in the background, after its settings change.
func (b *Bot) SyncMutes(guildID string) {
	b.goSafe("mutes", func() {
		ctx, cancel := context.WithTimeout(context.Background(), muteSyncTimeout)
		defer cancel()
		if err := b.store.RecheckMutes(ctx, guildID); err != nil {
			b.log.Error("queue mutes", "guild", guildID, "err", err)
		}
		_, _ = b.syncMutes(ctx, guildID, nil)
	})
}

// RunDueMutes ends mutes whose time is up, and retries whatever Discord refused before.
func (b *Bot) RunDueMutes(ctx context.Context) {
	if err := b.store.ExpireMutes(ctx); err != nil {
		b.log.Error("expire mutes", "err", err)
		return
	}
	guilds, err := b.store.DueMuteGuilds(ctx)
	if err != nil {
		b.log.Error("due mutes", "err", err)
		return
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, muteSyncChannels)
	for _, guildID := range guilds {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer b.recoverPanic("mutes")
			defer wg.Done()
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(ctx, muteSyncTimeout)
			defer cancel()
			_, _ = b.syncMutes(ctx, guildID, nil)
		}()
	}
	wg.Wait()
}

func sameRules(a, b []domain.ChannelRule) bool {
	byID := func(rules []domain.ChannelRule) map[string]domain.ChannelRule {
		out := map[string]domain.ChannelRule{}
		for _, rule := range rules {
			out[rule.ID] = rule
		}
		return out
	}
	return maps.Equal(byID(a), byID(b))
}

func priorsByUser(priors []domain.MutePrior) map[string]domain.MutePrior {
	out := map[string]domain.MutePrior{}
	for _, prior := range priors {
		out[prior.UserID] = prior
	}
	return out
}

func samePriors(a, b []domain.MutePrior) bool {
	return maps.Equal(priorsByUser(a), priorsByUser(b))
}

// mergePriors keeps what was saved for members being unmuted beside what is new.
func mergePriors(old, next []domain.MutePrior) []domain.MutePrior {
	all := priorsByUser(old)
	maps.Copy(all, priorsByUser(next))
	return slices.Collect(maps.Values(all))
}
