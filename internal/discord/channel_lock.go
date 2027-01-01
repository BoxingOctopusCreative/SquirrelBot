package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

// lockPermissions are the permissions a lock changes. Discord lets the bot change only
// permissions it has itself.
var lockPermissions = []permission{permSend, permReact, permPublicThreads, permPrivateThreads, permSendThreads}

// channelLockGuards keeps two commands from changing one channel at the same time.
var channelLockGuards sync.Map

var errNotMoved = errors.New("Discord changed the permissions but did not move the channel. Run the command again.")

var errMutesNotSaved = errors.New(lockStoreFailure)

const lockStoreFailure = "I could not read or save this channel's lock. Nothing changed. Try again."

func (b *Bot) channelLockCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	guild, ok := b.permit(i, access{perm: domain.PermManageChannels, mod: true, admin: true})
	if !ok {
		return
	}
	if err := deferReply(s, i, false); err != nil {
		return
	}
	channelID := i.ChannelID
	if picked := optionChannel(i, "channel"); picked != nil {
		channelID = picked.ID
	}
	defer lockGuard(&channelLockGuards, channelID)()

	ctx, cancel := contextTimeout()
	defer cancel()
	job, err := b.loadChannelLock(ctx, i, channelID)
	if err != nil {
		editReply(s, i, err.Error())
		return
	}
	var reply, title string
	switch i.ApplicationCommandData().Name {
	case "lock":
		title = "Channel locked"
		reply, err = job.lock(false)
	case "archive":
		title = "Channel archived"
		reply, err = job.lock(true)
	case "unlock":
		title = "Channel unlocked"
		reply, err = job.unlock()
	default:
		title = "Channel unarchived"
		reply, err = job.unarchive()
	}
	if err != nil {
		editReply(s, i, err.Error())
		return
	}
	editReply(s, i, reply)
	b.sendLog(guild.ModLogChannelID, &discordgo.MessageEmbed{
		Title: title, Color: colorMist,
		Description: fmt.Sprintf("#%s (<#%s>)", job.channel.Name, job.channel.ID),
		Fields:      []*discordgo.MessageEmbedField{{Name: "Moderator", Value: "<@" + i.Member.User.ID + ">"}},
	})
}

// channelLockJob is one channel, read fresh from Discord and the database.
type channelLockJob struct {
	bot      *Bot
	ctx      context.Context
	guildID  string
	selfID   string
	audit    string
	cfg      store.ChannelLockConfig
	tickets  store.TicketConfig
	channel  *discordgo.Channel
	channels map[string]*discordgo.Channel
	roles    map[string]bool
	base     int64
	botRoles []string
	rules    []domain.ChannelRule
	saved    store.ChannelLock
	hasSaved bool
	// mutes puts mutes back on top of every change. rules and saved never have them.
	mutes *mutePass
}

func (b *Bot) loadChannelLock(ctx context.Context, i *discordgo.InteractionCreate, channelID string) (*channelLockJob, error) {
	if b.session.State.User == nil {
		return nil, errors.New("I am not connected.")
	}
	job := &channelLockJob{
		bot: b, ctx: ctx, guildID: i.GuildID, selfID: b.session.State.User.ID,
		audit:    fmt.Sprintf("/%s by %s", i.ApplicationCommandData().Name, i.Member.User.Username),
		channels: map[string]*discordgo.Channel{}, roles: map[string]bool{},
	}
	channels, err := b.session.GuildChannels(i.GuildID, discordgo.WithContext(ctx))
	if err != nil {
		return nil, errors.New("I could not read this server's channels.")
	}
	for _, channel := range channels {
		job.channels[channel.ID] = channel
	}
	job.channel = job.channels[channelID]
	if job.channel == nil {
		return nil, errors.New("Pick a channel in this server. I can't lock a single thread.")
	}
	switch job.channel.Type {
	case discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews, discordgo.ChannelTypeGuildForum, discordgo.ChannelTypeGuildMedia:
	default:
		return nil, errors.New("I can lock and archive text channels, announcement channels, and forums.")
	}

	roles, err := b.session.GuildRoles(i.GuildID, discordgo.WithContext(ctx))
	if err != nil {
		return nil, errors.New("I could not read this server's roles.")
	}
	self, err := b.session.GuildMember(i.GuildID, job.selfID, discordgo.WithContext(ctx))
	if err != nil {
		return nil, errors.New("I could not read my own roles.")
	}
	job.botRoles = self.Roles
	var memberBase int64
	for _, role := range roles {
		job.roles[role.ID] = true
		if role.ID == i.GuildID || domain.ContainsID(self.Roles, role.ID) {
			job.base |= role.Permissions
		}
		if role.ID == i.GuildID || domain.ContainsID(i.Member.Roles, role.ID) {
			memberBase |= role.Permissions
		}
	}
	// Archiving shows a channel to the allowed roles, so a moderator must not open one they can't see.
	sees := channelID == i.ChannelID || domain.HasPermission(i.Member.Permissions, domain.PermAdministrator) ||
		domain.ChannelPermissions(memberBase, i.GuildID, i.Member.User.ID, i.Member.Roles, permissionRules(job.channel)) != 0
	if !sees {
		return nil, errors.New("You can only do that to a channel you can see.")
	}

	if job.mutes, err = b.newMutePass(ctx, i.GuildID); err == nil {
		job.mutes.setRoles(roles)
		job.rules = domain.StripMutes(channelRules(job.channel), job.mutes.priors[channelID])
		job.cfg, err = b.store.GetChannelLockConfig(ctx, i.GuildID)
	}
	if err == nil {
		job.tickets, err = b.store.GetTicketConfig(ctx, i.GuildID)
	}
	if err == nil {
		job.saved, err = b.store.GetChannelLock(ctx, i.GuildID, channelID)
		job.hasSaved = err == nil
		if errors.Is(err, store.ErrNotFound) {
			err = nil
		}
	}
	if err != nil {
		b.log.Error("channel lock", "guild", i.GuildID, "channel", channelID, "err", err)
		return nil, errors.New(lockStoreFailure)
	}
	return job, nil
}

// lock locks the channel, or archives it. Doing it again applies the current settings.
func (j *channelLockJob) lock(archive bool) (string, error) {
	if !j.cfg.Enabled {
		return "", errors.New("Channel locks are off. Someone who can manage the bot can turn them on in the dashboard, under Channel Locks.")
	}
	if err := j.checkTickets(archive); err != nil {
		return "", err
	}
	next := j.saved
	// Someone may have undone the last lock by hand. What the channel looks like now is then what to go back to.
	undone := !domain.RulesLocked(j.rules, j.guildID) && !(next.Archived && j.channel.ParentID == j.cfg.ArchiveCategoryID)
	if !j.hasSaved || undone {
		next = store.ChannelLock{
			GuildID: j.guildID, ChannelID: j.channel.ID, ParentID: j.channel.ParentID, Overwrites: j.rules,
		}
	}
	if !archive && next.Archived {
		return "", fmt.Errorf("<#%s> is archived, so it is already locked. `/unarchive` brings it back.", j.channel.ID)
	}
	var parent *string
	if archive {
		if err := j.checkArchive(); err != nil {
			return "", err
		}
		next.Archived = true
		if j.channel.ParentID != j.cfg.ArchiveCategoryID {
			parent = &j.cfg.ArchiveCategoryID
		}
	} else {
		next.Locked = true
	}
	if missing := j.missing(); len(missing) > 0 {
		return "", missingLockPermissions(missing)
	}
	// Saved first, so a crash after Discord's change can still be undone.
	if err := j.bot.store.SaveChannelLock(j.ctx, next); err != nil {
		j.bot.log.Error("channel lock save", "guild", j.guildID, "channel", j.channel.ID, "err", err)
		return "", errors.New(lockStoreFailure)
	}
	if err := j.edit(j.lockedRules(next, archive), parent); err != nil {
		// Without an answer from Discord the change may have happened, so the saved state has to stay.
		if status := statusOf(err); status >= 400 && status < 500 || errors.Is(err, errMutesNotSaved) {
			j.rollBack()
		}
		return "", j.explain(err)
	}
	who := "Only administrators"
	if roles := j.allowedRoles(); len(roles) > 0 {
		who = "Only <@&" + strings.Join(roles, ">, <@&") + "> and administrators"
	}
	if archive {
		return fmt.Sprintf("Archived <#%s>. %s can see it or talk in it. `/unarchive` puts it back.", j.channel.ID, who), nil
	}
	return fmt.Sprintf("Locked <#%s>. %s can post, use threads, or react. `/unlock` puts it back.", j.channel.ID, who), nil
}

func (j *channelLockJob) unlock() (string, error) {
	switch {
	case !j.hasSaved:
		return "", fmt.Errorf("I have not locked <#%s>.", j.channel.ID)
	case j.saved.Archived:
		return "", fmt.Errorf("<#%s> is archived. Use `/unarchive` to bring it back.", j.channel.ID)
	}
	if err := j.edit(j.previousRules(j.saved), nil); err != nil {
		return "", j.explain(err)
	}
	j.forget()
	return fmt.Sprintf("Unlocked <#%s>. Its permissions are back to what they were.", j.channel.ID), nil
}

func (j *channelLockJob) unarchive() (string, error) {
	switch {
	case !j.hasSaved:
		return "", fmt.Errorf("I have not archived <#%s>.", j.channel.ID)
	case !j.saved.Archived:
		return "", fmt.Errorf("<#%s> is locked, not archived. Use `/unlock` to open it.", j.channel.ID)
	}
	parent, note := j.saved.ParentID, ""
	if parent != "" && j.channels[parent] == nil {
		parent, note = "", " Its old category is gone, so it has no category now."
	}
	if parent != "" && parent != j.channel.ParentID && j.full(parent) {
		return "", fmt.Errorf("The category %s is full. Discord allows 50 channels in a category. Make room there, then try again.", j.channels[parent].Name)
	}
	if !j.saved.Locked {
		if err := j.edit(j.previousRules(j.saved), &parent); err != nil {
			return "", j.explain(err)
		}
		j.forget()
		return fmt.Sprintf("Unarchived <#%s>. Its permissions are back to what they were.%s", j.channel.ID, note), nil
	}
	if err := j.edit(j.lockedRules(j.saved, false), &parent); err != nil {
		return "", j.explain(err)
	}
	next := j.saved
	next.Archived = false
	ctx, cancel := contextTimeout()
	defer cancel()
	if err := j.bot.store.SaveChannelLock(ctx, next); err != nil {
		j.bot.log.Error("channel lock save", "guild", j.guildID, "channel", j.channel.ID, "err", err)
		return "", fmt.Errorf("<#%s> is back, but I could not save that. Run `/unarchive` again.", j.channel.ID)
	}
	return fmt.Sprintf("Unarchived <#%s>. It was locked before, so it still is. `/unlock` opens it.%s", j.channel.ID, note), nil
}

// checkTickets keeps locks and tickets apart. A ticket sets its own permissions, and
// moving the panel's channel posts the panel again.
func (j *channelLockJob) checkTickets(archive bool) error {
	if archive && j.channel.ID == j.tickets.PanelChannelID && j.tickets.PanelMessageID != "" {
		return errors.New("The ticket panel is in that channel. Move the panel in the dashboard first.")
	}
	_, err := j.bot.store.TicketByChannel(j.ctx, j.guildID, j.channel.ID)
	if err == nil {
		return errors.New("That is a support ticket. Close the ticket instead.")
	}
	if !errors.Is(err, store.ErrNotFound) {
		j.bot.log.Error("channel lock ticket", "guild", j.guildID, "channel", j.channel.ID, "err", err)
		return errors.New(lockStoreFailure)
	}
	return nil
}

func (j *channelLockJob) checkArchive() error {
	if j.cfg.ArchiveCategoryID == "" {
		return errors.New("No archive category is chosen. Someone who can manage the bot can pick one in the dashboard, under Channel Locks.")
	}
	category := j.channels[j.cfg.ArchiveCategoryID]
	if category == nil || category.Type != discordgo.ChannelTypeGuildCategory {
		return errors.New("The archive category is gone. Pick another one in the dashboard, under Channel Locks.")
	}
	if j.channel.ParentID != category.ID && j.full(category.ID) {
		return errors.New("The archive category is full. Discord allows 50 channels in a category. Make room there, or pick another category in the dashboard.")
	}
	return nil
}

func (j *channelLockJob) full(categoryID string) bool {
	count := 0
	for _, channel := range j.channels {
		if channel.ParentID == categoryID {
			count++
		}
	}
	return count >= 50
}

// missing names the permissions the bot lacks. Discord counts a permission the bot has
// across the server or in the channel's category.
func (j *channelLockJob) missing() []string {
	here := domain.ChannelPermissions(j.base, j.guildID, j.selfID, j.botRoles, permissionRules(j.channel))
	if here == 0 {
		return []string{permView.name}
	}
	grantable := j.base
	if domain.HasPermission(j.base, domain.PermAdministrator) {
		grantable = ^int64(0)
	}
	if parent := j.channels[j.channel.ParentID]; parent != nil {
		grantable |= domain.ChannelPermissions(j.base, j.guildID, j.selfID, j.botRoles, permissionRules(parent))
	}
	var names []string
	for _, need := range []permission{permChannels, permRoles} {
		if here&need.bit == 0 {
			names = append(names, need.name)
		}
	}
	for _, need := range lockPermissions {
		if grantable&need.bit == 0 {
			names = append(names, need.name)
		}
	}
	return names
}

func missingLockPermissions(names []string) error {
	return fmt.Errorf("I need these permissions for that channel: %s. Turn them on for my role in Discord, or add me to the server again from the dashboard, then try again.", strings.Join(names, ", "))
}

func (j *channelLockJob) explain(err error) error {
	j.bot.log.Warn("channel lock", "guild", j.guildID, "channel", j.channel.ID, "err", err)
	if errors.Is(err, errNotMoved) || errors.Is(err, errMutesNotSaved) {
		return err
	}
	var rest *discordgo.RESTError
	if errors.As(err, &rest) && rest.Message != nil && rest.Message.Code == 30013 {
		return errors.New("That category is full. Discord allows 50 channels in a category. Make room there, then try again.")
	}
	switch status := statusOf(err); {
	case status == 403:
		if missing := j.missing(); len(missing) > 0 {
			return missingLockPermissions(missing)
		}
		return errors.New("Discord refused that, so nothing changed. Check that I can see and manage the channel and its category, and that I have every permission set on the channel.")
	case status == 404:
		return errors.New("That channel is gone.")
	case status >= 400 && status < 500:
		return errors.New("Discord refused that change, so nothing changed.")
	default:
		return errors.New("Discord did not confirm that change. Run the command again.")
	}
}

// edit changes the permissions and the category together, so a move can't leave the
// channel with the wrong permissions. A nil parent leaves the category alone. discordgo
// drops an empty list and an empty parent, and both mean something here.
func (j *channelLockJob) edit(rules []domain.ChannelRule, parent *string) error {
	old := j.mutes.priors[j.channel.ID]
	rules, next := j.mutes.plan(j.channel, rules, j.mutes.mutes, old)
	if !samePriors(old, next) {
		if err := j.bot.store.SaveMutePriors(j.ctx, j.guildID, j.channel.ID, mergePriors(old, next)); err != nil {
			return errMutesNotSaved
		}
	}
	err := j.write(rules, parent)
	status := statusOf(err)
	refused := status >= 400 && status < 500
	// Without an answer from Discord both stay saved, and the next check sorts it out.
	unsure := err != nil && !refused && !errors.Is(err, errNotMoved)
	ctx, cancel := contextTimeout()
	defer cancel()
	var saveErr error
	switch {
	case unsure:
		saveErr = j.bot.store.RecheckMutes(ctx, j.guildID)
	case !samePriors(old, next):
		keep := next
		if refused {
			keep = old
		}
		saveErr = j.bot.store.SaveMutePriors(ctx, j.guildID, j.channel.ID, keep)
	}
	if saveErr != nil {
		j.bot.log.Error("channel lock mutes", "guild", j.guildID, "channel", j.channel.ID, "err", saveErr)
	}
	return err
}

func (j *channelLockJob) write(rules []domain.ChannelRule, parent *string) error {
	overwrites := make([]*discordgo.PermissionOverwrite, 0, len(rules))
	for _, rule := range rules {
		kind := discordgo.PermissionOverwriteTypeRole
		if rule.Member {
			kind = discordgo.PermissionOverwriteTypeMember
		}
		overwrites = append(overwrites, &discordgo.PermissionOverwrite{ID: rule.ID, Type: kind, Allow: rule.Allow, Deny: rule.Deny})
	}
	body := map[string]any{"permission_overwrites": overwrites}
	if parent != nil {
		body["parent_id"] = nil
		if *parent != "" {
			body["parent_id"] = *parent
		}
	}
	endpoint := discordgo.EndpointChannel(j.channel.ID)
	raw, err := j.bot.session.RequestWithBucketID("PATCH", endpoint, body, endpoint,
		discordgo.WithContext(j.ctx), discordgo.WithAuditLogReason(domain.AuditReason(j.audit)))
	if err != nil {
		return err
	}
	var changed discordgo.Channel
	if err := json.Unmarshal(raw, &changed); err != nil {
		return err
	}
	if parent != nil && changed.ParentID != *parent {
		return errNotMoved
	}
	return nil
}

func (j *channelLockJob) lockedRules(item store.ChannelLock, archive bool) []domain.ChannelRule {
	return domain.LockedRules(j.previousRules(item), j.guildID, j.selfID, j.allowedRoles(), archive)
}

// previousRules leaves out roles deleted since, which Discord would refuse.
func (j *channelLockJob) previousRules(item store.ChannelLock) []domain.ChannelRule {
	out := make([]domain.ChannelRule, 0, len(item.Overwrites))
	for _, rule := range item.Overwrites {
		if rule.Member || j.roles[rule.ID] {
			out = append(out, rule)
		}
	}
	return out
}

func (j *channelLockJob) allowedRoles() []string {
	out := []string{}
	for _, id := range j.cfg.AllowedRoleIDs {
		if j.roles[id] {
			out = append(out, id)
		}
	}
	return out
}

func (j *channelLockJob) rollBack() {
	if !j.hasSaved {
		j.forget()
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	if err := j.bot.store.SaveChannelLock(ctx, j.saved); err != nil {
		j.bot.log.Error("channel lock roll back", "guild", j.guildID, "channel", j.channel.ID, "err", err)
	}
}

// forget drops the saved state. If that fails, the next lock replaces it, because the
// channel no longer looks locked.
func (j *channelLockJob) forget() {
	ctx, cancel := contextTimeout()
	defer cancel()
	if err := j.bot.store.DeleteChannelLock(ctx, j.guildID, j.channel.ID); err != nil {
		j.bot.log.Error("channel lock delete", "guild", j.guildID, "channel", j.channel.ID, "err", err)
	}
}

func channelRules(channel *discordgo.Channel) []domain.ChannelRule {
	out := make([]domain.ChannelRule, 0, len(channel.PermissionOverwrites))
	for _, rule := range channel.PermissionOverwrites {
		out = append(out, domain.ChannelRule{
			ID: rule.ID, Member: rule.Type == discordgo.PermissionOverwriteTypeMember, Allow: rule.Allow, Deny: rule.Deny,
		})
	}
	return out
}

func permissionRules(channel *discordgo.Channel) []domain.Overwrite {
	out := make([]domain.Overwrite, 0, len(channel.PermissionOverwrites))
	for _, rule := range channel.PermissionOverwrites {
		out = append(out, domain.Overwrite{ID: rule.ID, Allow: rule.Allow, Deny: rule.Deny})
	}
	return out
}
