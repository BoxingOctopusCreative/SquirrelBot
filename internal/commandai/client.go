// Package commandai writes custom command scripts with a hosted chat model.
// The dashboard keeps the conversation; each request sends it whole, so the
// server stores nothing and an admin can compact the history when it grows.
package commandai

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed prompt.md
var basePrompt string

const (
	// DefaultBaseURL is OVHcloud AI Endpoints' OpenAI-compatible API.
	DefaultBaseURL = "https://oai.endpoints.kepler.ai.cloud.ovh.net/v1"

	maxScriptRunes  = 8000
	maxReplyTokens  = 4096
	maxSummaryToken = 2048
	maxResponseBody = 1 << 20
	// Large models can queue and think for a while before the first byte.
	requestTimeout = 150 * time.Second

	// Limits on what the dashboard may send.
	MaxMessages      = 120
	MaxMessageRunes  = 24000
	MaxHistoryRunes  = 200000
	MaxRoleNames     = 10
	maxRoleNameRunes = 100
)

// Model is one chat model an admin may pick.
type Model struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	ContextTokens int    `json:"contextTokens"`
}

// Settings is operator configuration for the command assistant.
type Settings struct {
	BaseURL string
	APIKey  string
	Models  []Model
}

// Enabled reports whether the dashboard may show the assistant.
func (s Settings) Enabled() bool {
	return s.APIKey != "" && s.BaseURL != "" && len(s.Models) > 0
}

// Find returns the model with this id.
func (s Settings) Find(id string) (Model, bool) {
	for _, m := range s.Models {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

// FromEnv reads the assistant settings. An empty key leaves it off.
// The model ids default to OVHcloud's names and can be overridden one by one,
// since a provider can rename a model without notice.
func FromEnv(baseURL, apiKey, qwen, deepseek, gptOSS string) (Settings, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	apiKey = strings.TrimSpace(apiKey)
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return Settings{}, fmt.Errorf("COMMAND_AI_BASE_URL must be an http or https URL with no user info, query, or fragment")
	}
	if strings.ContainsAny(apiKey, "\r\n") || len(apiKey) > 4096 {
		return Settings{}, fmt.Errorf("COMMAND_AI_API_KEY is not a usable key")
	}
	models := []Model{
		{ID: pick(qwen, "Qwen3.5-397B-A17B"), Label: "Qwen3.5 397B (best quality)", ContextTokens: 262144},
		{ID: pick(deepseek, "DeepSeek-V4.1-Flash"), Label: "DeepSeek V4.1 Flash (fast)", ContextTokens: 131072},
		{ID: pick(gptOSS, "gpt-oss-120b"), Label: "gpt-oss 120B", ContextTokens: 131072},
	}
	for _, m := range models {
		if strings.ContainsAny(m.ID, "\r\n") || len(m.ID) > 128 {
			return Settings{}, fmt.Errorf("COMMAND_AI_MODEL_* values must be a single line of at most 128 characters")
		}
	}
	return Settings{BaseURL: baseURL, APIKey: apiKey, Models: models}, nil
}

func pick(value, fallback string) string {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return fallback
}

// Message is one turn of the conversation.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Context is what the model should know about the command being edited.
type Context struct {
	Prefix    string
	GuildName string
	RoleNames []string
	Script    string
	// CommandName is set when the admin is editing a saved command.
	CommandName string
	// Diagnosis is the checker's report and a test run of Script, when there is one.
	Diagnosis *Diagnosis
}

// Usage counts tokens. ContextTokens is roughly how large the conversation is
// now, reply included. SpentTokens is everything billed for this request.
type Usage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	ContextTokens    int `json:"contextTokens"`
	SpentTokens      int `json:"spentTokens"`
}

// Reply is the assistant's answer to one message.
type Reply struct {
	Content  string `json:"content"`
	Script   string `json:"script,omitempty"`
	Check    *Check `json:"check,omitempty"`
	Repaired bool   `json:"repaired"`
	Usage    Usage  `json:"usage"`
}

// Client calls an OpenAI-compatible chat endpoint.
type Client struct {
	settings Settings
	http     *http.Client
}

func New(settings Settings) *Client {
	return &Client{
		settings: settings,
		http: &http.Client{
			Timeout: requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) Settings() Settings { return c.settings }

// ValidateHistory checks a conversation from the dashboard. A chat request must
// end with the admin's message; a compact request may end with either side.
func ValidateHistory(history []Message, endsWithUser bool) error {
	if len(history) == 0 {
		return errors.New("Write a message first.")
	}
	if len(history) > MaxMessages {
		return errors.New("This conversation is too long. Compact it first.")
	}
	total := 0
	for _, m := range history {
		if m.Role != "user" && m.Role != "assistant" {
			return errors.New("Messages must come from the user or the assistant.")
		}
		n := utf8.RuneCountInString(m.Content)
		if n == 0 || n > MaxMessageRunes {
			return fmt.Errorf("Each message must be 1 to %d characters.", MaxMessageRunes)
		}
		total += n
	}
	if total > MaxHistoryRunes {
		return errors.New("This conversation is too long. Compact it first.")
	}
	if endsWithUser && history[len(history)-1].Role != "user" {
		return errors.New("The last message must be yours.")
	}
	return nil
}

// ScriptGuide is the part of the prompt that documents scripts, without the instructions
// that only make sense in the dashboard's chat.
func ScriptGuide() string {
	guide := basePrompt
	if start := strings.Index(guide, "# How a command runs"); start >= 0 {
		guide = guide[start:]
	}
	if end := strings.Index(guide, "# How to answer"); end >= 0 {
		guide = guide[:end]
	}
	return strings.TrimSpace(guide)
}

// SystemPrompt is the base prompt plus what is known about this command.
func SystemPrompt(cx Context) string {
	var b strings.Builder
	b.WriteString(basePrompt)
	b.WriteString("\n# This server\n\n")
	prefix := cx.Prefix
	if prefix == "" {
		prefix = "!"
	}
	fmt.Fprintf(&b, "- Command prefix: `%s`\n", prefix)
	if cx.GuildName != "" {
		fmt.Fprintf(&b, "- Server name: %s\n", oneLine(cx.GuildName, 100))
	}
	if len(cx.RoleNames) == 0 {
		b.WriteString("- No roles are selected for this command, so addRole and removeRole will fail. If the request needs a role, tell the admin to select it under \"Roles this command may change\".\n")
	} else {
		names := make([]string, 0, len(cx.RoleNames))
		for _, name := range cx.RoleNames {
			names = append(names, `"`+oneLine(name, maxRoleNameRunes)+`"`)
		}
		fmt.Fprintf(&b, "- Roles this command may change: %s. Any other role needs the admin to select it first.\n", strings.Join(names, ", "))
	}
	if cx.CommandName != "" {
		fmt.Fprintf(&b, "\n# Editing a saved command\n\nThe admin opened the saved command `%s%s` to fix or change it. It may not work as they expect, possibly because of an earlier generated script. Read the script below and the diagnostics before answering. When something is wrong, say plainly what and why, then send the full fixed script. Keep what already works; do not rewrite the command from scratch unless asked.\n", prefix, oneLine(cx.CommandName, 32))
	}
	if strings.TrimSpace(cx.Script) != "" {
		b.WriteString("\nThe script currently in the editor (the admin may have edited it since your last answer). Treat it as the starting point:\n\n```lua\n")
		b.WriteString(cx.Script)
		b.WriteString("\n```\n")
	}
	if cx.Diagnosis != nil {
		b.WriteString("\nSquirrelBot checked and test-ran that editor script just now. The test run used sample values, so an error from a missing argument can be expected behavior rather than a bug:\n\n")
		b.WriteString(cx.Diagnosis.promptText())
	}
	return b.String()
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

// Chat answers the last message. When the answer holds a script that fails the
// checker, the model gets one chance to fix it before the answer is returned.
func (c *Client) Chat(ctx context.Context, model Model, history []Message, cx Context) (Reply, error) {
	messages := append([]Message{{Role: "system", Content: SystemPrompt(cx)}}, history...)
	first, err := c.complete(ctx, model.ID, messages, maxReplyTokens, 0.2)
	if err != nil {
		return Reply{}, err
	}
	reply := Reply{Content: first.text, Usage: Usage{
		PromptTokens:     first.usage.PromptTokens,
		CompletionTokens: first.usage.CompletionTokens,
		ContextTokens:    first.usage.PromptTokens + first.usage.CompletionTokens,
		SpentTokens:      first.usage.TotalTokens,
	}}
	reply.Script = ExtractScript(first.text)
	if reply.Script == "" {
		return reply, nil
	}
	check := CheckScript(reply.Script)
	reply.Check = &check
	if check.OK {
		return reply, nil
	}
	repair := append(messages,
		Message{Role: "assistant", Content: first.text},
		Message{Role: "user", Content: "SquirrelBot's checker rejected that script:\n- " + strings.Join(check.Problems, "\n- ") + "\n\nFix exactly these problems and send the full corrected script, with one short sentence on what changed."},
	)
	second, err := c.complete(ctx, model.ID, repair, maxReplyTokens, 0.1)
	if err != nil {
		// The first answer still helps; show it with its problems.
		return reply, nil
	}
	reply.Usage.SpentTokens += second.usage.TotalTokens
	fixed := ExtractScript(second.text)
	if fixed == "" {
		return reply, nil
	}
	fixedCheck := CheckScript(fixed)
	if !fixedCheck.OK && len(fixedCheck.Problems) >= len(check.Problems) {
		return reply, nil
	}
	reply.Content = second.text
	reply.Script = fixed
	reply.Check = &fixedCheck
	reply.Repaired = true
	reply.Usage.CompletionTokens = second.usage.CompletionTokens
	reply.Usage.ContextTokens = first.usage.PromptTokens + second.usage.CompletionTokens
	return reply, nil
}

const compactInstruction = `Compact our conversation so far into a brief for yourself, so we can continue without the full history.
Keep: what the command should do, every requirement and decision the admin stated, the latest complete script verbatim in one fenced lua block, and anything still open.
Drop: greetings, superseded scripts, checker messages that were fixed, and explanations the admin no longer needs.
Write it as notes under 300 words, plus the script. Do not address the admin.`

// Compacted is a shorter history that replaces the conversation.
type Compacted struct {
	Messages []Message `json:"messages"`
	Usage    Usage     `json:"usage"`
}

// Compact asks the model to summarize the conversation and returns a two-message history.
func (c *Client) Compact(ctx context.Context, model Model, history []Message, cx Context) (Compacted, error) {
	messages := append([]Message{{Role: "system", Content: SystemPrompt(cx)}}, history...)
	if messages[len(messages)-1].Role == "user" {
		// Two user turns in a row confuse some chat templates.
		messages = append(messages, Message{Role: "assistant", Content: "(waiting)"})
	}
	messages = append(messages, Message{Role: "user", Content: compactInstruction})
	out, err := c.complete(ctx, model.ID, messages, maxSummaryToken, 0)
	if err != nil {
		return Compacted{}, err
	}
	summary := strings.TrimSpace(out.text)
	if summary == "" {
		return Compacted{}, errors.New("the model returned an empty summary")
	}
	next := []Message{
		{Role: "user", Content: "Notes from our earlier conversation, compacted:\n\n" + summary},
		{Role: "assistant", Content: "Got it. I'll continue from these notes."},
	}
	return Compacted{Messages: next, Usage: Usage{
		PromptTokens:     out.usage.PromptTokens,
		CompletionTokens: out.usage.CompletionTokens,
		// The next request carries the system prompt and these notes; the dashboard
		// refines this after the next reply.
		ContextTokens: EstimateTokens(SystemPrompt(cx)) + EstimateTokens(next[0].Content) + 12,
		SpentTokens:   out.usage.TotalTokens,
	}}, nil
}

// EstimateTokens guesses a token count at about four characters a token.
func EstimateTokens(s string) int {
	return (utf8.RuneCountInString(s) + 3) / 4
}

type chatRequest struct {
	Model       string    `json:"model"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens"`
	Messages    []Message `json:"messages"`
}

type apiUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage apiUsage `json:"usage"`
}

type completion struct {
	text  string
	usage apiUsage
}

var thinkBlock = regexp.MustCompile(`(?s)^\s*<think>.*?</think>\s*`)

// ErrUpstream marks a failure at the model endpoint.
var ErrUpstream = errors.New("model endpoint")

func (c *Client) complete(ctx context.Context, model string, messages []Message, maxTokens int, temperature float64) (completion, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	body, err := json.Marshal(chatRequest{Model: model, Temperature: temperature, MaxTokens: maxTokens, Messages: messages})
	if err != nil {
		return completion{}, err
	}
	endpoint, err := url.JoinPath(c.settings.BaseURL, "chat/completions")
	if err != nil {
		return completion{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return completion{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.settings.APIKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return completion{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return completion{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if resp.StatusCode != http.StatusOK {
		return completion{}, fmt.Errorf("%w returned %d", ErrUpstream, resp.StatusCode)
	}
	var parsed chatResponse
	if err := json.Unmarshal(payload, &parsed); err != nil || len(parsed.Choices) == 0 {
		return completion{}, fmt.Errorf("%w returned no answer", ErrUpstream)
	}
	text := strings.TrimSpace(thinkBlock.ReplaceAllString(parsed.Choices[0].Message.Content, ""))
	if text == "" {
		return completion{}, fmt.Errorf("%w returned an empty answer", ErrUpstream)
	}
	if parsed.Usage.TotalTokens == 0 {
		in := 0
		for _, m := range messages {
			in += EstimateTokens(m.Content) + 4
		}
		parsed.Usage = apiUsage{PromptTokens: in, CompletionTokens: EstimateTokens(text)}
		parsed.Usage.TotalTokens = parsed.Usage.PromptTokens + parsed.Usage.CompletionTokens
	}
	return completion{text: text, usage: parsed.Usage}, nil
}
