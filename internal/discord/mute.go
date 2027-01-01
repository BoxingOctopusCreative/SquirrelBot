package discord

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

var (
	muteAccess = access{perm: domain.PermModerateMembers, mod: true, admin: true}

	errMuteStore = errors.New("I could not read or save that. Nothing changed. Try again.")
)

// muteRequest is one /mute or /unmute, for every member it names.
type muteRequest struct {
	guild   store.Guild
	channel *discordgo.Channel
	targets []*discordgo.User
	reason  string
	seconds *int
	endsAt  *time.Time
}

func (r muteRequest) channelID() string {
	if r.channel == nil {
		return ""
	}
	return r.channel.ID
}

// muteResult is how it went for one member.
type muteResult struct {
	user   *discordgo.User
	name   string
	failed error
	notes  []string
}

func (r *muteResult) note(format string, args ...any) {
	r.notes = append(r.notes, fmt.Sprintf(format, args...))
}

func (b *Bot) muteCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	guild, ok := b.permit(i, muteAccess)
	if !ok {
		return
	}
	req := muteRequest{guild: guild, targets: muteTargets(i)}
	var err error
	if req.reason, err = domain.CleanReason(optionString(i, "reason")); err == nil && req.reason == "" {
		err = errors.New("Add a reason.")
	}
	if err == nil && len(req.targets) == 0 {
		err = errors.New("Choose a member.")
	}
	if raw := optionString(i, "duration"); err == nil && raw != "" {
		var length time.Duration
		if length, err = domain.ParseDuration(raw); err == nil {
			err = domain.ValidateMute(length)
		}
		seconds, ends := int(length.Seconds()), time.Now().Add(length)
		req.seconds, req.endsAt = &seconds, &ends
	}
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	if err := deferReply(s, i, false); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), muteSyncTimeout)
	defer cancel()
	cfg, err := b.store.GetMuteConfig(ctx, i.GuildID)
	switch {
	case err != nil:
		b.log.Error("mute config", "guild", i.GuildID, "err", err)
		err = errMuteStore
	case !cfg.Enabled:
		err = errors.New("Mutes are off. Someone who can manage the bot can turn them on in the dashboard, under Mutes.")
	case option(i, "channel") != nil:
		req.channel, err = b.muteChannel(ctx, i)
	case cfg.RoleID == "":
		err = errors.New("No Muted role is chosen. Someone who can manage the bot can pick one in the dashboard, under Mutes.")
	default:
		if err = b.canAssign(i.GuildID, cfg.RoleID); err != nil {
			err = fmt.Errorf("I can't give the Muted role. %w", err)
		}
	}
	if err != nil {
		editReply(s, i, err.Error())
		return
	}

	results := make([]*muteResult, 0, len(req.targets))
	for _, target := range req.targets {
		result := &muteResult{user: target, name: display(target, nil)}
		result.failed = b.startMute(ctx, i, req, cfg, result)
		results = append(results, result)
	}
	if done := succeeded(results); len(done) > 0 {
		pass, err := b.syncMutes(ctx, i.GuildID, done)
		b.checkStarted(ctx, req, pass, err, results)
	}
	b.recordMutes(ctx, i, "mute", req, results)
	scope := "across the server"
	if req.channel != nil {
		scope = "in <#" + req.channel.ID + ">"
	}
	head := fmt.Sprintf("Muted %s until %s. Reason: %s", scope, muteEnd(req.endsAt), clipField(req.reason, 300))
	editReply(s, i, muteReply(head, "Not muted", results))
}

// startMute saves one member's mute. Changing channels is left to syncMutes.
func (b *Bot) startMute(ctx context.Context, i *discordgo.InteractionCreate, req muteRequest, cfg store.MuteConfig, result *muteResult) error {
	target, at := result.user, discordgo.WithContext(ctx)
	member, err := b.session.GuildMember(i.GuildID, target.ID, at)
	if err != nil {
		return errors.New(discordFailure(err))
	}
	result.name = display(target, member)
	if err := b.checkMuteTarget(i, target.ID, member.Roles); err != nil {
		return err
	}
	roles, err := b.session.GuildRoles(i.GuildID, at)
	if err != nil {
		return errors.New("I could not read this server's roles.")
	}
	for _, role := range roles {
		if slices.Contains(member.Roles, role.ID) && domain.HasPermission(role.Permissions, domain.PermAdministrator) {
			return errors.New("They are an administrator. Discord lets administrators talk everywhere, so a mute would do nothing.")
		}
	}
	defer lockGuard(&muteUserGuards, i.GuildID+target.ID)()
	rows, err := b.store.UserMutes(ctx, i.GuildID, target.ID)
	if err != nil {
		b.log.Error("load mute", "guild", i.GuildID, "user", target.ID, "err", err)
		return errMuteStore
	}
	now := time.Now()
	for _, row := range rows {
		if row.Active(now) && row.ChannelID == req.channelID() {
			result.note("already muted until %s, so this replaces it", muteEnd(row.EndsAt))
		} else if row.Active(now) {
			result.note("also muted %s", muteScope(row))
		}
	}
	gave := false
	if req.channel == nil && !memberHas(member, cfg.RoleID) {
		err := b.session.GuildMemberRoleAdd(i.GuildID, target.ID, cfg.RoleID, at, discordgo.WithAuditLogReason(domain.AuditReason(req.reason)))
		if err != nil {
			b.log.Warn("give muted role", "guild", i.GuildID, "user", target.ID, "err", err)
			if status := statusOf(err); status < 400 || status >= 500 {
				_ = b.session.GuildMemberRoleRemove(i.GuildID, target.ID, cfg.RoleID, at)
			}
			return errors.New(discordFailure(err))
		}
		gave = true
	}
	actorID, actorName := actor(i)
	mute := store.Mute{
		GuildID: i.GuildID, UserID: target.ID, ChannelID: req.channelID(), UserName: result.name,
		ModeratorID: actorID, ModeratorName: actorName, Reason: req.reason, EndsAt: req.endsAt,
	}
	if req.channel == nil {
		mute.RoleID = cfg.RoleID
	}
	if err := b.store.SaveMute(ctx, mute); err != nil {
		b.log.Error("save mute", "guild", i.GuildID, "user", target.ID, "err", err)
		if gave {
			_ = b.session.GuildMemberRoleRemove(i.GuildID, target.ID, cfg.RoleID, at)
		}
		return errMuteStore
	}
	return nil
}

// checkStarted turns what Discord refused into what the moderator needs to know.
func (b *Bot) checkStarted(ctx context.Context, req muteRequest, pass *mutePass, syncErr error, results []*muteResult) {
	for _, result := range results {
		if result.failed != nil {
			continue
		}
		var leaks []string
		late := syncErr != nil
		if pass != nil {
			late = late || pass.late[result.user.ID]
			for _, item := range pass.mutes {
				if item.UserID == result.user.ID && item.ChannelID == req.channelID() {
					leaks = pass.leaks[item.ID]
				}
			}
		}
		switch {
		case req.channel == nil && len(leaks) > 0:
			result.note("**can still talk in %s**, because I can't change permissions there", channelMentions(leaks))
		case req.channel == nil && late || syncErr != nil:
			result.note("**I could not check every channel yet**, so I will keep trying")
		case len(leaks) > 0:
			if _, err := b.store.EndMute(ctx, pass.guildID, result.user.ID, req.channel.ID); err != nil {
				b.log.Error("undo mute", "guild", pass.guildID, "user", result.user.ID, "err", err)
			}
			result.failed = errors.New("I could not change permissions in that channel. Check that I can see it and have Manage Roles there.")
		}
	}
}

func (b *Bot) unmuteCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	guild, ok := b.permit(i, muteAccess)
	if !ok {
		return
	}
	req := muteRequest{guild: guild, targets: muteTargets(i)}
	var err error
	if req.reason, err = domain.CleanReason(optionString(i, "reason")); err == nil && len(req.targets) == 0 {
		err = errors.New("Choose a member.")
	}
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	if err := deferReply(s, i, false); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), muteSyncTimeout)
	defer cancel()
	if option(i, "channel") != nil {
		if req.channel, err = b.muteChannel(ctx, i); err != nil {
			editReply(s, i, err.Error())
			return
		}
	}
	cfg, err := b.store.GetMuteConfig(ctx, i.GuildID)
	if err != nil {
		b.log.Error("mute config", "guild", i.GuildID, "err", err)
		editReply(s, i, errMuteStore.Error())
		return
	}
	results := make([]*muteResult, 0, len(req.targets))
	for _, target := range req.targets {
		result := &muteResult{user: target, name: display(target, nil)}
		result.failed = b.endMute(ctx, i, req, cfg, result)
		results = append(results, result)
	}
	if done := succeeded(results); len(done) > 0 {
		pass, err := b.syncMutes(ctx, i.GuildID, done)
		for _, result := range results {
			if id := result.user.ID; result.failed == nil && (err != nil || pass.stuck[id] || pass.late[id]) {
				result.note("**Discord has not put everything back yet**, so I will keep trying")
			}
		}
	}
	b.recordMutes(ctx, i, "unmute", req, results)
	head := "Ended the mute across the server."
	if req.channel != nil {
		head = fmt.Sprintf("Ended the mute in <#%s>.", req.channel.ID)
	}
	if req.reason != "" {
		head += " Reason: " + clipField(req.reason, 300)
	}
	editReply(s, i, muteReply(head, "Not unmuted", results))
}

func (b *Bot) endMute(ctx context.Context, i *discordgo.InteractionCreate, req muteRequest, cfg store.MuteConfig, result *muteResult) error {
	target, at := result.user, discordgo.WithContext(ctx)
	// A member who left can still be unmuted.
	var roles []string
	member, err := b.session.GuildMember(i.GuildID, target.ID, at)
	if err == nil {
		roles, result.name = member.Roles, display(target, member)
	} else if statusOf(err) != 404 {
		return errors.New(discordFailure(err))
	}
	if err := b.checkMuteTarget(i, target.ID, roles); err != nil {
		return err
	}
	defer lockGuard(&muteUserGuards, i.GuildID+target.ID)()
	rows, err := b.store.UserMutes(ctx, i.GuildID, target.ID)
	if err != nil {
		b.log.Error("load mute", "guild", i.GuildID, "user", target.ID, "err", err)
		return errMuteStore
	}
	var others []store.Mute
	pending, now := false, time.Now()
	for _, row := range rows {
		if row.ChannelID == req.channelID() {
			pending = !row.Active(now)
		} else if row.Active(now) {
			others = append(others, row)
		}
	}
	_, err = b.store.EndMute(ctx, i.GuildID, target.ID, req.channelID())
	if errors.Is(err, store.ErrNotFound) {
		switch {
		case pending:
			return errors.New("That mute is already over. I am still putting their permissions back.")
		case req.channel == nil && cfg.RoleID != "" && slices.Contains(roles, cfg.RoleID):
			if err := b.session.GuildMemberRoleRemove(i.GuildID, target.ID, cfg.RoleID, at, discordgo.WithAuditLogReason(domain.AuditReason(req.reason))); err != nil {
				return errors.New(discordFailure(err))
			}
			result.note("someone gave them the Muted role by hand, and I took it back")
		case len(others) > 0 && req.channel == nil:
			return fmt.Errorf("They are not muted across the server. They are muted %s. Use the `channel` option to end that.", muteScopes(others))
		case len(others) > 0:
			return fmt.Errorf("They are not muted in that channel. They are muted %s.", muteScopes(others))
		default:
			return errors.New("They are not muted.")
		}
	} else if err != nil {
		b.log.Error("end mute", "guild", i.GuildID, "user", target.ID, "err", err)
		return errMuteStore
	}
	if len(others) > 0 {
		result.note("**still muted** %s", muteScopes(others))
	}
	return nil
}

// recordMutes opens a case, tells the member and writes the mod log for each success.
func (b *Bot) recordMutes(ctx context.Context, i *discordgo.InteractionCreate, action string, req muteRequest, results []*muteResult) {
	where, place := "server-wide", b.guildName(i.GuildID)
	if req.channel != nil {
		where = "in #" + req.channel.Name
		place = where + " in " + place
	}
	actorID, actorName := actor(i)
	for _, result := range results {
		if result.failed != nil {
			continue
		}
		created, err := b.store.CreateCase(ctx, store.NewCase{
			GuildID: i.GuildID, Action: action, TargetID: result.user.ID, TargetName: result.name,
			ModeratorID: actorID, ModeratorName: actorName,
			Reason: strings.TrimSpace(req.reason + " (" + where + ")"), DurationSeconds: req.seconds,
		})
		title := "Mute"
		if action == "unmute" {
			title = "Unmute"
		}
		if err != nil {
			b.log.Error("create case", "guild", i.GuildID, "err", err)
			result.note("I could not record the case")
		} else {
			title = fmt.Sprintf("Case #%d · %s", created.CaseNumber, action)
			result.notes = append([]string{fmt.Sprintf("case #%d", created.CaseNumber)}, result.notes...)
		}
		text := fmt.Sprintf("A moderator ended your mute %s.", dmPlace(req, place))
		ends := ""
		if action == "mute" {
			text = fmt.Sprintf("A moderator muted you %s until %s. Reason: %s", dmPlace(req, place), muteEndPlain(req.endsAt), req.reason)
			ends = "\nUntil " + muteEnd(req.endsAt)
		}
		b.dm(result.user.ID, text)
		b.sendLog(req.guild.ModLogChannelID, &discordgo.MessageEmbed{
			Title:       title,
			Description: fmt.Sprintf("<@%s> · %s%s\n%s", result.user.ID, where, ends, reasonOrNone(req.reason)),
			Color:       colorFor(action),
			Fields:      []*discordgo.MessageEmbedField{{Name: "Moderator", Value: "<@" + actorID + ">"}},
		})
	}
}

func dmPlace(req muteRequest, place string) string {
	if req.channel != nil {
		return place
	}
	return "across " + place
}

// noteMuteEnded logs a mute that ran out.
func (b *Bot) noteMuteEnded(ctx context.Context, item store.Mute, others []store.Mute, done bool) {
	claimed, err := b.store.ClaimMuteNotice(ctx, item.ID)
	if err != nil {
		b.log.Error("mute notice", "guild", item.GuildID, "err", err)
	}
	if !claimed {
		return
	}
	text := fmt.Sprintf("<@%s> is no longer muted %s.", item.UserID, muteScope(store.Mute{ChannelID: item.ChannelID}))
	if len(others) > 0 {
		text = fmt.Sprintf("The mute %s ended for <@%s>. They are still muted %s.", muteScope(store.Mute{ChannelID: item.ChannelID}), item.UserID, muteScopes(others))
	}
	if !done {
		text += " Discord has not put everything back yet, so I will keep trying."
	}
	guild, err := b.store.GetGuild(ctx, item.GuildID)
	if err != nil {
		b.log.Error("mute notice", "guild", item.GuildID, "err", err)
		return
	}
	b.sendLog(guild.ModLogChannelID, &discordgo.MessageEmbed{
		Title: "Mute ended", Description: text, Color: colorMist,
		Fields: []*discordgo.MessageEmbedField{{Name: "Muted by", Value: "<@" + item.ModeratorID + ">"}},
	})
	place := "across " + b.guildName(item.GuildID)
	if item.ChannelID != "" {
		place = "in <#" + item.ChannelID + "> in " + b.guildName(item.GuildID)
	}
	b.dm(item.UserID, "Your mute "+place+" is over.")
}

// mutedIn reports whether a member is muted across the server or in one of the channels.
// The bot posts confessions and introductions for members, which must not get around a mute.
func (b *Bot) mutedIn(ctx context.Context, guildID, userID string, channelIDs ...string) bool {
	rows, err := b.store.UserMutes(ctx, guildID, userID)
	if err != nil {
		b.log.Error("load mutes", "guild", guildID, "user", userID, "err", err)
		return false
	}
	now := time.Now()
	return slices.ContainsFunc(rows, func(m store.Mute) bool {
		return m.Active(now) && (m.ChannelID == "" || slices.Contains(channelIDs, m.ChannelID))
	})
}

func (b *Bot) checkMuteTarget(i *discordgo.InteractionCreate, targetID string, roles []string) error {
	actorID, _ := actor(i)
	return b.outranks(i.GuildID, actorID, targetID, i.Member.Roles, roles)
}

// muteChannel reads the channel option. A moderator can only pick a channel they can see.
func (b *Bot) muteChannel(ctx context.Context, i *discordgo.InteractionCreate) (*discordgo.Channel, error) {
	picked, at := optionChannel(i, "channel"), discordgo.WithContext(ctx)
	if picked == nil {
		return nil, errors.New("Pick a channel in this server.")
	}
	channel, err := b.session.Channel(picked.ID, at)
	if err != nil || channel.GuildID != i.GuildID {
		return nil, errors.New("I can't see that channel.")
	}
	switch channel.Type {
	case discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews, discordgo.ChannelTypeGuildForum, discordgo.ChannelTypeGuildMedia:
	default:
		return nil, errors.New("Pick a text channel, an announcement channel, or a forum. Its threads are covered too.")
	}
	if channel.ID == i.ChannelID || domain.HasPermission(i.Member.Permissions, domain.PermAdministrator) {
		return channel, nil
	}
	roles, err := b.session.GuildRoles(i.GuildID, at)
	if err != nil {
		return nil, errors.New("I could not read this server's roles.")
	}
	var base int64
	for _, role := range roles {
		if role.ID == i.GuildID || slices.Contains(i.Member.Roles, role.ID) {
			base |= role.Permissions
		}
	}
	if domain.ChannelPermissions(base, i.GuildID, i.Member.User.ID, i.Member.Roles, permissionRules(channel)) == 0 {
		return nil, errors.New("You can only do that in a channel you can see.")
	}
	return channel, nil
}

func muteTargets(i *discordgo.InteractionCreate) []*discordgo.User {
	var out []*discordgo.User
	for number := 1; number <= domain.MaxMuteMembers; number++ {
		name := "user"
		if number > 1 {
			name = fmt.Sprintf("user%d", number)
		}
		target := optionUser(i, name)
		if target != nil && !slices.ContainsFunc(out, func(user *discordgo.User) bool { return user.ID == target.ID }) {
			out = append(out, target)
		}
	}
	return out
}

func succeeded(results []*muteResult) []string {
	var out []string
	for _, result := range results {
		if result.failed == nil {
			out = append(out, result.user.ID)
		}
	}
	return out
}

// muteReply names every member. Discord cuts a message off at 2000 characters, so long
// details are trimmed rather than losing anyone from the list.
func muteReply(head, failedHead string, results []*muteResult) string {
	const most, each = 2000, 145
	reply := muteLines(head, failedHead, results, most)
	if utf8.RuneCountInString(reply) > most {
		reply = muteLines(head, failedHead, results, each)
	}
	return reply
}

func muteLines(head, failedHead string, results []*muteResult, most int) string {
	fit := func(line string) string {
		if utf8.RuneCountInString(line) <= most {
			return line
		}
		line = string([]rune(line)[:most])
		return line[:strings.LastIndex(line, " ")] + "…"
	}
	var done, failed []string
	for _, result := range results {
		line := "• <@" + result.user.ID + ">"
		if result.failed != nil {
			failed = append(failed, fit(line+": "+result.failed.Error()))
			continue
		}
		if len(result.notes) > 0 {
			line += ": " + strings.Join(result.notes, "; ")
		}
		done = append(done, fit(line))
	}
	var lines []string
	if len(done) > 0 {
		lines = append(append(lines, head), done...)
	}
	if len(failed) > 0 {
		lines = append(append(lines, "**"+failedHead+"**"), failed...)
	}
	return strings.Join(lines, "\n")
}

func muteEnd(at *time.Time) string {
	if at == nil {
		return "someone runs `/unmute`"
	}
	return fmt.Sprintf("<t:%d:f>", at.Unix())
}

func muteEndPlain(at *time.Time) string {
	if at == nil {
		return "a moderator ends it"
	}
	return muteEnd(at)
}

func muteScope(item store.Mute) string {
	scope := "across the server"
	if item.ChannelID != "" {
		scope = "in <#" + item.ChannelID + ">"
	}
	if item.EndsAt != nil {
		scope += " until " + muteEnd(item.EndsAt)
	}
	return scope
}

func muteScopes(items []store.Mute) string {
	const most = 3
	var out []string
	for index, item := range items {
		if index == most {
			out = append(out, fmt.Sprintf("in %d more channels", len(items)-most))
			break
		}
		out = append(out, muteScope(item))
	}
	return strings.Join(out, ", ")
}

func channelMentions(ids []string) string {
	const most = 3
	slices.Sort(ids)
	extra := ""
	if len(ids) > most {
		extra = fmt.Sprintf(" and %d more", len(ids)-most)
		ids = ids[:most]
	}
	return "<#" + strings.Join(ids, ">, <#") + ">" + extra
}
