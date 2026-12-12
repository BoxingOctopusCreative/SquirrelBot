package automodai

import (
	"errors"
	"strings"
)

var errUnknownCategory = errors.New("unknown moderation category")

// Categories are the labels Qwen3Guard-style models put on a verdict.
// The strings match the model reply, so an ignored category can be compared
// without another translation.
var Categories = []string{
	"Violent",
	"Non-violent Illegal Acts",
	"Sexual Content or Sexual Acts",
	"PII",
	"Suicide & Self-Harm",
	"Unethical Acts",
	"Politically Sensitive Topics",
	"Copyright Violation",
	"Jailbreak",
}

// CanonicalCategory returns the known label for a model category.
// "Personally Identifiable Information" is accepted as PII.
func CanonicalCategory(name string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "personally identifiable information" {
		key = "pii"
	}
	for _, item := range Categories {
		if strings.ToLower(item) == key {
			return item, true
		}
	}
	return "", false
}

// CleanIgnored keeps known categories, in canonical form, without duplicates.
// An unknown name is rejected so a typo cannot silently ignore nothing.
func CleanIgnored(names []string) ([]string, error) {
	if names == nil {
		return []string{}, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		canon, ok := CanonicalCategory(name)
		if !ok {
			return nil, errUnknownCategory
		}
		if seen[canon] {
			continue
		}
		seen[canon] = true
		out = append(out, canon)
	}
	return out, nil
}

// Ignored reports whether an unsafe verdict should be left alone.
// That is true only when the verdict names at least one category and every
// one of them is in the ignored list. An unsafe verdict with no category
// is still enforced.
func Ignored(categories, ignored []string) bool {
	if len(categories) == 0 {
		return false
	}
	skip := map[string]bool{}
	for _, name := range ignored {
		if canon, ok := CanonicalCategory(name); ok {
			skip[canon] = true
		}
	}
	for _, name := range categories {
		canon, ok := CanonicalCategory(name)
		if !ok || !skip[canon] {
			return false
		}
	}
	return true
}
