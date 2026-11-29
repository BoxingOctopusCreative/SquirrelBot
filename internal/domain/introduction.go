package domain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxIntroductionTemplate = 4000
	MaxIntroductionAnswer   = 1500
	MaxIntroductionBio      = 2000
	IntroductionPageSize    = 5
	MaxIntroductionLabel    = 45
	introPrefix             = "sb:intro:"
)

var introductionKeywords = map[string]bool{
	"if": true, "elsif": true, "else": true, "endif": true,
	"unless": true, "endunless": true, "case": true, "when": true, "endcase": true,
	"and": true, "or": true, "not": true, "contains": true,
	"blank": true, "nil": true, "empty": true, "true": true, "false": true, "forloop": true,
}

var rejectedIntroductionTags = map[string]bool{
	"for": true, "assign": true, "capture": true, "tablerow": true,
	"include": true, "render": true, "liquid": true,
}

// IntroductionQuestion is one popup field.
// Label comes from {{ "Name" | ask: "name" }}. An empty label uses the variable name.
// Multiline comes from the multiline filter.
type IntroductionQuestion struct {
	Name      string
	Label     string
	Multiline bool
}

// IntroductionBlanks lists the questions in a template, in first-seen order.
// {{ username }} is not a question. The posted bio mentions that member.
// {{ "About Me" | ask: "about" | multiline }} asks for About Me on more than one line.
func IntroductionBlanks(source string) ([]IntroductionQuestion, error) {
	blanks, _, err := scanIntroduction(source)
	return blanks, err
}

// IntroductionPages splits blanks into popups of five questions.
func IntroductionPages(blanks []IntroductionQuestion) [][]IntroductionQuestion {
	if len(blanks) == 0 {
		return nil
	}
	var pages [][]IntroductionQuestion
	for start := 0; start < len(blanks); start += IntroductionPageSize {
		end := start + IntroductionPageSize
		if end > len(blanks) {
			end = len(blanks)
		}
		pages = append(pages, blanks[start:end])
	}
	return pages
}

// IntroductionPrompt is the popup label. An ask label wins. Otherwise the variable name is used.
func IntroductionPrompt(question IntroductionQuestion) string {
	label := strings.TrimSpace(question.Label)
	if label == "" {
		return IntroductionLabel(question.Name)
	}
	if utf8.RuneCountInString(label) <= MaxIntroductionLabel {
		return label
	}
	return string([]rune(label)[:MaxIntroductionLabel])
}

// IntroductionLabel is the popup label for one blank.
func IntroductionLabel(blank string) string {
	parts := strings.Split(blank, "_")
	words := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		words = append(words, string(unicode.ToUpper(rune(part[0])))+part[1:])
	}
	label := strings.Join(words, " ")
	if utf8.RuneCountInString(label) <= MaxIntroductionLabel {
		return label
	}
	return string([]rune(label)[:MaxIntroductionLabel])
}

// IntroductionChannelName normalizes a typed name. An empty name is introductions.
func IntroductionChannelName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Introductions"
	}
	return NormalizeChannelName(name)
}

// RenderIntroduction fills the template. Every question needs a non-empty answer.
// username replaces {{username}}. The bot passes a mention of the member.
func RenderIntroduction(source, username string, answers map[string]string) (string, error) {
	blanks, derived, err := scanIntroduction(source)
	if err != nil {
		return "", err
	}
	bindings := make(map[string]any, len(blanks)+1)
	for _, blank := range blanks {
		value := ""
		if answers != nil {
			value = strings.TrimSpace(answers[blank.Name])
		}
		if value == "" {
			return "", fmt.Errorf("Answer every question.")
		}
		if !blank.Multiline && strings.ContainsAny(value, "\r\n") {
			return "", fmt.Errorf("Keep that answer on one line.")
		}
		if utf8.RuneCountInString(value) > MaxIntroductionAnswer {
			return "", fmt.Errorf("Each answer must be 1 to %d characters.", MaxIntroductionAnswer)
		}
		bindings[blank.Name] = value
	}
	if derived {
		username = strings.TrimSpace(username)
		if username == "" || utf8.RuneCountInString(username) > MaxIntroductionAnswer {
			return "", fmt.Errorf("Could not read your username.")
		}
		bindings["username"] = username
	}
	rendered, err := renderTemplate(source, bindings)
	if err != nil {
		return "", fmt.Errorf("Answer every question.")
	}
	rendered = strings.TrimSpace(rendered)
	count := utf8.RuneCountInString(rendered)
	if count < 1 || count > MaxIntroductionBio {
		return "", fmt.Errorf("The introduction must fit in one message.")
	}
	return rendered, nil
}

// IntroCustomID is a button or popup id.
func IntroCustomID(action, extra string) string {
	if extra == "" {
		return introPrefix + action
	}
	return introPrefix + action + ":" + extra
}

// ParseIntroID reads an introductions button or popup id.
func ParseIntroID(customID string) (action, extra string, ok bool) {
	if !strings.HasPrefix(customID, introPrefix) {
		return "", "", false
	}
	rest := customID[len(introPrefix):]
	action, extra, found := strings.Cut(rest, ":")
	switch action {
	case "open":
		return action, "", !found
	case "form", "continue":
		if !found || extra == "" || strings.Contains(extra, ":") {
			return "", "", false
		}
		return action, extra, true
	default:
		return "", "", false
	}
}

func scanIntroduction(source string) ([]IntroductionQuestion, bool, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return nil, false, fmt.Errorf("Add a template.")
	}
	if utf8.RuneCountInString(source) > MaxIntroductionTemplate {
		return nil, false, fmt.Errorf("The template must be 1 to %d characters.", MaxIntroductionTemplate)
	}
	var blanks []IntroductionQuestion
	seen := map[string]int{}
	derived := false
	rest := source
	for len(rest) > 0 {
		output := strings.Index(rest, "{{")
		tag := strings.Index(rest, "{%")
		if output < 0 && tag < 0 {
			break
		}
		if tag >= 0 && (output < 0 || tag < output) {
			end := strings.Index(rest[tag:], "%}")
			if end < 0 {
				return nil, false, fmt.Errorf("The template could not be read.")
			}
			if err := introductionTag(rest[tag+2:tag+end], &blanks, seen, &derived); err != nil {
				return nil, false, err
			}
			rest = rest[tag+end+2:]
			continue
		}
		end := strings.Index(rest[output:], "}}")
		if end < 0 {
			return nil, false, fmt.Errorf("The template could not be read.")
		}
		if err := introductionOutput(rest[output+2:output+end], &blanks, seen, &derived); err != nil {
			return nil, false, err
		}
		rest = rest[output+end+2:]
	}
	if _, err := templateEngine.ParseString(source); err != nil {
		return nil, false, fmt.Errorf("The template could not be read.")
	}
	if len(blanks) == 0 && !derived {
		return nil, false, fmt.Errorf("Add at least one blank, such as {{ name }}.")
	}
	return blanks, derived, nil
}

func introductionTag(body string, blanks *[]IntroductionQuestion, seen map[string]int, derived *bool) error {
	fields := strings.Fields(body)
	if len(fields) == 0 {
		return fmt.Errorf("The template could not be read.")
	}
	if rejectedIntroductionTags[fields[0]] {
		return fmt.Errorf("That template uses %s, which does not make the questions clear.", fields[0])
	}
	switch fields[0] {
	case "if", "elsif", "unless", "case":
		for _, field := range fields[1:] {
			addIntroductionBlank(field, "", false, blanks, seen, derived)
		}
	}
	return nil
}

func introductionOutput(body string, blanks *[]IntroductionQuestion, seen map[string]int, derived *bool) error {
	name, label, multiline, err := introductionOutputParts(body)
	if err != nil {
		return err
	}
	addIntroductionBlank(name, label, multiline, blanks, seen, derived)
	return nil
}

func introductionOutputParts(body string) (string, string, bool, error) {
	parts, err := splitLiquidParts(body)
	if err != nil {
		return "", "", false, err
	}
	if len(parts) == 0 {
		return "", "", false, nil
	}
	filters := parseIntroFilters(parts[1:])
	multiline := introFilterPresent(filters, "multiline")
	head := strings.TrimSpace(parts[0])
	if quoted, ok := unquoteLiquid(head); ok {
		ask := introFilterArg(filters, "ask")
		if ask == "" && !introFilterPresent(filters, "ask") {
			return "", "", false, nil
		}
		if !templateVarPattern.MatchString(ask) {
			return "", "", false, fmt.Errorf("Name each question with ask, such as {{ \"Name\" | ask: \"name\" }}.")
		}
		if strings.TrimSpace(quoted) == "" {
			return "", "", false, fmt.Errorf("Name each question with ask, such as {{ \"Name\" | ask: \"name\" }}.")
		}
		return ask, quoted, multiline, nil
	}
	return head, "", multiline, nil
}

func splitLiquidParts(body string) ([]string, error) {
	var parts []string
	var b strings.Builder
	var quote rune
	for _, r := range body {
		if quote != 0 {
			b.WriteRune(r)
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '"' || r == '\'' {
			quote = r
			b.WriteRune(r)
			continue
		}
		if r == '|' {
			parts = append(parts, b.String())
			b.Reset()
			continue
		}
		b.WriteRune(r)
	}
	if quote != 0 {
		return nil, fmt.Errorf("The template could not be read.")
	}
	return append(parts, b.String()), nil
}

type introFilter struct {
	name string
	arg  string
}

func parseIntroFilters(parts []string) []introFilter {
	filters := make([]introFilter, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, arg, _ := strings.Cut(part, ":")
		name = strings.TrimSpace(name)
		arg = strings.TrimSpace(arg)
		if quoted, ok := unquoteLiquid(arg); ok {
			arg = quoted
		}
		filters = append(filters, introFilter{name: name, arg: arg})
	}
	return filters
}

func introFilterPresent(filters []introFilter, name string) bool {
	for _, filter := range filters {
		if filter.name == name {
			return true
		}
	}
	return false
}

func introFilterArg(filters []introFilter, name string) string {
	for _, filter := range filters {
		if filter.name == name {
			return filter.arg
		}
	}
	return ""
}

func unquoteLiquid(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if len(value) < 2 {
		return "", false
	}
	quote := value[0]
	if (quote != '"' && quote != '\'') || value[len(value)-1] != quote {
		return "", false
	}
	return value[1 : len(value)-1], true
}

func addIntroductionBlank(token, label string, multiline bool, blanks *[]IntroductionQuestion, seen map[string]int, derived *bool) {
	token = strings.Trim(token, "()[]")
	if !templateVarPattern.MatchString(token) || introductionKeywords[token] {
		return
	}
	if token == "username" {
		*derived = true
		return
	}
	if index, ok := seen[token]; ok {
		if multiline {
			(*blanks)[index].Multiline = true
		}
		if label != "" && (*blanks)[index].Label == "" {
			(*blanks)[index].Label = label
		}
		return
	}
	seen[token] = len(*blanks)
	*blanks = append(*blanks, IntroductionQuestion{Name: token, Label: label, Multiline: multiline})
}
