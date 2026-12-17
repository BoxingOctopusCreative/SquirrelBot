package script

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	lua "github.com/yuin/gopher-lua"
)

// Discord's own embed limits.
const (
	maxEmbeds          = 10
	maxEmbedFields     = 25
	maxEmbedTitle      = 256
	maxEmbedDesc       = 4096
	maxEmbedFieldName  = 256
	maxEmbedFieldValue = 1024
	maxEmbedFooter     = 2048
	maxEmbedAuthor     = 256
	maxEmbedTotal      = 6000
	maxEmbedURL        = 2048
)

// Embed is a Discord embed a script asked for. Text is checked against Discord's limits.
type Embed struct {
	Title       string       `json:"title,omitempty"`
	Description string       `json:"description,omitempty"`
	URL         string       `json:"url,omitempty"`
	Color       int          `json:"color,omitempty"`
	Footer      string       `json:"footer,omitempty"`
	FooterIcon  string       `json:"footerIcon,omitempty"`
	Author      string       `json:"author,omitempty"`
	AuthorURL   string       `json:"authorUrl,omitempty"`
	AuthorIcon  string       `json:"authorIcon,omitempty"`
	Image       string       `json:"image,omitempty"`
	Thumbnail   string       `json:"thumbnail,omitempty"`
	Timestamp   string       `json:"timestamp,omitempty"`
	Fields      []EmbedField `json:"fields,omitempty"`
}

// EmbedField is one name/value pair in an embed.
type EmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

// message is what reply and dm send: text, embeds, or both.
type message struct {
	content string
	embeds  []Embed
}

var (
	messageKeys = []string{"content", "embed", "embeds"}
	embedKeys   = []string{"title", "description", "url", "color", "footer", "author", "image", "thumbnail", "timestamp", "fields"}
)

// readMessage turns the argument of reply or dm into a message. A string is the text.
// A table with content, embed, or embeds is a full message; any other table is one embed.
func readMessage(value lua.LValue, what string) (message, error) {
	if n, ok := value.(lua.LNumber); ok {
		value = lua.LString(n.String())
	}
	switch v := value.(type) {
	case lua.LString:
		text := string(v)
		if strings.TrimSpace(text) == "" {
			return message{}, fmt.Errorf("%s text is empty", what)
		}
		if utf8.RuneCountInString(text) > domain.MaxCustomResponse {
			return message{}, fmt.Errorf("%s must be 1500 characters or fewer", what)
		}
		return message{content: text}, nil
	case *lua.LTable:
		return readMessageTable(v, what)
	default:
		return message{}, fmt.Errorf("%s takes text or a table", what)
	}
}

func readMessageTable(t *lua.LTable, what string) (message, error) {
	if !hasAnyKey(t, messageKeys) {
		embed, err := readEmbed(t, "embed")
		if err != nil {
			return message{}, err
		}
		return message{embeds: []Embed{embed}}, nil
	}
	if err := onlyKeys(t, messageKeys, what); err != nil {
		return message{}, err
	}
	out := message{}
	if raw := t.RawGetString("content"); raw != lua.LNil {
		text, ok := raw.(lua.LString)
		if !ok {
			return message{}, fmt.Errorf("%s content must be text", what)
		}
		if utf8.RuneCountInString(string(text)) > domain.MaxCustomResponse {
			return message{}, fmt.Errorf("%s must be 1500 characters or fewer", what)
		}
		if strings.TrimSpace(string(text)) != "" {
			out.content = string(text)
		}
	}
	single, list := t.RawGetString("embed"), t.RawGetString("embeds")
	if single != lua.LNil && list != lua.LNil {
		return message{}, errors.New("use embed or embeds, not both")
	}
	if single != lua.LNil {
		table, ok := single.(*lua.LTable)
		if !ok {
			return message{}, errors.New("embed must be a table")
		}
		embed, err := readEmbed(table, "embed")
		if err != nil {
			return message{}, err
		}
		out.embeds = []Embed{embed}
	}
	if list != lua.LNil {
		table, ok := list.(*lua.LTable)
		if !ok {
			return message{}, errors.New("embeds must be a list of tables")
		}
		n := table.Len()
		if n == 0 {
			return message{}, errors.New("embeds is empty")
		}
		if n > maxEmbeds {
			return message{}, errors.New("a message can have at most 10 embeds")
		}
		for i := 1; i <= n; i++ {
			entry, ok := table.RawGetInt(i).(*lua.LTable)
			if !ok {
				return message{}, fmt.Errorf("embeds[%d] must be a table", i)
			}
			embed, err := readEmbed(entry, fmt.Sprintf("embeds[%d]", i))
			if err != nil {
				return message{}, err
			}
			out.embeds = append(out.embeds, embed)
		}
	}
	if out.content == "" && len(out.embeds) == 0 {
		return message{}, fmt.Errorf("%s is empty", what)
	}
	total := 0
	for _, embed := range out.embeds {
		total += embed.textLength()
	}
	if total > maxEmbedTotal {
		return message{}, errors.New("embeds can hold at most 6000 characters in all")
	}
	return out, nil
}

func readEmbed(t *lua.LTable, where string) (Embed, error) {
	if err := onlyKeys(t, embedKeys, where); err != nil {
		return Embed{}, err
	}
	var e Embed
	var err error
	if e.Title, err = optText(t, "title", where, maxEmbedTitle); err != nil {
		return Embed{}, err
	}
	if e.Description, err = optText(t, "description", where, maxEmbedDesc); err != nil {
		return Embed{}, err
	}
	if e.URL, err = optURL(t, "url", where); err != nil {
		return Embed{}, err
	}
	if e.Image, err = optURL(t, "image", where); err != nil {
		return Embed{}, err
	}
	if e.Thumbnail, err = optURL(t, "thumbnail", where); err != nil {
		return Embed{}, err
	}
	if e.Color, err = readColor(t.RawGetString("color"), where); err != nil {
		return Embed{}, err
	}
	if e.Footer, e.FooterIcon, err = readFooter(t.RawGetString("footer"), where); err != nil {
		return Embed{}, err
	}
	if e.Author, e.AuthorURL, e.AuthorIcon, err = readAuthor(t.RawGetString("author"), where); err != nil {
		return Embed{}, err
	}
	if e.Timestamp, err = readTimestamp(t.RawGetString("timestamp"), where); err != nil {
		return Embed{}, err
	}
	if e.Fields, err = readFields(t.RawGetString("fields"), where); err != nil {
		return Embed{}, err
	}
	if e.Title == "" && e.Description == "" && e.Image == "" && e.Thumbnail == "" &&
		e.Footer == "" && e.Author == "" && len(e.Fields) == 0 {
		return Embed{}, fmt.Errorf("%s needs a title, description, field, or image", where)
	}
	return e, nil
}

func (e Embed) textLength() int {
	n := utf8.RuneCountInString(e.Title) + utf8.RuneCountInString(e.Description) +
		utf8.RuneCountInString(e.Footer) + utf8.RuneCountInString(e.Author)
	for _, f := range e.Fields {
		n += utf8.RuneCountInString(f.Name) + utf8.RuneCountInString(f.Value)
	}
	return n
}

func hasAnyKey(t *lua.LTable, keys []string) bool {
	for _, key := range keys {
		if t.RawGetString(key) != lua.LNil {
			return true
		}
	}
	return false
}

// onlyKeys raises on a key the table should not have, so a typo such as "colour" is caught.
func onlyKeys(t *lua.LTable, allowed []string, where string) error {
	var unknown []string
	t.ForEach(func(key, _ lua.LValue) {
		name, ok := key.(lua.LString)
		if !ok {
			unknown = append(unknown, key.String())
			return
		}
		for _, a := range allowed {
			if string(name) == a {
				return
			}
		}
		unknown = append(unknown, string(name))
	})
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return fmt.Errorf("%s has an unknown key %q; use %s", where, unknown[0], strings.Join(allowed, ", "))
}

func optText(t *lua.LTable, key, where string, max int) (string, error) {
	return textValue(t.RawGetString(key), where+"."+key, max)
}

func textValue(raw lua.LValue, where string, max int) (string, error) {
	if raw == lua.LNil {
		return "", nil
	}
	var text string
	switch v := raw.(type) {
	case lua.LString:
		text = string(v)
	case lua.LNumber:
		text = v.String()
	default:
		return "", fmt.Errorf("%s must be text", where)
	}
	if utf8.RuneCountInString(text) > max {
		return "", fmt.Errorf("%s must be %d characters or fewer", where, max)
	}
	return strings.TrimSpace(text), nil
}

func optURL(t *lua.LTable, key, where string) (string, error) {
	return urlValue(t.RawGetString(key), where+"."+key)
}

func urlValue(raw lua.LValue, where string) (string, error) {
	if raw == lua.LNil {
		return "", nil
	}
	text, ok := raw.(lua.LString)
	if !ok {
		return "", fmt.Errorf("%s must be a link", where)
	}
	link := strings.TrimSpace(string(text))
	if link == "" {
		return "", nil
	}
	parsed, err := url.Parse(link)
	if err != nil || len(link) > maxEmbedURL || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", fmt.Errorf("%s must be an http or https link", where)
	}
	return link, nil
}

// readColor takes a number such as 0x5865F2 or text such as "#5865F2".
func readColor(raw lua.LValue, where string) (int, error) {
	if raw == lua.LNil {
		return 0, nil
	}
	bad := fmt.Errorf("%s.color must be a number or a hex color like \"#5865F2\"", where)
	var n int64
	switch v := raw.(type) {
	case lua.LNumber:
		f := float64(v)
		if f != float64(int64(f)) {
			return 0, bad
		}
		n = int64(f)
	case lua.LString:
		hex := strings.TrimPrefix(strings.TrimSpace(string(v)), "#")
		hex = strings.TrimPrefix(strings.TrimPrefix(hex, "0x"), "0X")
		if len(hex) != 6 {
			return 0, bad
		}
		parsed, err := strconv.ParseInt(hex, 16, 64)
		if err != nil {
			return 0, bad
		}
		n = parsed
	default:
		return 0, bad
	}
	if n < 0 || n > 0xFFFFFF {
		return 0, bad
	}
	return int(n), nil
}

// readFooter takes text, or a table with text and iconUrl.
func readFooter(raw lua.LValue, where string) (string, string, error) {
	where += ".footer"
	table, ok := raw.(*lua.LTable)
	if !ok {
		text, err := textValue(raw, where, maxEmbedFooter)
		return text, "", err
	}
	if err := onlyKeys(table, []string{"text", "iconUrl"}, where); err != nil {
		return "", "", err
	}
	text, err := optText(table, "text", where, maxEmbedFooter)
	if err != nil {
		return "", "", err
	}
	icon, err := optURL(table, "iconUrl", where)
	if err != nil {
		return "", "", err
	}
	if text == "" {
		return "", "", fmt.Errorf("%s.text is empty", where)
	}
	return text, icon, nil
}

// readAuthor takes a name, or a table with name, url, and iconUrl.
func readAuthor(raw lua.LValue, where string) (string, string, string, error) {
	where += ".author"
	table, ok := raw.(*lua.LTable)
	if !ok {
		name, err := textValue(raw, where, maxEmbedAuthor)
		return name, "", "", err
	}
	if err := onlyKeys(table, []string{"name", "url", "iconUrl"}, where); err != nil {
		return "", "", "", err
	}
	name, err := optText(table, "name", where, maxEmbedAuthor)
	if err != nil {
		return "", "", "", err
	}
	link, err := optURL(table, "url", where)
	if err != nil {
		return "", "", "", err
	}
	icon, err := optURL(table, "iconUrl", where)
	if err != nil {
		return "", "", "", err
	}
	if name == "" {
		return "", "", "", fmt.Errorf("%s.name is empty", where)
	}
	return name, link, icon, nil
}

// readTimestamp takes true for now, or an RFC 3339 time such as "2026-01-02T15:04:05Z".
func readTimestamp(raw lua.LValue, where string) (string, error) {
	switch v := raw.(type) {
	case *lua.LNilType:
		return "", nil
	case lua.LBool:
		if !bool(v) {
			return "", nil
		}
		return time.Now().UTC().Format(time.RFC3339), nil
	case lua.LString:
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(string(v)))
		if err != nil {
			return "", fmt.Errorf("%s.timestamp must be true or a time like \"2026-01-02T15:04:05Z\"", where)
		}
		return parsed.UTC().Format(time.RFC3339), nil
	default:
		return "", fmt.Errorf("%s.timestamp must be true or a time like \"2026-01-02T15:04:05Z\"", where)
	}
}

func readFields(raw lua.LValue, where string) ([]EmbedField, error) {
	if raw == lua.LNil {
		return nil, nil
	}
	table, ok := raw.(*lua.LTable)
	if !ok {
		return nil, fmt.Errorf("%s.fields must be a list of tables", where)
	}
	n := table.Len()
	if n > maxEmbedFields {
		return nil, fmt.Errorf("%s can have at most 25 fields", where)
	}
	out := make([]EmbedField, 0, n)
	for i := 1; i <= n; i++ {
		at := fmt.Sprintf("%s.fields[%d]", where, i)
		entry, ok := table.RawGetInt(i).(*lua.LTable)
		if !ok {
			return nil, fmt.Errorf("%s must be a table", at)
		}
		if err := onlyKeys(entry, []string{"name", "value", "inline"}, at); err != nil {
			return nil, err
		}
		name, err := optText(entry, "name", at, maxEmbedFieldName)
		if err != nil {
			return nil, err
		}
		value, err := optText(entry, "value", at, maxEmbedFieldValue)
		if err != nil {
			return nil, err
		}
		if name == "" || value == "" {
			return nil, fmt.Errorf("%s needs a name and a value", at)
		}
		out = append(out, EmbedField{Name: name, Value: value, Inline: lua.LVAsBool(entry.RawGetString("inline"))})
	}
	return out, nil
}
