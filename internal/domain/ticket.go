package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxTicketSubject        = 100
	MaxTicketBody           = 1000
	MaxTicketReason         = 200
	MaxTicketTitle          = 80
	MaxTicketPanel          = 800
	MaxTicketChannels       = 8
	MaxTicketChannelName    = 80
	MaxTicketChannelPurpose = 200
	MaxDiscordContent       = 2000
	MaxDiscordEmbed         = 4096

	TicketOpen    = "open"
	TicketClosed  = "closed"
	TicketDeleted = "deleted"

	// TicketDeleteSeconds is how long a closed ticket channel stays before it is removed.
	TicketDeleteSeconds = 10

	DefaultTicketTitle = "Support"
	DefaultTicketBody  = "Open a ticket and a private channel is created for you and the support team."
)

var ticketBroadcast = regexp.MustCompile(`(?i)@(everyone|here)`)

// CleanTicketField trims text, drops control characters, and blocks server-wide pings.
// singleLine collapses line breaks. emptyMsg is the error when the result is blank.
func CleanTicketField(text string, max int, emptyMsg string, singleLine bool) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	var b strings.Builder
	for _, r := range text {
		switch r {
		case '\n', '\t':
			b.WriteRune(r)
		case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
			continue
		default:
			if unicode.IsControl(r) {
				continue
			}
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if singleLine {
		out = strings.Join(strings.Fields(strings.ReplaceAll(out, "\n", " ")), " ")
	}
	out = ticketBroadcast.ReplaceAllString(out, "@ $1")
	if out == "" {
		if emptyMsg == "" {
			return "", nil
		}
		return "", fmt.Errorf("%s", emptyMsg)
	}
	if utf8.RuneCountInString(out) > max {
		return "", fmt.Errorf("keep this to %d characters", max)
	}
	return out, nil
}

// PrepareTicketPanel fills the panel title and message, and checks their length.
func PrepareTicketPanel(title, body string) (string, string, error) {
	title, err := CleanTicketField(title, MaxTicketTitle, "", true)
	if err != nil {
		return "", "", fmt.Errorf("the panel title is too long. Keep it to %d characters", MaxTicketTitle)
	}
	body, err = CleanTicketField(body, MaxTicketPanel, "", false)
	if err != nil {
		return "", "", fmt.Errorf("the panel message is too long. Keep it to %d characters", MaxTicketPanel)
	}
	if title == "" {
		title = DefaultTicketTitle
	}
	if body == "" {
		body = DefaultTicketBody
	}
	return title, body, nil
}

// TicketLane is one named way to ask for help.
type TicketLane struct {
	ID            int64
	Name          string
	Purpose       string
	Enabled       bool
	CategoryID    string
	SupportRoleID string
	LogChannelID  string
}

// PrepareTicketLanes checks every lane and returns the cleaned list in the same order.
func PrepareTicketLanes(panelID string, lanes []TicketLane) ([]TicketLane, error) {
	if len(lanes) > MaxTicketChannels {
		return nil, fmt.Errorf("A server can have 8 ticket channels.")
	}
	if !OptionalSnowflake(panelID) {
		return nil, fmt.Errorf("the panel channel is not a valid id")
	}
	seen := map[string]struct{}{}
	out := make([]TicketLane, 0, len(lanes))
	for _, lane := range lanes {
		name, err := CleanTicketField(lane.Name, MaxTicketChannelName, "Name the ticket channel.", true)
		if err != nil {
			return nil, err
		}
		purpose, err := CleanTicketField(lane.Purpose, MaxTicketChannelPurpose, "Say what this ticket channel is for.", false)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			return nil, fmt.Errorf("Ticket channel names have to be different.")
		}
		seen[key] = struct{}{}
		if !OptionalSnowflake(lane.CategoryID) {
			return nil, fmt.Errorf("the category is not a valid id")
		}
		if !OptionalSnowflake(lane.SupportRoleID) {
			return nil, fmt.Errorf("the support role is not a valid id")
		}
		if !OptionalSnowflake(lane.LogChannelID) {
			return nil, fmt.Errorf("the transcript channel is not a valid id")
		}
		if panelID != "" && lane.LogChannelID == panelID {
			return nil, fmt.Errorf("use a different channel for the panel and the transcripts")
		}
		lane.Name = name
		lane.Purpose = purpose
		out = append(out, lane)
	}
	return out, nil
}

// LaneReady reports whether members can open this lane.
func LaneReady(lane TicketLane) bool {
	return lane.Enabled && ValidSnowflake(lane.CategoryID) && ValidSnowflake(lane.SupportRoleID)
}

// ReadyLanes keeps lanes a member can open, in the saved order.
func ReadyLanes(lanes []TicketLane) []TicketLane {
	out := make([]TicketLane, 0, len(lanes))
	for _, lane := range lanes {
		if LaneReady(lane) {
			out = append(out, lane)
		}
	}
	return out
}

// TicketOpenReady reports whether a member can open one lane.
// The panel channel is not required. The button already lives in a channel.
func TicketOpenReady(categoryID, supportRoleID string) error {
	if !ValidSnowflake(categoryID) {
		return fmt.Errorf("Choose a category for ticket channels.")
	}
	if !ValidSnowflake(supportRoleID) {
		return fmt.Errorf("Choose the support role.")
	}
	return nil
}

// TicketPanelReady reports whether the panel can be posted.
func TicketPanelReady(panelID string, lanes []TicketLane) error {
	if !ValidSnowflake(panelID) {
		return fmt.Errorf("Choose a panel channel.")
	}
	if len(ReadyLanes(lanes)) == 0 {
		return fmt.Errorf("Turn on a ticket channel with a category and a support role.")
	}
	return nil
}

// PanelView is the text posted for the support panel.
type PanelView struct {
	Text  string
	Embed bool
}

// TicketPanelView builds the panel text. A long list uses an embed description.
func TicketPanelView(title, body string, ready []TicketLane) (PanelView, error) {
	title, body, err := PrepareTicketPanel(title, body)
	if err != nil {
		return PanelView{}, err
	}
	text := TicketPanelText(title, body)
	if len(ready) != 1 || ready[0].Purpose != body {
		var b strings.Builder
		b.WriteString(text)
		for _, lane := range ready {
			fmt.Fprintf(&b, "\n\n**%s**\n%s", lane.Name, lane.Purpose)
		}
		text = b.String()
	}
	switch n := utf8.RuneCountInString(text); {
	case n <= MaxDiscordContent:
		return PanelView{Text: text}, nil
	case n <= MaxDiscordEmbed:
		return PanelView{Text: text, Embed: true}, nil
	default:
		return PanelView{}, fmt.Errorf("The panel is too long. Shorten the message or a ticket channel purpose.")
	}
}

// PanelButton is one choice on the support panel.
type PanelButton struct {
	Label    string
	CustomID string
}

// TicketPanelButtons is one Open a ticket button, or one button per ready lane.
func TicketPanelButtons(ready []TicketLane) []PanelButton {
	if len(ready) == 1 {
		return []PanelButton{{Label: "Open a ticket", CustomID: TicketCustomID("open", ready[0].ID)}}
	}
	out := make([]PanelButton, 0, len(ready))
	for _, lane := range ready {
		out = append(out, PanelButton{Label: lane.Name, CustomID: TicketCustomID("open", lane.ID)})
	}
	return out
}

// SelectPurpose shortens a purpose so it fits a choice description.
func SelectPurpose(purpose string) string {
	purpose = strings.Join(strings.Fields(purpose), " ")
	const max = 100
	runes := []rune(purpose)
	if len(runes) <= max {
		return purpose
	}
	return string(runes[:max-3]) + "..."
}

// BlocksOpen reports whether an existing open ticket already uses this lane.
func BlocksOpen(existingLaneID, requestedLaneID int64) bool {
	return requestedLaneID > 0 && existingLaneID == requestedLaneID
}

// TicketPanelText is the message posted above the Open a ticket button.
func TicketPanelText(title, body string) string {
	if strings.TrimSpace(title) == "" {
		title = DefaultTicketTitle
	}
	if strings.TrimSpace(body) == "" {
		body = DefaultTicketBody
	}
	return "**" + title + "**\n" + body
}

// TicketView is the state shown in the ticket channel.
type TicketView struct {
	Number         int
	OpenerID       string
	SupportRoleID  string
	ChannelName    string
	ChannelPurpose string
	Subject        string
	Body           string
	Status         string
	ClaimerID      string
	ClosedByName   string
	CloseReason    string
}

// TicketChannelText is the control message in the ticket channel.
func TicketChannelText(v TicketView) string {
	var b strings.Builder
	if v.Status == TicketClosed {
		fmt.Fprintf(&b, "Ticket %d is closed.\n", v.Number)
		name := strings.TrimSpace(v.ClosedByName)
		if name == "" {
			name = "someone"
		}
		fmt.Fprintf(&b, "Closed by %s.\n", name)
		reason := strings.TrimSpace(v.CloseReason)
		if reason == "" {
			reason = "No reason given."
		}
		fmt.Fprintf(&b, "Reason: %s\n\n", reason)
		fmt.Fprintf(&b, "The transcript is saved. This channel will be deleted in %d seconds. Reopen before then puts the ticket back.\n\n", TicketDeleteSeconds)
	} else {
		fmt.Fprintf(&b, "Ticket %d is open.\n", v.Number)
		if v.OpenerID != "" {
			fmt.Fprintf(&b, "<@%s> asked for help. ", v.OpenerID)
		}
		if v.SupportRoleID != "" {
			fmt.Fprintf(&b, "<@&%s> can claim it, then close it with a reason.\n\n", v.SupportRoleID)
		} else {
			b.WriteString("\n\n")
		}
	}
	if v.ChannelName != "" || v.ChannelPurpose != "" {
		if v.ChannelName != "" {
			fmt.Fprintf(&b, "**%s**\n", v.ChannelName)
		}
		if v.ChannelPurpose != "" {
			fmt.Fprintf(&b, "%s\n", v.ChannelPurpose)
		}
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "**%s**\n%s", v.Subject, v.Body)
	if v.Status != TicketClosed {
		b.WriteString("\n\n")
		if v.ClaimerID != "" {
			fmt.Fprintf(&b, "Claimed by <@%s>.", v.ClaimerID)
		} else {
			b.WriteString("Nobody has claimed this ticket.")
		}
	}
	return b.String()
}

// TicketTranscript is the saved copy of a closed ticket.
type TicketTranscript struct {
	Number         int
	ChannelName    string
	ChannelPurpose string
	OpenerName     string
	Subject        string
	Body           string
	ClosedBy       string
	Reason         string
	Note           string
	Lines          []string
}

// FormatTicketTranscript builds the text file posted to the transcript channel.
func FormatTicketTranscript(item TicketTranscript) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Ticket %d\n", item.Number)
	if strings.TrimSpace(item.ChannelName) != "" {
		fmt.Fprintf(&b, "Channel: %s\n", item.ChannelName)
	}
	if strings.TrimSpace(item.ChannelPurpose) != "" {
		fmt.Fprintf(&b, "Purpose: %s\n", item.ChannelPurpose)
	}
	fmt.Fprintf(&b, "Opened by %s\n", item.OpenerName)
	fmt.Fprintf(&b, "Subject: %s\n", item.Subject)
	fmt.Fprintf(&b, "Request: %s\n", item.Body)
	if strings.TrimSpace(item.ClosedBy) != "" {
		fmt.Fprintf(&b, "Closed by %s\n", item.ClosedBy)
	}
	if strings.TrimSpace(item.Reason) != "" {
		fmt.Fprintf(&b, "Reason: %s\n", item.Reason)
	}
	if strings.TrimSpace(item.Note) != "" {
		fmt.Fprintf(&b, "%s\n", item.Note)
	}
	b.WriteString("\n")
	if len(item.Lines) == 0 {
		b.WriteString("No messages were copied.\n")
		return b.String()
	}
	for _, line := range item.Lines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// TicketCustomID is a button or form id for one ticket action.
func TicketCustomID(action string, id int64) string {
	if id <= 0 {
		return "sb:ticket:" + action
	}
	return fmt.Sprintf("sb:ticket:%s:%d", action, id)
}

// ParseTicketAction reads a ticket button or form id.
func ParseTicketAction(customID string) (action string, id int64, ok bool) {
	const prefix = "sb:ticket:"
	if !strings.HasPrefix(customID, prefix) {
		return "", 0, false
	}
	rest := customID[len(prefix):]
	action, raw, found := strings.Cut(rest, ":")
	switch action {
	case "open", "form", "pick":
		if !found {
			return action, 0, true
		}
		if strings.Contains(raw, ":") {
			return "", 0, false
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return "", 0, false
		}
		return action, n, true
	case "claim", "release", "close", "close-form", "reopen", "delete", "delete-form":
		if !found || strings.Contains(raw, ":") {
			return "", 0, false
		}
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return "", 0, false
		}
		return action, n, true
	default:
		return "", 0, false
	}
}

// TicketNumberMatches reports whether typed text is the ticket number.
// Accepts 12, #12, and ticket 12.
func TicketNumberMatches(typed string, number int) bool {
	if number <= 0 {
		return false
	}
	typed = strings.ToLower(strings.TrimSpace(typed))
	typed = strings.TrimPrefix(typed, "#")
	typed = strings.TrimSpace(typed)
	typed = strings.TrimPrefix(typed, "ticket")
	typed = strings.Trim(typed, "-# ")
	return typed == strconv.Itoa(number)
}
