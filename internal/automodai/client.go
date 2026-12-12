package automodai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxMessageRunes = 4000
	maxTokens       = 128
	maxResponseBody = 64 << 10
	// A hosted model can sit in a queue before the first response byte.
	// The automod caller uses a 20s context for database work. This budget
	// is separate so that shorter deadline does not cancel the model call.
	classifyTimeout = 45 * time.Second
)

// Settings is operator configuration for AI-augmented auto-moderation.
// BaseURL is an OpenAI-compatible API origin, including the /v1 prefix.
// Model is the chat model id on that endpoint.
type Settings struct {
	BaseURL string
	APIKey  string
	Model   string
}

// Enabled reports whether a server may turn the check on.
func (s Settings) Enabled() bool {
	return s.APIKey != "" && s.BaseURL != "" && s.Model != ""
}

// FromEnv reads AI-augmented auto-moderation settings.
// All three values empty leaves the check off.
// A key requires a base URL and a model. A base URL or model without its pair is an error.
func FromEnv(baseURL, apiKey, model string) (Settings, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	apiKey = strings.TrimSpace(apiKey)
	model = strings.TrimSpace(model)
	if baseURL == "" && apiKey == "" && model == "" {
		return Settings{}, nil
	}
	if baseURL == "" || model == "" {
		return Settings{}, fmt.Errorf("AUTOMOD_AI_BASE_URL and AUTOMOD_AI_MODEL must both be set for AI-augmented auto-moderation")
	}
	if err := checkBaseURL(baseURL); err != nil {
		return Settings{}, err
	}
	if err := checkModel(model); err != nil {
		return Settings{}, err
	}
	if strings.ContainsAny(apiKey, "\r\n") || len(apiKey) > 4096 {
		return Settings{}, fmt.Errorf("AUTOMOD_AI_API_KEY is not a usable key")
	}
	return Settings{BaseURL: baseURL, APIKey: apiKey, Model: model}, nil
}

func checkBaseURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("AUTOMOD_AI_BASE_URL must be an http or https URL with no user info, query, or fragment")
	}
	return nil
}

func checkModel(model string) error {
	if strings.ContainsAny(model, "\r\n") || len(model) > 128 {
		return fmt.Errorf("AUTOMOD_AI_MODEL must be a single line of at most 128 characters")
	}
	return nil
}

// Verdict is one classification. Only an unsafe verdict removes a message.
// Controversial and safe verdicts leave it up.
type Verdict struct {
	Unsafe     bool
	Categories []string
}

// Client calls an OpenAI-compatible chat endpoint.
// The model answers with Safety and Categories lines, or with a JSON object
// that has "safety" and "categories". Either shape works, so the endpoint
// and model can change without a code change.
type Client struct {
	settings Settings
	http     *http.Client
}

func New(settings Settings) *Client {
	return &Client{
		settings: settings,
		http: &http.Client{
			Timeout: classifyTimeout,
			// A redirect would send the API key to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Classify sends one message and reads the verdict.
// An empty message is safe and does not call the endpoint.
// Errors leave the decision to the caller, which fails open.
func (c *Client) Classify(ctx context.Context, content string) (Verdict, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return Verdict{}, nil
	}
	content = clipRunes(content, maxMessageRunes)
	// WithoutCancel drops a shorter parent deadline. Client.Timeout is the same
	// budget, so a stuck connection still ends.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), classifyTimeout)
	defer cancel()
	body, err := json.Marshal(chatRequest{
		Model:       c.settings.Model,
		Temperature: 0,
		MaxTokens:   maxTokens,
		Messages:    []chatMessage{{Role: "user", Content: content}},
	})
	if err != nil {
		return Verdict{}, err
	}
	endpoint, err := url.JoinPath(c.settings.BaseURL, "chat/completions")
	if err != nil {
		return Verdict{}, fmt.Errorf("moderation endpoint: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Verdict{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.settings.APIKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return Verdict{}, fmt.Errorf("moderation endpoint: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return Verdict{}, fmt.Errorf("moderation endpoint: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return Verdict{}, fmt.Errorf("moderation endpoint returned %d", resp.StatusCode)
	}
	var parsed chatResponse
	if err := json.Unmarshal(payload, &parsed); err != nil || len(parsed.Choices) == 0 {
		return Verdict{}, fmt.Errorf("moderation endpoint returned no verdict")
	}
	text := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if text == "" {
		return Verdict{}, fmt.Errorf("moderation endpoint returned an empty verdict")
	}
	return ParseVerdict(text)
}

type chatRequest struct {
	Model       string        `json:"model"`
	Temperature float64       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
	Messages    []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

var (
	safetyPattern   = regexp.MustCompile(`(?i)(?:^|\n)\s*Safety:\s*(Safe|Unsafe|Controversial)\b`)
	categoryPattern = regexp.MustCompile(`(?i)(?:^|\n)\s*Categories:\s*([^\n\r]+)`)
	categoryWord    = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} &'./-]{0,59}$`)
)

// ParseVerdict reads a guard-model answer.
// The text form is "Safety: Unsafe" and "Categories: Violent".
// The JSON form is {"safety":"unsafe","categories":["Violent"]}.
func ParseVerdict(text string) (Verdict, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Verdict{}, fmt.Errorf("unrecognized moderation verdict")
	}
	if strings.HasPrefix(text, "{") {
		return parseJSONVerdict(text)
	}
	match := safetyPattern.FindStringSubmatch(text)
	if match == nil {
		return Verdict{}, fmt.Errorf("unrecognized moderation verdict")
	}
	categories := []string{}
	if found := categoryPattern.FindStringSubmatch(text); found != nil {
		categories = splitCategories(found[1])
	}
	return verdictFrom(match[1], categories)
}

func parseJSONVerdict(text string) (Verdict, error) {
	var body struct {
		Safety     string          `json:"safety"`
		Categories json.RawMessage `json:"categories"`
	}
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		return Verdict{}, fmt.Errorf("unrecognized moderation verdict")
	}
	return verdictFrom(body.Safety, categoriesField(body.Categories))
}

func categoriesField(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return splitCategories(one)
	}
	var many []string
	if json.Unmarshal(raw, &many) != nil {
		return nil
	}
	out := make([]string, 0, len(many))
	for _, item := range many {
		out = append(out, splitCategories(item)...)
	}
	return out
}

func verdictFrom(label string, categories []string) (Verdict, error) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "safe", "controversial":
		return Verdict{}, nil
	case "unsafe":
		return Verdict{Unsafe: true, Categories: cleanCategories(categories)}, nil
	default:
		return Verdict{}, fmt.Errorf("unrecognized moderation verdict")
	}
}

func splitCategories(line string) []string {
	parts := strings.Split(line, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func cleanCategories(items []string) []string {
	out := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" || strings.EqualFold(item, "none") || !categoryWord.MatchString(item) {
			continue
		}
		key := strings.ToLower(item)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
		if len(out) == 4 {
			break
		}
	}
	return out
}

func clipRunes(content string, max int) string {
	if utf8.RuneCountInString(content) <= max {
		return content
	}
	count := 0
	for i := range content {
		if count == max {
			return content[:i]
		}
		count++
	}
	return content
}
