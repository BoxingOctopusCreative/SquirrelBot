package domain

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	MaxReactionRoles     = 20
	MaxReactionSets      = 50
	MaxReactionGateRoles = 50
	MaxReactionBody      = 1500
	MaxReactionTitle     = 256
	MaxEmbedColor        = 0xFFFFFF

	DefaultReactionBody = "Click a reaction to get the role. Remove the reaction to drop it."
)

// ReactionBinding is one emoji on a reaction-role message.
type ReactionBinding struct {
	Emoji  string
	RoleID string
}

// ReactionLine is one emoji and the role name shown in the roles channel.
type ReactionLine struct {
	Emoji    string
	RoleName string
}

// ReactionPanel is the message SquirrelBot posts for one role set.
// When Embed is true, Text is the embed description.
type ReactionPanel struct {
	Text  string
	Title string
	Color int
	Embed bool
}

// ApplyReaction returns the role for an emoji.
// grant is true when the member added the reaction.
// ok is false when the emoji is not bound.
func ApplyReaction(bindings []ReactionBinding, emoji string, added bool) (roleID string, grant bool, ok bool) {
	for _, binding := range bindings {
		if binding.Emoji == emoji {
			return binding.RoleID, added, true
		}
	}
	return "", false, false
}

// MayPickUp reports whether a member with these roles can take a role from the set.
// A blocked role wins over an allowed one. An empty allow list allows everyone.
func MayPickUp(memberRoles, allow, block []string) bool {
	for _, id := range block {
		if ContainsID(memberRoles, id) {
			return false
		}
	}
	if len(allow) == 0 {
		return true
	}
	for _, id := range allow {
		if ContainsID(memberRoles, id) {
			return true
		}
	}
	return false
}

// CleanReactionSet checks the text an admin wrote for a role set.
func CleanReactionSet(body, title string, color int) (string, string, error) {
	body, err := CleanTicketField(body, MaxReactionBody, "", false)
	if err != nil {
		return "", "", errors.New("Keep the message to 1500 characters.")
	}
	title, err = CleanTicketField(title, MaxReactionTitle, "", true)
	if err != nil {
		return "", "", errors.New("Keep the embed title to 256 characters.")
	}
	if color < 0 || color > MaxEmbedColor {
		return "", "", errors.New("Pick an embed color.")
	}
	return body, title, nil
}

// ReactionPanelView builds the message for a role set: the admin's text, then one line per emoji.
func ReactionPanelView(body, title string, color int, embed bool, lines []ReactionLine) ReactionPanel {
	var b strings.Builder
	if strings.TrimSpace(body) == "" {
		body = DefaultReactionBody
	}
	b.WriteString(body)
	if len(lines) > 0 {
		b.WriteString("\n")
	}
	for _, line := range lines {
		name := strings.TrimSpace(strings.ReplaceAll(line.RoleName, "\n", " "))
		name = strings.ReplaceAll(name, "@", "@\u200b")
		if name == "" {
			name = "role"
		}
		b.WriteString("\n")
		b.WriteString(DisplayEmoji(line.Emoji))
		b.WriteString(" ")
		b.WriteString(name)
	}
	limit := MaxDiscordContent
	if embed {
		limit = MaxDiscordEmbed
	}
	text := b.String()
	if utf8.RuneCountInString(text) > limit {
		text = string([]rune(text)[:limit])
	}
	if !embed {
		return ReactionPanel{Text: text}
	}
	return ReactionPanel{Text: text, Title: title, Color: color, Embed: true}
}

// DisplayEmoji turns a stored custom emoji (name:id) into Discord message text.
func DisplayEmoji(emoji string) string {
	name, id, ok := strings.Cut(emoji, ":")
	if !ok || name == "" || id == "" {
		return emoji
	}
	return "<:" + name + ":" + id + ">"
}
