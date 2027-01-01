package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/commandai"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fields = map[string]json.RawMessage

// feature is one part of the bot an agent can read, and turn on or off.
type feature struct {
	// read returns the settings as saved.
	read func(agentCall) (fields, error)
	// flag is the field in those settings that says whether the feature is on.
	flag string
	// save writes the settings back whole. It is nil when only the switch can be written.
	save func(agentCall, fields) (json.RawMessage, error)
	// toggle writes only the switch.
	toggle string
}

var welcomeFields = []string{"welcomeEnabled", "welcomeChannelId", "welcomeMessage", "leaveChannelId", "leaveMessage", "autoroleId"}
var generalFields = []string{"name", "prefix", "modRoleId", "adminRoleId", "modLogChannelId"}

func inBundle(key string) func(agentCall) (fields, error) {
	return func(a agentCall) (fields, error) {
		bundle, err := a.get(a.guild)
		if err != nil {
			return nil, err
		}
		var out fields
		return out, json.Unmarshal(bundle[key], &out)
	}
}

func at(path string) func(agentCall) (fields, error) {
	return func(a agentCall) (fields, error) { return a.get(a.guild + path) }
}

func saveAt(method, path string) func(agentCall, fields) (json.RawMessage, error) {
	return func(a agentCall, body fields) (json.RawMessage, error) { return a.api(method, a.guild+path, body) }
}

var features = map[string]feature{
	"general":            {read: inBundle("guild"), save: saveAt(http.MethodPatch, "")},
	"welcome":            {read: inBundle("guild"), flag: "welcomeEnabled", save: saveAt(http.MethodPatch, "")},
	"automod":            {read: inBundle("automod"), flag: "enabled", save: saveAt(http.MethodPut, "/automod")},
	"logging":            {read: inBundle("logging"), flag: "enabled", save: saveAt(http.MethodPut, "/logging")},
	"starboard":          {read: inBundle("starboard"), flag: "enabled", save: saveAt(http.MethodPut, "/starboard")},
	"levels":             {read: inBundle("levels"), flag: "enabled", save: saveAt(http.MethodPut, "/levels")},
	"birthdays":          {read: inBundle("birthdays"), flag: "enabled", save: saveAt(http.MethodPut, "/birthdays")},
	"channel_locks":      {read: inBundle("channelLocks"), flag: "enabled", save: saveAt(http.MethodPut, "/channel-locks")},
	"mutes":              {read: inBundle("mutes"), flag: "enabled", save: saveAt(http.MethodPut, "/mutes")},
	"release_notes":      {read: inBundle("releaseNotes"), flag: "enabled", save: saveAt(http.MethodPut, "/release-notes")},
	"tickets":            {read: inBundle("tickets"), flag: "enabled", save: saveAt(http.MethodPut, "/tickets")},
	"server_application": {read: inBundle("gate"), flag: "active", save: saveAt(http.MethodPut, "/gate")},
	"introductions":      {read: at("/introductions"), flag: "enabled", save: saveAt(http.MethodPut, "/introductions")},
	"confessions":        {read: readConfessions, flag: "enabled", toggle: "/confessions"},
	"announcements":      {read: readAnnouncements, flag: "enabled", toggle: "/announcements/enabled"},
	"reaction_roles":     {read: readReactionRoles, flag: "enabled", toggle: "/reaction-roles/enabled"},
	"timed_purge":        {read: at("/purges"), flag: "enabled", toggle: "/purges/enabled"},
	"thread_cleanup":     {read: at("/thread-cleanup"), flag: "enabled", toggle: "/thread-cleanup/enabled"},
	"commands":           {read: readCommands},
}

func featureNames(only func(feature) bool) string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(features)) {
		if only(features[name]) {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

func unknownFeature(only func(feature) bool) error {
	return apiError{"Choose one of these features: " + featureNames(only) + "."}
}

func anyFeature(feature) bool          { return true }
func switchableFeature(f feature) bool { return f.flag != "" }

func readConfessions(a agentCall) (fields, error) {
	bundle, err := a.get(a.guild)
	if err != nil {
		return nil, err
	}
	var out fields
	if err := json.Unmarshal(bundle["confessions"], &out); err != nil {
		return nil, err
	}
	out["rooms"] = bundle["confessionRooms"]
	return out, nil
}

func readAnnouncements(a agentCall) (fields, error) {
	return a.withSwitch("announcementsEnabled", "/announcements", "/announcement-templates")
}

func readReactionRoles(a agentCall) (fields, error) {
	return a.withSwitch("reactionsEnabled", "/reaction-roles")
}

// withSwitch joins pages whose on and off switch is kept with the server's own settings.
func (a agentCall) withSwitch(flag string, paths ...string) (fields, error) {
	guild, err := inBundle("guild")(a)
	if err != nil {
		return nil, err
	}
	out := fields{"enabled": guild[flag]}
	for _, path := range paths {
		page, err := a.get(a.guild + path)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, page)
	}
	return out, nil
}

// readCommands leaves the scripts out, since a server can have many long ones.
func readCommands(a agentCall) (fields, error) {
	saved, err := a.savedCommands()
	if err != nil {
		return nil, err
	}
	type summary struct {
		Name    string   `json:"name"`
		RoleIDs []string `json:"roleIds"`
		Timers  int      `json:"timers"`
	}
	list := make([]summary, 0, len(saved))
	for _, command := range saved {
		list = append(list, summary{Name: command.Name, RoleIDs: command.RoleIDs, Timers: command.Timers})
	}
	raw, err := json.Marshal(list)
	return fields{"commands": raw}, err
}

func (a agentCall) savedCommands() ([]store.CustomCommand, error) {
	page, err := a.get(a.guild + "/commands")
	if err != nil {
		return nil, err
	}
	var saved []store.CustomCommand
	return saved, json.Unmarshal(page["commands"], &saved)
}

func pick(from fields, keys []string) fields {
	out := fields{}
	for _, key := range keys {
		if value, ok := from[key]; ok {
			out[key] = value
		}
	}
	return out
}

type noArgs struct{}

type serverArg struct {
	ServerID string `json:"serverId" jsonschema:"The Discord server's id, from list_servers"`
}

type settingsArgs struct {
	serverArg
	Feature string `json:"feature" jsonschema:"Which feature to read, named as in get_server_overview, or general or commands"`
}

type checkArgs struct {
	serverArg
	Feature string `json:"feature" jsonschema:"Which feature to check, named as in get_server_overview, or general"`
}

type commandNameArgs struct {
	serverArg
	Name string `json:"name" jsonschema:"The command's name, without the prefix"`
}

type testCommandArgs struct {
	serverArg
	Script   string   `json:"script" jsonschema:"The whole Lua script"`
	TestArgs string   `json:"testArgs,omitempty" jsonschema:"What the member types after the command name in the test"`
	RoleIDs  []string `json:"roleIds,omitempty" jsonschema:"Roles the script may add or remove"`
}

func viewTool(name, title, description string) *mcp.Tool {
	closed := false
	return &mcp.Tool{Name: name, Title: title, Description: description, Annotations: &mcp.ToolAnnotations{
		Title: title, ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closed,
	}}
}

func (s *Server) addMCPReadTools(server *mcp.Server) {
	addAgentTool(server, s, viewTool("list_servers", "List Servers",
		"Lists the Discord servers this person can set up SquirrelBot on. Start here to get a serverId."),
		func(a agentCall, _ noArgs) (any, error) { return a.api(http.MethodGet, "/api/guilds", nil) })

	addAgentTool(server, s, viewTool("get_server_overview", "Get Server Overview",
		"Shows which SquirrelBot features are on or off in a server, its general settings, and whether this person has Manage Server."),
		func(a agentCall, _ serverArg) (any, error) {
			bundle, err := a.get(a.guild)
			if err != nil {
				return nil, err
			}
			on := map[string]json.RawMessage{}
			for name, f := range features {
				if f.flag == "" {
					continue
				}
				settings, err := f.read(a)
				if err != nil {
					return nil, err
				}
				on[name] = settings[f.flag]
			}
			var guild fields
			if err := json.Unmarshal(bundle["guild"], &guild); err != nil {
				return nil, err
			}
			return map[string]any{
				"general": pick(guild, generalFields), "featuresOn": on,
				"automodAiAvailable": bundle["automodAi"], "personHasManageServer": bundle["manageServer"],
			}, nil
		})

	addAgentTool(server, s, viewTool("get_settings", "Get Feature Settings",
		"Reads everything saved for one feature. Read it before you change it. Features: "+featureNames(anyFeature)+"."),
		func(a agentCall, in settingsArgs) (any, error) {
			f, ok := features[in.Feature]
			if !ok {
				return nil, unknownFeature(anyFeature)
			}
			settings, err := f.read(a)
			if err != nil {
				return nil, err
			}
			switch in.Feature {
			case "general":
				return pick(settings, generalFields), nil
			case "welcome":
				return pick(settings, welcomeFields), nil
			}
			return settings, nil
		})

	addAgentTool(server, s, viewTool("check_setup", "Check Setup in Discord",
		"Looks at Discord right now to confirm one feature works. Use it after you change or post something. It says whether the bot's posts are there and what they say, how many members reacted, whether channels and roles still exist, and which permissions are missing. ready is true when the feature is on and nothing would stop it. It reads only SquirrelBot's own panels and announcements, never what members write. Works for every feature except commands, which test_command covers."),
		func(a agentCall, in checkArgs) (any, error) {
			return a.api(http.MethodGet, a.guild+"/checks"+segment(in.Feature), nil)
		})

	addAgentTool(server, s, viewTool("list_channels_and_roles", "List Channels and Roles",
		"Lists a server's text channels, categories, roles from highest to lowest, and custom emoji, with their ids. Forum channels are in the thread_cleanup settings. A managed role belongs to an integration and cannot be given out."),
		func(a agentCall, _ serverArg) (any, error) {
			bundle, err := a.get(a.guild)
			if err != nil {
				return nil, err
			}
			return pick(bundle, []string{"channels", "categories", "roles", "emojis"}), nil
		})

	addAgentTool(server, s, viewTool("get_command", "Get Command Script",
		"Reads one saved custom command, with its Lua script."),
		func(a agentCall, in commandNameArgs) (any, error) {
			command, ok, err := a.savedCommand(in.Name)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, apiError{"Unknown command."}
			}
			return map[string]any{
				"name": command.Name, "kind": command.Kind, "script": command.Response,
				"roleIds": command.RoleIDs, "timers": command.Timers,
			}, nil
		})

	addAgentTool(server, s, viewTool("get_command_guide", "Get Command Scripting Guide",
		"Explains how to write a custom command: the Lua version, every function and variable, limits, and examples. Read it before you write a script."),
		func(agentCall, noArgs) (any, error) { return map[string]string{"guide": commandai.ScriptGuide()}, nil })

	addAgentTool(server, s, viewTool("test_command", "Test Command Script",
		"Checks a script and runs it once with sample values. Nothing is saved or posted. Use it before save_command."),
		func(a agentCall, in testCommandArgs) (any, error) {
			return a.api(http.MethodPost, a.guild+"/commands/assistant/diagnose", map[string]any{
				"script": in.Script, "testArgs": in.TestArgs, "roleIds": in.RoleIDs,
			})
		})
}

func (a agentCall) savedCommand(name string) (store.CustomCommand, bool, error) {
	saved, err := a.savedCommands()
	if err != nil {
		return store.CustomCommand{}, false, err
	}
	name = strings.ToLower(strings.TrimSpace(name))
	for _, command := range saved {
		if command.Name == name {
			return command, true, nil
		}
	}
	return store.CustomCommand{}, false, nil
}

// segment makes a value from an agent safe to put in an API path.
func segment(value string) string { return "/" + url.PathEscape(value) }
