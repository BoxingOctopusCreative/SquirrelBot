package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/automodai"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type switchArgs struct {
	serverArg
	Feature string `json:"feature" jsonschema:"The feature to turn on or off, named as in get_server_overview"`
	Enabled bool   `json:"enabled" jsonschema:"true to turn it on, false to turn it off"`
}

type channelArgs struct {
	serverArg
	Name    string `json:"name" jsonschema:"2 to 100 characters. Spaces become hyphens, except in a category"`
	Purpose string `json:"purpose" jsonschema:"One of: logging, announcements, release-notes, roles, starboard, levels, confession-review, confessions, confession-log, application-review, ticket-panel, ticket-log, ticket-category, archive-category. It sets the topic, and hides logging, review, and log channels from members. ticket-category and archive-category make a category"`
}

type roleArgs struct {
	serverArg
	Name string `json:"name" jsonschema:"The new role's name. It gets no Discord permissions"`
}

type generalArgs struct {
	serverArg
	Prefix          string `json:"prefix,omitempty" jsonschema:"What members type before a custom command, 1 to 5 characters"`
	ModRoleID       string `json:"modRoleId,omitempty" jsonschema:"Role that can use the bot's moderation commands. Needs Manage Server to change"`
	AdminRoleID     string `json:"adminRoleId,omitempty" jsonschema:"Role trusted as the bot's admins. Needs Manage Server to change"`
	ModLogChannelID string `json:"modLogChannelId,omitempty" jsonschema:"Channel for moderation cases. Blank for none"`
}

type welcomeArgs struct {
	serverArg
	WelcomeEnabled   bool   `json:"welcomeEnabled,omitempty" jsonschema:"Whether welcome messages are on"`
	WelcomeChannelID string `json:"welcomeChannelId,omitempty" jsonschema:"Where welcomes are posted"`
	WelcomeMessage   string `json:"welcomeMessage,omitempty" jsonschema:"Can use {user} (a mention), {username}, {server}, and {membercount}"`
	LeaveChannelID   string `json:"leaveChannelId,omitempty" jsonschema:"Where leave messages are posted"`
	LeaveMessage     string `json:"leaveMessage,omitempty" jsonschema:"Uses the same values as the welcome message"`
	AutoroleID       string `json:"autoroleId,omitempty" jsonschema:"Role every new member gets. Blank for none"`
}

type automodArgs struct {
	serverArg
	Enabled             bool     `json:"enabled,omitempty"`
	BlockInvites        bool     `json:"blockInvites,omitempty" jsonschema:"Delete Discord invite links"`
	BlockSpam           bool     `json:"blockSpam,omitempty" jsonschema:"Delete repeated messages"`
	MentionLimit        int      `json:"mentionLimit,omitempty" jsonschema:"Most mentions allowed in one message, 0 to 50. 0 turns this off"`
	CapsPercent         int      `json:"capsPercent,omitempty" jsonschema:"Percent of capital letters that counts as shouting, 0 to 100. 0 turns this off"`
	CapsMinLength       int      `json:"capsMinLength,omitempty" jsonschema:"Shorter messages skip the caps check, 0 to 200"`
	BadWords            []string `json:"badWords,omitempty" jsonschema:"The whole list of blocked words, up to 100"`
	Action              string   `json:"action,omitempty" jsonschema:"What happens as well as deleting the message: delete (nothing more), warn, timeout, or kick"`
	TimeoutSeconds      int      `json:"timeoutSeconds,omitempty" jsonschema:"Length of a timeout, from 60 to 2419200"`
	IgnoredChannelIDs   []string `json:"ignoredChannelIds,omitempty" jsonschema:"The whole list of channels automod skips"`
	IgnoredRoleIDs      []string `json:"ignoredRoleIds,omitempty" jsonschema:"The whole list of roles automod skips"`
	AIEnabled           bool     `json:"aiEnabled,omitempty" jsonschema:"Also check messages with an AI model. Only when automodAiAvailable is true in the overview"`
	IgnoredAICategories []string `json:"ignoredAiCategories,omitempty" jsonschema:"Categories the AI check lets through. The tool description lists them"`
}

type loggingArgs struct {
	serverArg
	Enabled       bool   `json:"enabled,omitempty"`
	ChannelID     string `json:"channelId,omitempty" jsonschema:"Where events are posted. Use a channel members cannot see"`
	MessageDelete bool   `json:"messageDelete,omitempty" jsonschema:"Log deleted messages. The bot keeps copies of messages for up to 30 days to do this"`
	MessageEdit   bool   `json:"messageEdit,omitempty" jsonschema:"Log edited messages. The bot keeps copies of messages for up to 30 days to do this"`
	MemberJoin    bool   `json:"memberJoin,omitempty"`
	MemberLeave   bool   `json:"memberLeave,omitempty"`
	MemberBan     bool   `json:"memberBan,omitempty"`
}

type starboardArgs struct {
	serverArg
	Enabled           bool     `json:"enabled,omitempty"`
	ChannelID         string   `json:"channelId,omitempty" jsonschema:"Where starred messages are reposted"`
	Emoji             string   `json:"emoji,omitempty" jsonschema:"A Unicode emoji, or a custom one as name:id"`
	Threshold         int      `json:"threshold,omitempty" jsonschema:"Reactions needed, 1 to 20"`
	SelfStar          bool     `json:"selfStar,omitempty" jsonschema:"Count members' reactions to their own messages"`
	NSFW              bool     `json:"nsfw,omitempty" jsonschema:"Repost images from NSFW channels"`
	IgnoredChannelIDs []string `json:"ignoredChannelIds,omitempty" jsonschema:"The whole list of channels to skip"`
}

type levelReward struct {
	Level  int    `json:"level"`
	RoleID string `json:"roleId"`
}

type levelsArgs struct {
	serverArg
	Enabled           bool          `json:"enabled,omitempty"`
	XPMin             int           `json:"xpMin,omitempty" jsonschema:"Least XP a message earns, 15 to 100"`
	XPMax             int           `json:"xpMax,omitempty" jsonschema:"Most XP a message earns, 15 to 100"`
	RateCount         int           `json:"rateCount,omitempty" jsonschema:"Messages that can earn XP in each rateSeconds window, 1 to 20"`
	RateSeconds       int           `json:"rateSeconds,omitempty" jsonschema:"10 to 3600"`
	VoiceXP           bool          `json:"voiceXp,omitempty" jsonschema:"Also give XP each minute in voice channels"`
	Announce          string        `json:"announce,omitempty" jsonschema:"Where level ups are announced: off, current (the same channel), channel, or dm"`
	AnnounceChannelID string        `json:"announceChannelId,omitempty" jsonschema:"The channel, when announce is channel"`
	Message           string        `json:"message,omitempty" jsonschema:"Liquid, with {{ mention }}, {{ user }}, {{ server }}, {{ level }}, and {{ xp }}"`
	AnnounceMinLevel  int           `json:"announceMinLevel,omitempty" jsonschema:"Say nothing below this level"`
	AnnounceMultiple  int           `json:"announceMultiple,omitempty" jsonschema:"Announce only every this many levels. 0 announces each one"`
	RewardOnly        bool          `json:"rewardOnly,omitempty" jsonschema:"Announce only levels that give a role"`
	ReplaceRewards    bool          `json:"replaceRewards,omitempty" jsonschema:"Remove the last reward role when a member gets the next one"`
	IgnoredChannelIDs []string      `json:"ignoredChannelIds,omitempty" jsonschema:"The whole list of channels that give no XP"`
	IgnoredRoleIDs    []string      `json:"ignoredRoleIds,omitempty" jsonschema:"The whole list of roles that get no XP"`
	Rewards           []levelReward `json:"rewards,omitempty" jsonschema:"The whole list of roles given at levels"`
}

type birthdaysArgs struct {
	serverArg
	Enabled   bool   `json:"enabled,omitempty"`
	ChannelID string `json:"channelId,omitempty" jsonschema:"Where birthday messages are posted"`
	Message   string `json:"message,omitempty" jsonschema:"Can use {user} (a mention), {username}, and {age}. Blank uses the default"`
	Timezone  string `json:"timezone,omitempty" jsonschema:"An IANA name such as America/Vancouver"`
}

type channelLocksArgs struct {
	serverArg
	Enabled           bool     `json:"enabled,omitempty"`
	AllowedRoleIDs    []string `json:"allowedRoleIds,omitempty" jsonschema:"Up to 25 roles that can still post, use threads, and react in a locked channel, and see an archived one"`
	ArchiveCategoryID string   `json:"archiveCategoryId,omitempty" jsonschema:"The category /archive moves channels into"`
}

type mutesArgs struct {
	serverArg
	Enabled bool   `json:"enabled,omitempty"`
	RoleID  string `json:"roleId,omitempty" jsonschema:"The Muted role, given to members muted across the server. It must be below SquirrelBot's role"`
}

type releaseNotesArgs struct {
	serverArg
	Enabled   bool   `json:"enabled,omitempty"`
	ChannelID string `json:"channelId,omitempty" jsonschema:"Where release notes are posted"`
	RoleID    string `json:"roleId,omitempty" jsonschema:"The role to ping with each release. Blank pings nobody"`
}

type introductionsArgs struct {
	serverArg
	Enabled     bool   `json:"enabled,omitempty"`
	ChannelID   string `json:"channelId,omitempty" jsonschema:"An existing channel for introductions"`
	ChannelName string `json:"channelName,omitempty" jsonschema:"Name for a new channel, used when channelId is blank"`
	Template    string `json:"template,omitempty" jsonschema:"Markdown with Liquid, up to 4000 characters. {{ \"Name\" | ask: \"name\" }} asks the member a question, and adding | multiline allows a long answer. {{ name }} repeats an answer. {{ username }} mentions the member"`
}

type ticketChannelArgs struct {
	ID            int64  `json:"id,omitempty" jsonschema:"The saved entry's id. Leave it out for a new one"`
	Name          string `json:"name" jsonschema:"What members pick, such as Support"`
	Purpose       string `json:"purpose" jsonschema:"What this kind of ticket is for"`
	Enabled       bool   `json:"enabled"`
	CategoryID    string `json:"categoryId,omitempty" jsonschema:"Category that new ticket channels go in. Needed before members can open one"`
	SupportRoleID string `json:"supportRoleId,omitempty" jsonschema:"Role that answers these tickets. Needed before members can open one"`
	LogChannelID  string `json:"logChannelId,omitempty" jsonschema:"Where transcripts go. Not the panel channel"`
}

type ticketsArgs struct {
	serverArg
	Enabled        bool                `json:"enabled,omitempty"`
	PanelChannelID string              `json:"panelChannelId,omitempty" jsonschema:"Where the Open a ticket message goes"`
	PanelTitle     string              `json:"panelTitle,omitempty"`
	PanelBody      string              `json:"panelBody,omitempty"`
	Channels       []ticketChannelArgs `json:"channels,omitempty" jsonschema:"The whole list of ticket kinds, up to 8. One left out is deleted"`
}

type applicationArgs struct {
	serverArg
	Active            bool     `json:"active,omitempty" jsonschema:"Whether the application is on"`
	Enabled           bool     `json:"enabled,omitempty" jsonschema:"Whether members who miss the deadline are kicked"`
	DeadlineSeconds   int      `json:"deadlineSeconds,omitempty" jsonschema:"Time to finish the application"`
	WarnBeforeSeconds int      `json:"warnBeforeSeconds,omitempty" jsonschema:"When to warn before the deadline. 0 sends no warning"`
	MinAge            int      `json:"minAge,omitempty" jsonschema:"13 to 120. A member who gives a lower age is removed right away"`
	KickReason        string   `json:"kickReason,omitempty"`
	DMMessage         string   `json:"dmMessage,omitempty" jsonschema:"Message to a new member. Can use {server} and {duration}. Blank uses the default"`
	Questions         []string `json:"questions,omitempty" jsonschema:"The whole list of questions after the age one, up to 4 of 45 characters each"`
	ReviewChannelID   string   `json:"reviewChannelId,omitempty" jsonschema:"Where moderators read and approve applications. Hide it from members"`
	LogChannelID      string   `json:"logChannelId,omitempty"`
	ExemptRoleIDs     []string `json:"exemptRoleIds,omitempty" jsonschema:"The whole list of roles that are never removed"`
	AssignRoleIDs     []string `json:"assignRoleIds,omitempty" jsonschema:"The whole list of roles added on approval"`
	UnassignRoleIDs   []string `json:"unassignRoleIds,omitempty" jsonschema:"The whole list of roles taken away on approval"`
}

type postArgs struct {
	serverArg
	ChannelID string `json:"channelId" jsonschema:"Where to post it"`
}

type roomArgs struct {
	serverArg
	ID              int64  `json:"id,omitempty" jsonschema:"The saved room to change. Leave it out to add one"`
	Name            string `json:"name,omitempty"`
	ReviewChannelID string `json:"reviewChannelId,omitempty" jsonschema:"Where moderators approve confessions. It shows who wrote them, so hide it from members"`
	ChannelID       string `json:"channelId,omitempty" jsonschema:"Where approved confessions are posted, with no name"`
	LogChannelID    string `json:"logChannelId,omitempty" jsonschema:"Optional record that includes who wrote each one. Hide it from members"`
}

type idArgs struct {
	serverArg
	ID int64 `json:"id" jsonschema:"The id from get_settings"`
}

type reactionSetArgs struct {
	serverArg
	ID           int64    `json:"id,omitempty" jsonschema:"The saved role set to change. Leave it out to post a new one"`
	ChannelID    string   `json:"channelId,omitempty" jsonschema:"Where the message is posted"`
	Body         string   `json:"body,omitempty" jsonschema:"The message. SquirrelBot adds the list of emoji and roles under it"`
	Embed        bool     `json:"embed,omitempty" jsonschema:"Post it as an embed"`
	EmbedTitle   string   `json:"embedTitle,omitempty"`
	EmbedColor   int      `json:"embedColor,omitempty" jsonschema:"The color as a number, such as 15167522"`
	AllowRoleIDs []string `json:"allowRoleIds,omitempty" jsonschema:"The whole list of roles that may use it. Empty allows everyone"`
	BlockRoleIDs []string `json:"blockRoleIds,omitempty" jsonschema:"The whole list of roles that may not use it"`
}

type addReactionArgs struct {
	serverArg
	SetID  int64  `json:"setId" jsonschema:"The role set's id"`
	Emoji  string `json:"emoji" jsonschema:"A Unicode emoji, or one of this server's as name:id"`
	RoleID string `json:"roleId" jsonschema:"The role a member gets for this reaction"`
}

type removeReactionArgs struct {
	serverArg
	SetID int64 `json:"setId" jsonschema:"The role set's id"`
	ID    int64 `json:"id" jsonschema:"The reaction role's id inside that set"`
}

type purgeArgs struct {
	serverArg
	ChannelID string `json:"channelId"`
	Kind      string `json:"kind" jsonschema:"schedule clears the whole channel on a timer. lifetime deletes each message once it is a set age, including messages already there. self_destruct does that for new posts, and gives posts already there one shared timer"`
	Every     string `json:"every,omitempty" jsonschema:"For schedule: 1h, 4h, 12h, 24h, or 7d. For the others: 15m, 1h, 4h, 24h, or 7d"`
	Cron      string `json:"cron,omitempty" jsonschema:"For schedule only, in place of every: a five-field cron expression"`
}

type removePurgeArgs struct {
	serverArg
	ChannelID string `json:"channelId"`
	Kind      string `json:"kind" jsonschema:"schedule, lifetime, or self_destruct"`
}

type threadArgs struct {
	serverArg
	ChannelID string `json:"channelId" jsonschema:"A channel from the thread_cleanup settings, which include forums"`
	Idle      string `json:"idle" jsonschema:"How long with no posts, from 1h to 365d, such as 36h, 7d, or 2w"`
	Action    string `json:"action" jsonschema:"archive hides a thread until someone posts. close also locks it. delete removes it for good"`
}

type removeThreadArgs struct {
	serverArg
	ChannelID string `json:"channelId"`
}

type commandArgs struct {
	serverArg
	Name    string   `json:"name" jsonschema:"Lowercase letters, numbers, _ or -, without the prefix. A saved command with this name is replaced"`
	Script  string   `json:"script" jsonschema:"The whole Lua 5.1 script, up to 8000 characters"`
	RoleIDs []string `json:"roleIds,omitempty" jsonschema:"The whole list of roles the script may add or remove, up to 10. Leave it out to keep the saved list"`
}

type announcementArgs struct {
	serverArg
	ChannelID   string     `json:"channelId"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	PingRoleID  string     `json:"pingRoleId,omitempty" jsonschema:"A role to ping. Only when the person asked for a ping"`
	ScheduledAt *time.Time `json:"scheduledAt,omitempty" jsonschema:"When to post it, as an RFC 3339 time with an offset. Leave it out to post it now"`
}

type templateArgs struct {
	serverArg
	ID    int64  `json:"id,omitempty" jsonschema:"The saved template to change. Leave it out to add one"`
	Name  string `json:"name,omitempty"`
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty" jsonschema:"Liquid, with {{ server }}, {{ author }}, and any names of your own to fill in later"`
}

// addTool describes a tool that only adds something.
func addTool(name, title, description string) *mcp.Tool {
	return changeTool(name, title, description, false, false)
}

// editTool describes a tool that replaces or deletes something already saved.
func editTool(name, title, description string) *mcp.Tool {
	return changeTool(name, title, description, true, false)
}

// postTool describes a tool whose result members see right away.
func postTool(name, title, description string) *mcp.Tool {
	return changeTool(name, title, description, true, true)
}

func changeTool(name, title, description string, destructive, open bool) *mcp.Tool {
	return &mcp.Tool{Name: name, Title: title, Description: description, Annotations: &mcp.ToolAnnotations{
		Title: title, DestructiveHint: &destructive, OpenWorldHint: &open,
	}}
}

// update saves a feature's settings with the sent fields changed and the rest as they were.
func (a agentCall) update(name string, changes fields) (json.RawMessage, error) {
	f := features[name]
	settings, err := f.read(a)
	if err != nil {
		return nil, err
	}
	maps.Copy(settings, changes)
	return f.save(a, settings)
}

func addSettingsTool[In any](server *mcp.Server, s *Server, feature string, tool *mcp.Tool) {
	addAgentTool(server, s, tool, func(a agentCall, _ In) (any, error) { return a.update(feature, a.args) })
}

// saveListed changes one entry of a saved list, or adds one when the call has no id.
func (a agentCall) saveListed(id int64, list func(agentCall) (fields, error), key, path string) (any, error) {
	delete(a.args, "id")
	if id == 0 {
		return a.api(http.MethodPost, a.guild+path, a.args)
	}
	page, err := list(a)
	if err != nil {
		return nil, err
	}
	var items []fields
	if err := json.Unmarshal(page[key], &items); err != nil {
		return nil, err
	}
	for _, item := range items {
		if string(item["id"]) == strconv.FormatInt(id, 10) {
			maps.Copy(item, a.args)
			return a.api(http.MethodPut, a.guild+path+number(id), item)
		}
	}
	return nil, apiError{"Nothing is saved with that id. Read the settings again."}
}

func number(id int64) string { return "/" + strconv.FormatInt(id, 10) }

var purgePaths = map[string]string{"schedule": "/purges", "lifetime": "/purges/lifetimes", "self_destruct": "/purges/self-destruct"}

func purgePath(kind string) (string, error) {
	path, ok := purgePaths[kind]
	if !ok {
		return "", apiError{"Choose schedule, lifetime, or self_destruct."}
	}
	return path, nil
}

func (s *Server) addMCPWriteTools(server *mcp.Server) {
	addAgentTool(server, s, editTool("set_feature_enabled", "Turn a Feature On or Off",
		"Turns one feature on or off and keeps its settings. Features: "+featureNames(switchableFeature)+"."),
		func(a agentCall, in switchArgs) (any, error) {
			f, ok := features[in.Feature]
			if !ok || !switchableFeature(f) {
				return nil, unknownFeature(switchableFeature)
			}
			if f.toggle != "" {
				return a.api(http.MethodPut, a.guild+f.toggle, map[string]bool{"enabled": in.Enabled})
			}
			return a.update(in.Feature, fields{f.flag: json.RawMessage(strconv.FormatBool(in.Enabled))})
		})

	addAgentTool(server, s, addTool("create_channel", "Create Channel",
		"Creates a channel, or a ticket category, for a SquirrelBot feature. An existing one with that name is returned instead of a second one."),
		func(a agentCall, _ channelArgs) (any, error) {
			return a.api(http.MethodPost, a.guild+"/channels", a.args)
		})
	addAgentTool(server, s, addTool("create_role", "Create Role",
		"Creates a role with no Discord permissions. An existing one with that name is returned instead of a second one."),
		func(a agentCall, _ roleArgs) (any, error) { return a.api(http.MethodPost, a.guild+"/roles", a.args) })

	addSettingsTool[generalArgs](server, s, "general", editTool("update_general_settings", "Update General Settings",
		"Changes the command prefix, the bot's mod and admin roles, and the mod log channel."))
	addSettingsTool[welcomeArgs](server, s, "welcome", editTool("update_welcome", "Update Welcome",
		"Changes welcome and leave messages and the role new members get."))
	addSettingsTool[automodArgs](server, s, "automod", editTool("update_automod", "Update Automod",
		"Changes what automod deletes and what happens to the member. AI categories: "+strings.Join(automodai.Categories, "; ")+"."))
	addSettingsTool[loggingArgs](server, s, "logging", editTool("update_logging", "Update Logging",
		"Chooses which message and member events are logged, and where."))
	addSettingsTool[starboardArgs](server, s, "starboard", editTool("update_starboard", "Update Starboard",
		"Changes how messages reach the starboard."))
	addSettingsTool[levelsArgs](server, s, "levels", editTool("update_levels", "Update Levels",
		"Changes how members earn XP, level-up messages, and the roles given at each level."))
	addSettingsTool[birthdaysArgs](server, s, "birthdays", editTool("update_birthdays", "Update Birthdays",
		"Changes where and how birthdays are announced."))
	addSettingsTool[channelLocksArgs](server, s, "channel_locks", editTool("update_channel_locks", "Update Channel Locks",
		"Changes the /lock and /archive commands: whether they are on, the roles they leave out, and the archive category. It does not lock a channel."))
	addSettingsTool[mutesArgs](server, s, "mutes", editTool("update_mutes", "Update Mutes",
		"Changes the /mute command: whether it is on, and the Muted role. Saving turns off talking for that role in every channel. It does not mute anyone."))
	addSettingsTool[releaseNotesArgs](server, s, "release_notes", editTool("update_release_notes", "Update Release Notes",
		"Changes where SquirrelBot posts the notes for each new release of itself, and the role it pings. The first post is for the next release."))
	addSettingsTool[introductionsArgs](server, s, "introductions", editTool("update_introductions", "Update Introductions",
		"Changes the introductions channel and the questions in its form. Saving posts or refreshes the button members use."))
	addSettingsTool[ticketsArgs](server, s, "tickets", editTool("update_tickets", "Update Support Tickets",
		"Changes the kinds of tickets members can open and the text of the ticket panel. Post it with post_ticket_panel afterwards."))
	addSettingsTool[applicationArgs](server, s, "server_application", editTool("update_server_application", "Update Server Application",
		"Changes the form new members fill out, who reviews it, and whether members who miss the deadline are kicked. Post it with post_application_message afterwards."))

	addAgentTool(server, s, postTool("post_ticket_panel", "Post Ticket Panel",
		"Posts the saved Open a ticket message in the saved panel channel, or updates the one already there."),
		func(a agentCall, _ serverArg) (any, error) {
			return a.api(http.MethodPost, a.guild+"/tickets/panel", fields{})
		})
	addAgentTool(server, s, postTool("post_application_message", "Post Application Message",
		"Posts the message with the button new members press to fill out the server application. The application has to be on."),
		func(a agentCall, _ postArgs) (any, error) {
			return a.api(http.MethodPost, a.guild+"/gate/panel", a.args)
		})

	addAgentTool(server, s, postTool("save_confession_room", "Save Confession Room",
		"Adds an anonymous confessions room, or changes one. While confessions are on, this posts the submit button in its channel."),
		func(a agentCall, in roomArgs) (any, error) {
			return a.saveListed(in.ID, readConfessions, "rooms", "/confessions/rooms")
		})
	addAgentTool(server, s, editTool("delete_confession_room", "Delete Confession Room", "Deletes a confessions room and its button. Posted confessions stay."),
		func(a agentCall, in idArgs) (any, error) {
			return a.api(http.MethodDelete, a.guild+"/confessions/rooms"+number(in.ID), nil)
		})

	addAgentTool(server, s, postTool("save_reaction_role_set", "Save Reaction Role Set",
		"Posts a new message members react to for roles, or edits one already posted. Add its roles with add_reaction_role."),
		func(a agentCall, in reactionSetArgs) (any, error) {
			return a.saveListed(in.ID, readReactionRoles, "sets", "/reaction-roles/sets")
		})
	addAgentTool(server, s, editTool("delete_reaction_role_set", "Delete Reaction Role Set", "Deletes a role set and its message. Members keep the roles they have."),
		func(a agentCall, in idArgs) (any, error) {
			return a.api(http.MethodDelete, a.guild+"/reaction-roles/sets"+number(in.ID), nil)
		})
	addAgentTool(server, s, editTool("add_reaction_role", "Add Reaction Role",
		"Adds an emoji to a role set's message and the role it gives. An emoji already on that message gets the new role instead."),
		func(a agentCall, in addReactionArgs) (any, error) {
			delete(a.args, "setId")
			return a.api(http.MethodPost, a.guild+"/reaction-roles/sets"+number(in.SetID)+"/roles", a.args)
		})
	addAgentTool(server, s, editTool("remove_reaction_role", "Remove Reaction Role", "Takes one emoji and its role off a role set's message."),
		func(a agentCall, in removeReactionArgs) (any, error) {
			return a.api(http.MethodDelete, a.guild+"/reaction-roles/sets"+number(in.SetID)+"/roles"+number(in.ID), nil)
		})

	addAgentTool(server, s, editTool("save_timed_purge", "Save Timed Channel Purge",
		"Sets up automatic deletion in a channel. While timed_purge is on, this permanently deletes messages, including ones already there. Confirm the channel and timing with the person first."),
		func(a agentCall, in purgeArgs) (any, error) {
			path, err := purgePath(in.Kind)
			if err != nil {
				return nil, err
			}
			body := map[string]string{"channelId": in.ChannelID, "preset": in.Every}
			if in.Kind == "schedule" {
				body["cron"] = in.Cron
			} else if in.Cron != "" {
				return nil, apiError{"Only a schedule can use cron."}
			}
			return a.api(http.MethodPost, a.guild+path, body)
		})
	addAgentTool(server, s, editTool("remove_timed_purge", "Remove Timed Channel Purge", "Stops one kind of automatic deletion in a channel."),
		func(a agentCall, in removePurgeArgs) (any, error) {
			path, err := purgePath(in.Kind)
			if err != nil {
				return nil, err
			}
			return a.api(http.MethodDelete, a.guild+path+segment(in.ChannelID), nil)
		})
	addAgentTool(server, s, editTool("save_thread_cleanup", "Save Thread Cleanup",
		"Sets what happens to idle threads and forum posts in a channel. A delete rule is permanent and first runs 10 minutes after it is saved."),
		func(a agentCall, _ threadArgs) (any, error) {
			return a.api(http.MethodPost, a.guild+"/thread-cleanup", a.args)
		})
	addAgentTool(server, s, editTool("remove_thread_cleanup", "Remove Thread Cleanup", "Stops thread cleanup in a channel."),
		func(a agentCall, in removeThreadArgs) (any, error) {
			return a.api(http.MethodDelete, a.guild+"/thread-cleanup"+segment(in.ChannelID), nil)
		})

	addAgentTool(server, s, editTool("save_command", "Save Command",
		"Saves a custom prefix command written in Lua. Read get_command_guide first, and try the script with test_command."),
		func(a agentCall, in commandArgs) (any, error) {
			if _, sent := a.args["roleIds"]; !sent {
				saved, _, err := a.savedCommand(in.Name)
				if err != nil {
					return nil, err
				}
				in.RoleIDs = saved.RoleIDs
			}
			return a.api(http.MethodPost, a.guild+"/commands", map[string]any{
				"name": in.Name, "response": in.Script, "roleIds": in.RoleIDs,
			})
		})
	addAgentTool(server, s, editTool("delete_command", "Delete Command", "Deletes a custom command and the reminders members started with it."),
		func(a agentCall, in commandNameArgs) (any, error) {
			return a.api(http.MethodDelete, a.guild+"/commands"+segment(in.Name), nil)
		})

	addAgentTool(server, s, postTool("post_announcement", "Post or Schedule Announcement",
		"Posts an announcement as an embed, now or later, with the person's name on it. Announcements have to be on. Show the person the final text first."),
		func(a agentCall, _ announcementArgs) (any, error) {
			return a.api(http.MethodPost, a.guild+"/announcements", a.args)
		})
	addAgentTool(server, s, editTool("delete_scheduled_announcement", "Delete Scheduled Announcement", "Cancels an announcement that has not been posted."),
		func(a agentCall, in idArgs) (any, error) {
			return a.api(http.MethodDelete, a.guild+"/announcements"+number(in.ID), nil)
		})
	addAgentTool(server, s, editTool("save_announcement_template", "Save Announcement Template",
		"Adds or changes a reusable announcement. Nothing is posted."),
		func(a agentCall, in templateArgs) (any, error) {
			return a.saveListed(in.ID, readAnnouncements, "templates", "/announcement-templates")
		})
	addAgentTool(server, s, editTool("delete_announcement_template", "Delete Announcement Template", "Deletes a saved template."),
		func(a agentCall, in idArgs) (any, error) {
			return a.api(http.MethodDelete, a.guild+"/announcement-templates"+number(in.ID), nil)
		})
}
