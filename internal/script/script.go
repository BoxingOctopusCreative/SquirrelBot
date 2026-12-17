package script

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/osteele/liquid"
	lua "github.com/yuin/gopher-lua"
)

const (
	KindText = "text"
	KindLua  = "lua"

	OpReply      = "reply"
	OpDM         = "dm"
	OpReact      = "react"
	OpDelete     = "delete"
	OpAddRole    = "addRole"
	OpRemoveRole = "removeRole"
	// OpTimer starts a timer that DMs the author later: once, or on repeat.
	OpTimer = "timer"
	// OpStopTimers stops the author's timers for this command.
	OpStopTimers = "stopTimers"

	luaBudget      = 200 * time.Millisecond
	maxRoleChanges = 5
	maxDMs         = 5
	maxLiquid      = 4000
	maxNewTimers   = 1

	// MinRemind and MinEvery are the shortest waits remind and every accept.
	MinRemind = time.Minute
	MinEvery  = 5 * time.Minute
)

var commandLiquid = func() *liquid.Engine {
	engine := liquid.NewEngine()
	engine.StrictVariables()
	engine.UnregisterTag("include")
	engine.UnregisterTag("render")
	return engine
}()

var hiddenGlobals = []string{
	"load", "loadstring", "loadfile", "dofile", "getfenv", "setfenv",
	"print", "collectgarbage", "module", "require", "newproxy", "_printregs", "_G",
}

var safeGlobals = []string{
	"assert", "error", "ipairs", "next", "pairs", "pcall", "rawequal",
	"rawget", "rawset", "select", "tonumber", "tostring", "type", "unpack", "xpcall",
	"string", "table", "math",
}

// Role is a role a script is allowed to add or remove.
type Role struct {
	ID   string
	Name string
}

// Member is a member mentioned in the triggering message.
type Member struct {
	ID      string
	Name    string
	Display string
}

// Input is the triggering message and the roles selected for the command.
type Input struct {
	Source        string
	Kind          string
	Prefix        string
	Args          []string
	ArgsText      string
	AuthorID      string
	AuthorName    string
	AuthorDisplay string
	AuthorRoleIDs []string
	ChannelID     string
	GuildID       string
	GuildName     string
	Allowed       []Role
	// Mentions are the members the message mentioned, without bots. A script may DM them.
	Mentions []Member
	// Timers counts the author's running timers for this command when it starts.
	Timers int
}

// Effect is one action to apply after a script returns.
type Effect struct {
	Op    string
	Value string
	// Target is the user an effect is aimed at, when it is not the author.
	Target string `json:",omitempty"`
	// Embeds go with a reply or a DM. Value may be empty when there are embeds.
	Embeds []Embed `json:",omitempty"`
	// Seconds is how long a timer waits before each DM.
	Seconds int `json:",omitempty"`
	// Repeat keeps a timer going after its first DM.
	Repeat bool `json:",omitempty"`
}

type runtime struct {
	in          Input
	effects     []Effect
	replied     bool
	dmed        map[string]bool
	reacted     bool
	deleted     bool
	roleChanges int
	newTimers   int
}

// Compile checks Lua syntax without running the script.
func Compile(source string) error {
	state := newState()
	defer state.Close()
	_, err := state.LoadString(source)
	if err != nil {
		return err
	}
	return nil
}

// runLua executes a Lua command in a fresh state with no file, process, or package access.
// It runs inside a worker process; see Run.
func runLua(ctx context.Context, in Input) ([]Effect, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	state := newState()
	defer state.Close()
	lua.OpenBase(state)
	lua.OpenString(state)
	lua.OpenTable(state)
	lua.OpenMath(state)

	rt := &runtime{in: in}
	api := state.NewTable()
	for _, name := range safeGlobals {
		api.RawSetString(name, state.GetGlobal(name))
	}
	for _, name := range hiddenGlobals {
		state.SetGlobal(name, lua.LNil)
	}
	api.RawSetString("reply", state.NewFunction(rt.reply))
	api.RawSetString("dm", state.NewFunction(rt.dm))
	api.RawSetString("liquid", state.NewFunction(rt.liquid))
	api.RawSetString("react", state.NewFunction(rt.react))
	api.RawSetString("delete", state.NewFunction(rt.deleteMessage))
	api.RawSetString("addRole", state.NewFunction(rt.addRole))
	api.RawSetString("removeRole", state.NewFunction(rt.removeRole))
	api.RawSetString("remind", state.NewFunction(rt.remind))
	api.RawSetString("every", state.NewFunction(rt.every))
	api.RawSetString("stopTimers", state.NewFunction(rt.stopTimers))
	api.RawSetString("timers", lua.LNumber(in.Timers))
	api.RawSetString("argsText", lua.LString(in.ArgsText))
	api.RawSetString("args", stringTable(state, in.Args))
	api.RawSetString("author", authorTable(state, in))
	api.RawSetString("guild", guildTable(state, in))
	api.RawSetString("mentions", mentionsTable(state, in.Mentions))
	api.RawSetString("channelId", lua.LString(in.ChannelID))
	api.RawSetString("prefix", lua.LString(in.Prefix))

	env := state.NewTable()
	meta := state.NewTable()
	meta.RawSetString("__index", api)
	meta.RawSetString("__newindex", state.NewFunction(readOnlyGlobal))
	meta.RawSetString("__metatable", lua.LString("locked"))
	state.SetMetatable(env, meta)

	state.SetTop(0)
	fn, err := state.LoadString(in.Source)
	if err != nil {
		return nil, err
	}
	state.SetFEnv(fn, env)
	luaCtx, cancel := context.WithTimeout(ctx, luaBudget)
	defer cancel()
	state.SetContext(luaCtx)
	state.Push(fn)
	if err := state.PCall(0, lua.MultRet, nil); err != nil {
		return nil, err
	}
	if !rt.replied && state.GetTop() >= 1 {
		switch returned := state.Get(1).(type) {
		case lua.LString:
			text := string(returned)
			if strings.TrimSpace(text) != "" {
				if utf8.RuneCountInString(text) > domain.MaxCustomResponse {
					return nil, errors.New("reply must be 1500 characters or fewer")
				}
				rt.effects = append(rt.effects, Effect{Op: OpReply, Value: text})
			}
		case *lua.LTable:
			msg, err := readMessage(returned, "reply")
			if err != nil {
				return nil, err
			}
			rt.effects = append(rt.effects, Effect{Op: OpReply, Value: msg.content, Embeds: msg.embeds})
		}
	}
	return rt.effects, nil
}

// ErrorText flattens an error into one short line for an admin.
func ErrorText(err error) string {
	if err == nil {
		return ""
	}
	message := strings.TrimSpace(err.Error())
	message = strings.ReplaceAll(message, "\n", " ")
	message = strings.Join(strings.Fields(message), " ")
	if utf8.RuneCountInString(message) > 180 {
		message = string([]rune(message)[:180])
	}
	return message
}

func newState() *lua.LState {
	return lua.NewState(lua.Options{
		CallStackSize:       128,
		RegistrySize:        1024,
		RegistryMaxSize:     1024,
		SkipOpenLibs:        true,
		IncludeGoStackTrace: false,
	})
}

func readOnlyGlobal(state *lua.LState) int {
	state.RaiseError("globals are read-only")
	return 0
}

func (rt *runtime) reply(state *lua.LState) int {
	if rt.replied {
		state.RaiseError("reply can be called once")
		return 0
	}
	msg, err := readMessage(state.CheckAny(1), "reply")
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	rt.replied = true
	rt.effects = append(rt.effects, Effect{Op: OpReply, Value: msg.content, Embeds: msg.embeds})
	return 0
}

// dm sends a direct message to the member who ran the command, or with a second
// argument to a member the message mentioned. A script cannot reach anyone else,
// so a command cannot be turned on members who never touched it.
func (rt *runtime) dm(state *lua.LState) int {
	content := state.CheckAny(1)
	target, err := resolveDMTarget(state.OptString(2, ""), rt.in)
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	if rt.dmed == nil {
		rt.dmed = map[string]bool{}
	}
	if rt.dmed[target] {
		state.RaiseError("dm can message each member once")
		return 0
	}
	if len(rt.dmed) >= maxDMs {
		state.RaiseError("a command can send at most 5 DMs")
		return 0
	}
	msg, err := readMessage(content, "dm")
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	rt.dmed[target] = true
	effect := Effect{Op: OpDM, Value: msg.content, Embeds: msg.embeds}
	if target != rt.in.AuthorID {
		effect.Target = target
	}
	rt.effects = append(rt.effects, effect)
	return 0
}

// resolveDMTarget accepts a user id or mention and returns the id when it is the
// author or a mentioned member. An empty token means the author.
func resolveDMTarget(token string, in Input) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return in.AuthorID, nil
	}
	if strings.HasPrefix(token, "<@") && strings.HasSuffix(token, ">") {
		token = strings.TrimPrefix(token[2:len(token)-1], "!")
	}
	if token == in.AuthorID {
		return token, nil
	}
	for _, member := range in.Mentions {
		if member.ID == token {
			return token, nil
		}
	}
	return "", errors.New("dm can only message the author or a member mentioned in the command")
}

func (rt *runtime) liquid(state *lua.LState) int {
	template := state.CheckString(1)
	if utf8.RuneCountInString(template) > maxLiquid {
		state.RaiseError("liquid template is too long")
		return 0
	}
	rendered, err := commandLiquid.ParseAndRenderString(template, commandBindings(rt.in))
	if err != nil {
		state.RaiseError("%s", ErrorText(err))
		return 0
	}
	if utf8.RuneCountInString(rendered) > domain.MaxCustomResponse {
		state.RaiseError("liquid result is too long")
		return 0
	}
	state.Push(lua.LString(rendered))
	return 1
}

func (rt *runtime) react(state *lua.LState) int {
	if rt.reacted {
		state.RaiseError("react can be called once")
		return 0
	}
	emoji, err := normalizeEmoji(state.CheckString(1))
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	rt.reacted = true
	rt.effects = append(rt.effects, Effect{Op: OpReact, Value: emoji})
	return 0
}

func (rt *runtime) deleteMessage(state *lua.LState) int {
	if rt.deleted {
		state.RaiseError("delete can be called once")
		return 0
	}
	rt.deleted = true
	rt.effects = append(rt.effects, Effect{Op: OpDelete})
	return 0
}

func (rt *runtime) addRole(state *lua.LState) int {
	return rt.changeRole(state, OpAddRole)
}

func (rt *runtime) removeRole(state *lua.LState) int {
	return rt.changeRole(state, OpRemoveRole)
}

func (rt *runtime) changeRole(state *lua.LState, op string) int {
	if rt.roleChanges >= maxRoleChanges {
		state.RaiseError("a command can change at most 5 roles")
		return 0
	}
	id, err := resolveRole(state.CheckString(1), rt.in.Allowed)
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	rt.roleChanges++
	rt.effects = append(rt.effects, Effect{Op: op, Value: id})
	return 0
}

func (rt *runtime) remind(state *lua.LState) int {
	return rt.startTimer(state, "remind", MinRemind, false)
}

func (rt *runtime) every(state *lua.LState) int {
	return rt.startTimer(state, "every", MinEvery, true)
}

// startTimer asks for a DM to the author after a wait. Timers only ever DM the member
// who ran the command, so nobody gets reminders they did not ask for.
func (rt *runtime) startTimer(state *lua.LState, name string, min time.Duration, repeat bool) int {
	if rt.newTimers >= maxNewTimers {
		state.RaiseError("a command can start one timer per run")
		return 0
	}
	wait, err := readWait(state.CheckAny(1), name, min)
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	msg, err := readMessage(state.CheckAny(2), name)
	if err != nil {
		state.RaiseError("%s", err.Error())
		return 0
	}
	rt.newTimers++
	rt.effects = append(rt.effects, Effect{
		Op: OpTimer, Value: msg.content, Embeds: msg.embeds,
		Seconds: int(wait / time.Second), Repeat: repeat,
	})
	return 0
}

func (rt *runtime) stopTimers(state *lua.LState) int {
	rt.effects = append(rt.effects, Effect{Op: OpStopTimers})
	return 0
}

// readWait takes a duration like "1h" or "1d12h", or a number of seconds.
func readWait(value lua.LValue, name string, min time.Duration) (time.Duration, error) {
	var wait time.Duration
	switch v := value.(type) {
	case lua.LNumber:
		seconds := float64(v)
		if seconds != seconds || seconds > MaxTimerWait.Seconds() {
			return 0, fmt.Errorf("%s cannot wait longer than 366 days", name)
		}
		wait = time.Duration(seconds * float64(time.Second))
	case lua.LString:
		parsed, err := domain.ParseDuration(string(v))
		if err != nil {
			return 0, fmt.Errorf("%s: %s", name, err.Error())
		}
		wait = parsed
	default:
		return 0, fmt.Errorf("%s takes a wait like \"1h\" or a number of seconds", name)
	}
	if wait < min {
		return 0, fmt.Errorf("%s must wait at least %s", name, domain.FormatDuration(min))
	}
	if wait > MaxTimerWait {
		return 0, fmt.Errorf("%s cannot wait longer than 366 days", name)
	}
	return wait, nil
}

// MaxTimerWait is the longest wait remind and every accept.
const MaxTimerWait = 366 * 24 * time.Hour

func commandBindings(in Input) map[string]any {
	return map[string]any{
		"author": map[string]any{
			"name":         in.AuthorName,
			"id":           in.AuthorID,
			"display_name": in.AuthorDisplay,
		},
		"args": in.ArgsText,
		"guild": map[string]any{
			"name": in.GuildName,
		},
		"prefix": in.Prefix,
	}
}

func resolveRole(token string, allowed []Role) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("name a role")
	}
	for _, role := range allowed {
		if role.ID == token {
			return role.ID, nil
		}
	}
	id := ""
	matches := 0
	for _, role := range allowed {
		if strings.EqualFold(role.Name, token) {
			id = role.ID
			matches++
		}
	}
	if matches == 1 {
		return id, nil
	}
	if matches > 1 {
		return "", errors.New("that role name matches more than one allowed role")
	}
	return "", errors.New("that role is not allowed for this command")
}

func normalizeEmoji(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "<") && strings.HasSuffix(raw, ">") && len(raw) >= 2 {
		raw = raw[1 : len(raw)-1]
	}
	raw = strings.TrimPrefix(raw, ":")
	if raw == "" || len(raw) > 64 || strings.ContainsAny(raw, " \n\t") {
		return "", errors.New("use an emoji, or a custom emoji as name:id")
	}
	return raw, nil
}

func stringTable(state *lua.LState, values []string) *lua.LTable {
	table := state.NewTable()
	for i, value := range values {
		table.RawSetInt(i+1, lua.LString(value))
	}
	return table
}

func authorTable(state *lua.LState, in Input) *lua.LTable {
	table := state.NewTable()
	table.RawSetString("id", lua.LString(in.AuthorID))
	table.RawSetString("name", lua.LString(in.AuthorName))
	table.RawSetString("displayName", lua.LString(in.AuthorDisplay))
	table.RawSetString("roleIds", stringTable(state, in.AuthorRoleIDs))
	return table
}

func mentionsTable(state *lua.LState, members []Member) *lua.LTable {
	table := state.NewTable()
	for i, member := range members {
		entry := state.NewTable()
		entry.RawSetString("id", lua.LString(member.ID))
		entry.RawSetString("name", lua.LString(member.Name))
		entry.RawSetString("displayName", lua.LString(member.Display))
		table.RawSetInt(i+1, entry)
	}
	return table
}

func guildTable(state *lua.LState, in Input) *lua.LTable {
	table := state.NewTable()
	table.RawSetString("id", lua.LString(in.GuildID))
	table.RawSetString("name", lua.LString(in.GuildName))
	return table
}

// CheckLiquid parses and renders a template with sample values, the way liquid() would.
// It catches syntax errors, unknown filters, and variables a command never gets.
func CheckLiquid(template string) error {
	sample := Input{
		Prefix:        "!",
		ArgsText:      "one two",
		AuthorID:      "100000000000000001",
		AuthorName:    "member",
		AuthorDisplay: "Member",
		GuildName:     "Server",
	}
	_, err := commandLiquid.ParseAndRenderString(template, commandBindings(sample))
	return err
}

// apiGlobals are the names runLua adds for a command. Keep in step with runLua.
var apiGlobals = []string{
	"reply", "dm", "liquid", "react", "delete", "addRole", "removeRole",
	"remind", "every", "stopTimers",
	"args", "argsText", "author", "guild", "mentions", "channelId", "prefix", "timers",
}

// Globals lists every global name a command script can read.
func Globals() []string {
	out := append([]string{}, safeGlobals...)
	return append(out, apiGlobals...)
}
