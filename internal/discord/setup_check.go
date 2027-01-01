package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

// SetupCheck compares one feature's saved settings with what is in Discord right now.
type SetupCheck struct {
	Feature string `json:"feature"`
	On      bool   `json:"on"`
	// Ready means the feature is on and nothing in Problems would stop it.
	Ready    bool           `json:"ready"`
	Problems []string       `json:"problems"`
	Warnings []string       `json:"warnings"`
	Channels []CheckChannel `json:"channels"`
	Roles    []CheckRole    `json:"roles"`
	Posts    []CheckPost    `json:"posts"`
}

type CheckChannel struct {
	Use                string   `json:"use"`
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Found              bool     `json:"found"`
	MissingPermissions []string `json:"missingPermissions"`
	MembersCanSee      bool     `json:"membersCanSee"`
}

type CheckRole struct {
	Use   string `json:"use"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Found bool   `json:"found"`
}

// CheckPost is one of the bot's own posts. Status is posted, missing, unreadable, or
// not_posted. An announcement can also be scheduled, sending, failed, or
// unknown, when it was sent before the bot saved where it went.
type CheckPost struct {
	What      string          `json:"what"`
	ID        int64           `json:"id,omitempty"`
	Status    string          `json:"status"`
	URL       string          `json:"url,omitempty"`
	Error     string          `json:"error,omitempty"`
	Text      string          `json:"text,omitempty"`
	Embeds    []CheckEmbed    `json:"embeds,omitempty"`
	Buttons   []string        `json:"buttons,omitempty"`
	Reactions []CheckReaction `json:"reactions,omitempty"`
}

type CheckEmbed struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// CheckReaction counts reactions. It never says who reacted.
type CheckReaction struct {
	Emoji   string `json:"emoji"`
	Members int    `json:"members"`
}

type permission struct {
	name string
	bit  int64
}

var (
	permView           = permission{"View Channel", discordgo.PermissionViewChannel}
	permSend           = permission{"Send Messages", discordgo.PermissionSendMessages}
	permEmbed          = permission{"Embed Links", discordgo.PermissionEmbedLinks}
	permHistory        = permission{"Read Message History", discordgo.PermissionReadMessageHistory}
	permReact          = permission{"Add Reactions", discordgo.PermissionAddReactions}
	permMessages       = permission{"Manage Messages", discordgo.PermissionManageMessages}
	permThreads        = permission{"Manage Threads", discordgo.PermissionManageThreads}
	permPublicThreads  = permission{"Create Public Threads", discordgo.PermissionCreatePublicThreads}
	permPrivateThreads = permission{"Create Private Threads", discordgo.PermissionCreatePrivateThreads}
	permSendThreads    = permission{"Send Messages in Threads", discordgo.PermissionSendMessagesInThreads}
	permChannels       = permission{"Manage Channels", discordgo.PermissionManageChannels}
	permRoles          = permission{"Manage Roles", discordgo.PermissionManageRoles}
	permKick           = permission{"Kick Members", discordgo.PermissionKickMembers}
	permMention        = permission{"Mention Everyone", discordgo.PermissionMentionEveryone}
	permTimeout        = permission{"Timeout Members", discordgo.PermissionModerateMembers}
)

// maxCheckedAnnouncements keeps a check to a few requests to Discord.
const maxCheckedAnnouncements = 5

var setupChecks = map[string]func(context.Context, *setupInspector) error{
	"general":            checkGeneral,
	"welcome":            checkWelcome,
	"automod":            checkAutomod,
	"logging":            checkLogging,
	"starboard":          checkStarboard,
	"levels":             checkLevels,
	"birthdays":          checkBirthdays,
	"channel_locks":      checkChannelLocks,
	"mutes":              checkMutes,
	"release_notes":      checkReleaseNotes,
	"tickets":            checkTickets,
	"server_application": checkApplication,
	"introductions":      checkIntroductions,
	"confessions":        checkConfessions,
	"announcements":      checkAnnouncements,
	"reaction_roles":     checkReactionRoles,
	"timed_purge":        checkPurges,
	"thread_cleanup":     checkThreads,
}

// CheckSetup looks at Discord to see whether a feature can do its job. It changes nothing,
// and the only messages it reads are ones the bot posted for that feature.
func (b *Bot) CheckSetup(ctx context.Context, guildID, feature string) (SetupCheck, error) {
	ctx, cancel := context.WithTimeout(ctx, setupCheckTimeout)
	defer cancel()
	check, ok := setupChecks[feature]
	if !ok {
		return SetupCheck{}, domain.Invalid("There is no check for that feature.")
	}
	in, err := b.inspectSetup(ctx, guildID)
	if err != nil {
		return SetupCheck{}, err
	}
	in.out.Feature = feature
	if err := check(ctx, in); err != nil {
		return SetupCheck{}, err
	}
	in.out.Ready = in.out.On && len(in.out.Problems) == 0
	return in.out, nil
}

type setupInspector struct {
	bot       *Bot
	guild     store.Guild
	selfID    string
	botRoles  []string
	base      int64
	everyone  int64
	channels  map[string]*discordgo.Channel
	roles     map[string]*discordgo.Role
	positions map[string]int
	out       SetupCheck
}

func (b *Bot) inspectSetup(ctx context.Context, guildID string) (*setupInspector, error) {
	if b.session.State.User == nil {
		return nil, errors.New("I am not connected.")
	}
	guild, err := b.store.GetGuild(ctx, guildID)
	if err != nil {
		return nil, err
	}
	found, err := b.guildSetup(ctx, guildID)
	if err != nil {
		return nil, err
	}
	channels, roles, member := found.channels, found.roles, found.member
	in := &setupInspector{
		bot: b, guild: guild, selfID: b.session.State.User.ID, botRoles: member.Roles,
		channels: map[string]*discordgo.Channel{}, roles: map[string]*discordgo.Role{}, positions: map[string]int{},
		out: SetupCheck{
			Problems: []string{}, Warnings: []string{}, Channels: []CheckChannel{}, Roles: []CheckRole{}, Posts: []CheckPost{},
		},
	}
	for _, channel := range channels {
		in.channels[channel.ID] = channel
	}
	for _, role := range roles {
		in.roles[role.ID] = role
		in.positions[role.ID] = role.Position
		if role.ID == guildID {
			in.everyone = role.Permissions
		}
		if role.ID == guildID || domain.ContainsID(member.Roles, role.ID) {
			in.base |= role.Permissions
		}
	}
	return in, nil
}

func (in *setupInspector) problem(format string, args ...any) {
	if text := fmt.Sprintf(format, args...); !slices.Contains(in.out.Problems, text) {
		in.out.Problems = append(in.out.Problems, text)
	}
}

// channel checks that the bot can use a channel. A blank id is a problem only when the
// feature cannot work without that channel.
func (in *setupInspector) channel(use, id string, required bool, needs ...permission) {
	if id == "" {
		if required {
			in.problem("No channel is chosen for %s.", use)
		}
		return
	}
	item := CheckChannel{Use: use, ID: id, MissingPermissions: []string{}}
	defer func() { in.out.Channels = append(in.out.Channels, item) }()
	channel := in.channels[id]
	if channel == nil {
		in.problem("The channel for %s is gone.", use)
		return
	}
	item.Found, item.Name = true, channel.Name
	overwrites := make([]domain.Overwrite, 0, len(channel.PermissionOverwrites))
	for _, rule := range channel.PermissionOverwrites {
		overwrites = append(overwrites, domain.Overwrite{ID: rule.ID, Allow: rule.Allow, Deny: rule.Deny})
	}
	bits := domain.ChannelPermissions(in.base, in.guild.ID, in.selfID, in.botRoles, overwrites)
	for _, need := range append([]permission{permView}, needs...) {
		if bits&need.bit == 0 {
			item.MissingPermissions = append(item.MissingPermissions, need.name)
		}
	}
	if len(item.MissingPermissions) > 0 {
		in.problem("SquirrelBot is missing these permissions in %s, for %s: %s.", channel.Name, use, strings.Join(item.MissingPermissions, ", "))
	}
	item.MembersCanSee = domain.ChannelPermissions(in.everyone, in.guild.ID, "", nil, overwrites) != 0
}

// staffChannel is a channel whose posts are not meant for every member.
func (in *setupInspector) staffChannel(use, id string, required bool, needs ...permission) {
	in.channel(use, id, required, needs...)
	if id == "" {
		return
	}
	if item := in.out.Channels[len(in.out.Channels)-1]; item.MembersCanSee {
		in.out.Warnings = append(in.out.Warnings, fmt.Sprintf("Every member can see %s, which is used for %s.", item.Name, use))
	}
}

func (in *setupInspector) serverWide(needs ...permission) {
	for _, need := range needs {
		if !domain.HasPermission(in.base, need.bit) {
			in.problem("SquirrelBot is missing %s on this server.", need.name)
		}
	}
}

func (in *setupInspector) namedRole(use, id string) *discordgo.Role {
	if id == "" {
		return nil
	}
	item := CheckRole{Use: use, ID: id}
	role := in.roles[id]
	if role == nil {
		in.problem("The role for %s is gone.", use)
	} else {
		item.Found, item.Name = true, role.Name
	}
	in.out.Roles = append(in.out.Roles, item)
	return role
}

// givenRole is a role the bot adds or removes.
func (in *setupInspector) givenRole(use, id string) {
	role := in.namedRole(use, id)
	if role == nil {
		return
	}
	in.serverWide(permRoles)
	switch {
	case role.Managed:
		in.problem("%s belongs to an integration, so SquirrelBot cannot give it out.", role.Name)
	case !domain.OutranksRole(in.positions, in.botRoles, id):
		in.problem("Move SquirrelBot's role above %s in Discord's server settings.", role.Name)
	}
}

// ownMessage is the part of a Discord message a check needs. discordgo's own type cannot
// decode every kind of component.
type ownMessage struct {
	Content string `json:"content"`
	Author  struct {
		ID string `json:"id"`
	} `json:"author"`
	Embeds     []CheckEmbed `json:"embeds"`
	Components []struct {
		Components []struct {
			Label string `json:"label"`
		} `json:"components"`
	} `json:"components"`
	Reactions []struct {
		Count int             `json:"count"`
		Me    bool            `json:"me"`
		Emoji discordgo.Emoji `json:"emoji"`
	} `json:"reactions"`
}

// post looks up one of the bot's posts. withText is false where the post can hold words a
// member wrote.
func (in *setupInspector) post(ctx context.Context, what, channelID, messageID string, withText bool) (CheckPost, *ownMessage) {
	item := CheckPost{What: what, Status: "not_posted"}
	if channelID == "" || messageID == "" {
		return item, nil
	}
	item.Status = "missing"
	// A saved channel id can be from anywhere, so stay inside this server.
	if in.channels[channelID] == nil {
		return item, nil
	}
	endpoint := discordgo.EndpointChannelMessage(channelID, messageID)
	raw, err := in.bot.session.RequestWithBucketID("GET", endpoint, nil, discordgo.EndpointChannelMessage(channelID, ""), discordgo.WithContext(ctx))
	if err != nil {
		if statusOf(err) != 404 {
			item.Status = "unreadable"
		}
		return item, nil
	}
	var message ownMessage
	if err := json.Unmarshal(raw, &message); err != nil || message.Author.ID != in.selfID {
		item.Status = "unreadable"
		return item, nil
	}
	item.Status = "posted"
	item.URL = "https://discord.com/channels/" + in.guild.ID + "/" + channelID + "/" + messageID
	if withText {
		item.Text, item.Embeds = message.Content, message.Embeds
	}
	for _, row := range message.Components {
		for _, button := range row.Components {
			if button.Label != "" {
				item.Buttons = append(item.Buttons, button.Label)
			}
		}
	}
	for _, reaction := range message.Reactions {
		members := reaction.Count
		if reaction.Me {
			members--
		}
		item.Reactions = append(item.Reactions, CheckReaction{Emoji: reaction.Emoji.APIName(), Members: members})
	}
	return item, &message
}

// panel is a post the feature needs in order to work.
func (in *setupInspector) panel(ctx context.Context, what, channelID, messageID string, withText bool) *ownMessage {
	item, message := in.post(ctx, what, channelID, messageID, withText)
	in.out.Posts = append(in.out.Posts, item)
	switch item.Status {
	case "not_posted":
		in.problem("The %s has not been posted.", what)
	case "missing":
		in.problem("The %s was deleted from Discord.", what)
	case "unreadable":
		in.problem("SquirrelBot could not read the %s.", what)
	}
	return message
}

func checkGeneral(_ context.Context, in *setupInspector) error {
	in.out.On = true
	in.staffChannel("the mod log", in.guild.ModLogChannelID, false, permSend, permEmbed)
	in.namedRole("moderators", in.guild.ModRoleID)
	in.namedRole("admins", in.guild.AdminRoleID)
	return nil
}

func checkWelcome(_ context.Context, in *setupInspector) error {
	in.out.On = in.guild.WelcomeEnabled
	in.channel("welcome messages", in.guild.WelcomeChannelID, false, permSend)
	in.channel("leave messages", in.guild.LeaveChannelID, false, permSend)
	in.givenRole("new members", in.guild.AutoroleID)
	if in.guild.WelcomeChannelID == "" && in.guild.LeaveChannelID == "" && in.guild.AutoroleID == "" {
		in.problem("Nothing is set up: no welcome channel, leave channel, or role for new members.")
	}
	return nil
}

func checkAutomod(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetAutomod(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	in.serverWide(permMessages)
	switch cfg.Action {
	case "kick":
		in.serverWide(permKick)
	case "timeout":
		in.serverWide(permTimeout)
	}
	in.staffChannel("the mod log", in.guild.ModLogChannelID, false, permSend, permEmbed)
	return nil
}

func checkLogging(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetLogConfig(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	id := cfg.ChannelID
	if id == "" {
		id = in.guild.ModLogChannelID
	}
	in.staffChannel("logging", id, true, permSend, permEmbed)
	return nil
}

func checkStarboard(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetStarboard(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	in.channel("the starboard", cfg.ChannelID, true, permSend, permEmbed)
	return nil
}

func checkLevels(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetLevels(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	if cfg.Announce == "channel" {
		in.channel("level-up messages", cfg.AnnounceChannelID, true, permSend)
	}
	for _, reward := range cfg.Rewards {
		in.givenRole(fmt.Sprintf("level %d", reward.Level), reward.RoleID)
	}
	return nil
}

func checkBirthdays(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetBirthdayConfig(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	in.channel("birthday messages", cfg.ChannelID, true, permSend)
	return nil
}

func checkChannelLocks(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetChannelLockConfig(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	in.serverWide(permChannels, permRoles)
	in.serverWide(lockPermissions...)
	for _, id := range cfg.AllowedRoleIDs {
		in.namedRole("locked channels", id)
	}
	if len(cfg.AllowedRoleIDs) == 0 {
		in.out.Warnings = append(in.out.Warnings, "No roles are chosen, so only administrators can talk in a locked channel or see an archived one.")
	}
	if cfg.ArchiveCategoryID == "" {
		in.out.Warnings = append(in.out.Warnings, "No archive category is chosen, so /archive does not work yet.")
	}
	in.channel("archived channels", cfg.ArchiveCategoryID, false, permChannels)
	return nil
}

func checkMutes(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetMuteConfig(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	in.serverWide(permChannels, permRoles)
	in.serverWide(lockPermissions...)
	if cfg.RoleID == "" {
		in.out.Warnings = append(in.out.Warnings, "No Muted role is chosen, so /mute only works with a channel.")
		return nil
	}
	in.givenRole("muted members", cfg.RoleID)
	if !cfg.Enabled || in.roles[cfg.RoleID] == nil {
		return nil
	}
	var open []string
	for _, channel := range in.channels {
		if channel.Type == discordgo.ChannelTypeGuildCategory || channel.IsThread() {
			continue
		}
		if !slices.ContainsFunc(channelRules(channel), func(rule domain.ChannelRule) bool {
			return rule.ID == cfg.RoleID && rule.Deny&domain.ChannelLockPerms == domain.ChannelLockPerms
		}) {
			open = append(open, channel.Name)
		}
	}
	if len(open) > 0 {
		slices.Sort(open)
		names, rest := open, ""
		if len(open) > 5 {
			names, rest = open[:5], fmt.Sprintf(" and %d more", len(open)-5)
		}
		in.out.Warnings = append(in.out.Warnings, fmt.Sprintf(
			"Talking is not turned off for the Muted role in %s%s. Check that SquirrelBot can see each one and has Manage Roles there, then save Mutes again.",
			strings.Join(names, ", "), rest))
	}
	return nil
}

func checkReleaseNotes(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetReleaseNotes(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	needs := []permission{permSend, permEmbed}
	// Discord lets the bot ping a role anyone can mention without the extra permission.
	if role := in.namedRole("release pings", cfg.RoleID); role != nil && !role.Mentionable {
		needs = append(needs, permMention)
	}
	in.channel("release notes", cfg.ChannelID, true, needs...)
	return nil
}

func checkTickets(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetTicketConfig(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	in.channel("the ticket panel", cfg.PanelChannelID, false, permSend, permEmbed)
	if err := domain.TicketPanelReady(cfg.PanelChannelID, domainLanes(cfg.Channels)); err != nil {
		in.problem("%s", err.Error())
	}
	for _, lane := range cfg.Channels {
		if !lane.Enabled {
			continue
		}
		in.channel(lane.Name+" tickets", lane.CategoryID, false, permSend, permHistory, permChannels)
		in.namedRole(lane.Name+" tickets", lane.SupportRoleID)
		in.staffChannel(lane.Name+" transcripts", lane.LogChannelID, false, permSend)
	}
	in.panel(ctx, "ticket panel", cfg.PanelChannelID, cfg.PanelMessageID, true)
	return nil
}

func checkApplication(ctx context.Context, in *setupInspector) error {
	gate, err := in.bot.store.GetGate(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = gate.Active
	in.serverWide(permKick)
	in.channel("the application message", gate.ChannelID, false, permSend)
	reviews := domain.GateReviewChannel(gate.ReviewChannelID, gate.LogChannelID, in.guild.ModLogChannelID)
	in.staffChannel("application reviews", reviews, true, permSend, permEmbed)
	in.staffChannel("the application log", gate.LogChannelID, false, permSend, permEmbed)
	for _, id := range gate.AssignRoleIDs {
		in.givenRole("approved members", id)
	}
	for _, id := range gate.UnassignRoleIDs {
		in.givenRole("members awaiting approval", id)
	}
	in.panel(ctx, "application message", gate.ChannelID, gate.MessageID, true)
	return nil
}

func checkIntroductions(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetIntroductionConfig(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	in.channel("introductions", cfg.ChannelID, true, permSend, permHistory)
	in.panel(ctx, "introduction button", cfg.ChannelID, cfg.ButtonMessageID, false)
	return nil
}

func checkConfessions(ctx context.Context, in *setupInspector) error {
	cfg, err := in.bot.store.GetConfessionConfig(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	rooms, err := in.bot.store.ListConfessionRooms(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = cfg.Enabled
	if len(rooms) == 0 {
		in.problem("There is no confessions room.")
	}
	for _, room := range rooms {
		in.channel("the "+room.Name+" room", room.ChannelID, true, permSend, permEmbed, permHistory)
		in.staffChannel(room.Name+" reviews", room.ReviewChannelID, true, permSend, permEmbed)
		in.staffChannel("the "+room.Name+" log", room.LogChannelID, false, permSend, permEmbed)
		// The button moves to the newest approved confession, so its text stays out.
		in.panel(ctx, room.Name+" submit button", room.ChannelID, room.ButtonMessageID, false)
	}
	return nil
}

func checkAnnouncements(ctx context.Context, in *setupInspector) error {
	items, err := in.bot.store.ListAnnouncements(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = in.guild.AnnouncementsEnabled
	seen := map[string]bool{}
	for _, item := range items[:min(len(items), maxCheckedAnnouncements)] {
		if !seen[item.ChannelID] {
			seen[item.ChannelID] = true
			in.channel("announcements", item.ChannelID, true, permSend, permEmbed)
		}
		// An old announcement that failed or was deleted does not stop the next one.
		post := CheckPost{What: "announcement", Status: item.Status, Error: item.Error}
		switch {
		case item.Status == "sent" && item.MessageID == "":
			post.Status, post.Error = "unknown", "This was sent before SquirrelBot kept track of where announcements land."
		case item.Status == "sent":
			post, _ = in.post(ctx, "announcement", item.ChannelID, item.MessageID, true)
		}
		post.ID = item.ID
		in.out.Posts = append(in.out.Posts, post)
	}
	return nil
}

func checkReactionRoles(ctx context.Context, in *setupInspector) error {
	sets, err := in.bot.store.ListReactionSets(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	in.out.On = in.guild.ReactionsEnabled
	if len(sets) == 0 {
		in.problem("There is no role set.")
	}
	for _, set := range sets {
		needs := []permission{permSend, permHistory, permReact, permMessages}
		if set.Embed {
			needs = append(needs, permEmbed)
		}
		in.channel("reaction roles", set.ChannelID, true, needs...)
		message := in.panel(ctx, "roles message", set.ChannelID, set.MessageID, true)
		in.out.Posts[len(in.out.Posts)-1].ID = set.ID
		if len(set.Roles) == 0 {
			in.problem("Role set %d has no roles.", set.ID)
		}
		for _, role := range set.Roles {
			in.givenRole(role.Emoji, role.RoleID)
			if message != nil && !message.reactedWith(role.Emoji) {
				in.problem("SquirrelBot's %s reaction is not on the message for role set %d.", role.Emoji, set.ID)
			}
		}
	}
	return nil
}

func (m *ownMessage) reactedWith(emoji string) bool {
	for _, reaction := range m.Reactions {
		if reaction.Me && (domain.SameReactionEmoji(emoji, reaction.Emoji.APIName()) || domain.MatchEmoji(emoji, reaction.Emoji.APIName())) {
			return true
		}
	}
	return false
}

func checkPurges(ctx context.Context, in *setupInspector) error {
	in.out.On = in.guild.PurgeEnabled
	rule := func(use, channelID, failure string) {
		in.channel(use, channelID, true, permHistory, permMessages)
		in.lastRun(use, channelID, failure)
	}
	schedules, err := in.bot.store.ListChannelPurges(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	for _, item := range schedules {
		rule("a scheduled purge", item.ChannelID, item.Error)
	}
	lifetimes, err := in.bot.store.ListChannelExpiries(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	for _, item := range lifetimes {
		rule("a message lifetime", item.ChannelID, item.Error)
	}
	timers, err := in.bot.store.ListSelfDestructChannels(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	for _, item := range timers {
		rule("self-destructing posts", item.ChannelID, item.Error)
	}
	if len(in.out.Channels) == 0 {
		in.problem("No channel has a purge.")
	}
	return nil
}

func checkThreads(ctx context.Context, in *setupInspector) error {
	in.out.On = in.guild.ThreadCleanupEnabled
	rules, err := in.bot.store.ListThreadCleanups(ctx, in.guild.ID)
	if err != nil {
		return err
	}
	for _, item := range rules {
		in.channel("thread cleanup", item.ChannelID, true, permHistory, permThreads)
		in.lastRun("thread cleanup", item.ChannelID, item.Error)
	}
	if len(rules) == 0 {
		in.problem("No channel has a thread cleanup rule.")
	}
	return nil
}

// lastRun reports why a scheduled job last failed.
func (in *setupInspector) lastRun(use, channelID, failure string) {
	if channel := in.channels[channelID]; channel != nil && failure != "" {
		in.problem("The last run of %s in %s failed: %s", use, channel.Name, failure)
	}
}
