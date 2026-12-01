package domain

import (
	"strings"
	"testing"
)

func TestCleanTicketField(t *testing.T) {
	got, err := CleanTicketField("  hello \n there  ", 20, "write something", false)
	if err != nil || got != "hello \n there" {
		t.Fatalf("clean %q %v", got, err)
	}
	got, err = CleanTicketField("hello\neveryone", 20, "write something", true)
	if err != nil || got != "hello everyone" {
		t.Fatalf("single line %q %v", got, err)
	}
	if _, err := CleanTicketField("   ", 20, "write a subject", true); err == nil {
		t.Fatal("blank should fail")
	}
	if _, err := CleanTicketField("too long", 3, "write a subject", true); err == nil {
		t.Fatal("long text should fail")
	}
	got, err = CleanTicketField("ping @everyone", 40, "", true)
	if err != nil || got != "ping @ everyone" {
		t.Fatalf("ping %q %v", got, err)
	}
}

func TestPrepareTicketPanel(t *testing.T) {
	title, body, err := PrepareTicketPanel("", "")
	if err != nil || title != DefaultTicketTitle || body != DefaultTicketBody {
		t.Fatalf("defaults %q %q %v", title, body, err)
	}
	if _, _, err := PrepareTicketPanel(strings.Repeat("a", MaxTicketTitle+1), "ok"); err == nil {
		t.Fatal("long title should fail")
	}
}

func TestPrepareTicketLanes(t *testing.T) {
	panel := "777777777777777771"
	category := "777777777777777773"
	role := "888888888888888882"
	logID := "777777777777777772"
	lanes, err := PrepareTicketLanes(panel, []TicketLane{
		{Name: " Account help ", Purpose: "Billing", Enabled: true, CategoryID: category, SupportRoleID: role, LogChannelID: logID},
		{Name: "Report a member", Purpose: "Harassment", Enabled: false},
	})
	if err != nil || lanes[0].Name != "Account help" || !LaneReady(lanes[0]) || LaneReady(lanes[1]) {
		t.Fatalf("lanes %+v %v", lanes, err)
	}
	if _, err := PrepareTicketLanes(panel, []TicketLane{{Name: "", Purpose: "Billing"}}); err == nil || err.Error() != "Name the ticket channel." {
		t.Fatalf("blank name %v", err)
	}
	if _, err := PrepareTicketLanes(panel, []TicketLane{
		{Name: "Account help", Purpose: "Billing"},
		{Name: "account help", Purpose: "Other"},
	}); err == nil || err.Error() != "Ticket channel names have to be different." {
		t.Fatalf("duplicate %v", err)
	}
	tooMany := make([]TicketLane, MaxTicketChannels+1)
	for i := range tooMany {
		tooMany[i] = TicketLane{Name: strings.Repeat("a", i+1), Purpose: "Help"}
	}
	if _, err := PrepareTicketLanes(panel, tooMany); err == nil || err.Error() != "A server can have 8 ticket channels." {
		t.Fatalf("count %v", err)
	}
	if _, err := PrepareTicketLanes(panel, []TicketLane{{Name: "Account help", Purpose: "Billing", LogChannelID: panel}}); err == nil {
		t.Fatal("panel and transcript should differ")
	}
}

func TestTicketPanelReady(t *testing.T) {
	category := "777777777777777773"
	role := "888888888888888882"
	if err := TicketPanelReady("", []TicketLane{{Name: "Account help", Purpose: "Billing", Enabled: true, CategoryID: category, SupportRoleID: role}}); err == nil {
		t.Fatal("missing panel")
	}
	if err := TicketPanelReady("777777777777777771", nil); err == nil {
		t.Fatal("no ready lane")
	}
	if err := TicketOpenReady("", role); err == nil {
		t.Fatal("missing category")
	}
}

func TestTicketPanelView(t *testing.T) {
	body := DefaultTicketBody
	one, err := TicketPanelView(DefaultTicketTitle, body, []TicketLane{{Name: "Support", Purpose: body, Enabled: true}})
	if err != nil || one.Embed || one.Text != TicketPanelText(DefaultTicketTitle, body) {
		t.Fatalf("single %q %v", one.Text, err)
	}
	two, err := TicketPanelView("Help", "Tell us what you need.", []TicketLane{
		{Name: "Account help", Purpose: "Billing, login, and purchases"},
		{Name: "Report a member", Purpose: "Harassment, spam, and rule breaks"},
	})
	if err != nil || two.Embed || !hasAll(two.Text, "Account help", "Billing, login, and purchases", "Report a member") {
		t.Fatalf("two %q %v", two.Text, err)
	}
	ready := make([]TicketLane, MaxTicketChannels)
	for i := range ready {
		ready[i] = TicketLane{Name: strings.Repeat("n", MaxTicketChannelName), Purpose: strings.Repeat("p", MaxTicketChannelPurpose)}
	}
	full, err := TicketPanelView(strings.Repeat("t", MaxTicketTitle), strings.Repeat("b", MaxTicketPanel), ready)
	if err != nil || !full.Embed || len([]rune(full.Text)) > MaxDiscordEmbed {
		t.Fatalf("full embed %d %v", len([]rune(full.Text)), err)
	}
	buttons := TicketPanelButtons(ready[:1])
	if len(buttons) != 1 || buttons[0].Label != "Open a ticket" {
		t.Fatalf("one button %+v", buttons)
	}
	buttons = TicketPanelButtons([]TicketLane{{ID: 4, Name: "Account help"}, {ID: 5, Name: "Report a member"}})
	if len(buttons) != 2 || buttons[0].Label != "Account help" || buttons[1].CustomID != TicketCustomID("open", 5) {
		t.Fatalf("two buttons %+v", buttons)
	}
	if !BlocksOpen(4, 4) || BlocksOpen(4, 5) || BlocksOpen(0, 4) {
		t.Fatal("open slot")
	}
}

func TestTicketChannelText(t *testing.T) {
	open := TicketChannelText(TicketView{
		Number: 4, OpenerID: "222222222222222222", SupportRoleID: "888888888888888882",
		ChannelName: "Account help", ChannelPurpose: "Billing, login, and purchases",
		Subject: "Map pin", Body: "The pin is missing.", Status: TicketOpen,
	})
	if !hasAll(open, "Ticket 4 is open.", "Account help", "Billing, login, and purchases", "Map pin", "Nobody has claimed this ticket.") {
		t.Fatalf("open text %q", open)
	}
	plain := TicketChannelText(TicketView{
		Number: 4, Subject: "Map pin", Body: "The pin is missing.", Status: TicketOpen,
	})
	if strings.Contains(plain, "Account help") {
		t.Fatalf("blank lane should stay unlabeled %q", plain)
	}
	long := TicketChannelText(TicketView{
		Number: 4, OpenerID: "222222222222222222", SupportRoleID: "888888888888888882",
		ChannelName: strings.Repeat("n", MaxTicketChannelName), ChannelPurpose: strings.Repeat("p", MaxTicketChannelPurpose),
		Subject: strings.Repeat("s", MaxTicketSubject), Body: strings.Repeat("b", MaxTicketBody), Status: TicketOpen,
		ClaimerID: "333333333333333333",
	})
	if len([]rune(long)) > MaxDiscordContent {
		t.Fatalf("control message is %d characters", len([]rune(long)))
	}
	claimed := TicketChannelText(TicketView{
		Number: 4, Status: TicketOpen, Subject: "Map pin", Body: "The pin is missing.",
		ClaimerID: "333333333333333333",
	})
	if !hasAll(claimed, "Claimed by <@333333333333333333>.") {
		t.Fatalf("claimed text %q", claimed)
	}
	closed := TicketChannelText(TicketView{
		Number: 4, Status: TicketClosed, Subject: "Map pin", Body: "The pin is missing.",
		ClosedByName: "Ada", CloseReason: "Fixed the pin.",
	})
	if !hasAll(closed, "Ticket 4 is closed.", "Closed by Ada.", "Fixed the pin.", "deleted in 10 seconds", "Reopen before then puts the ticket back.") {
		t.Fatalf("closed text %q", closed)
	}
}

func TestFormatTicketTranscript(t *testing.T) {
	text := FormatTicketTranscript(TicketTranscript{
		Number: 4, ChannelName: "Account help", ChannelPurpose: "Billing, login, and purchases",
		OpenerName: "Ada", Subject: "Map pin", Body: "The pin is missing.",
		ClosedBy: "Bea", Reason: "Fixed the pin.", Lines: []string{"2026-11-13 12:00 Ada: hello"},
	})
	if !hasAll(text, "Ticket 4", "Channel: Account help", "Purpose: Billing, login, and purchases", "Opened by Ada", "Fixed the pin.", "Ada: hello") {
		t.Fatalf("transcript %q", text)
	}
	legacy := FormatTicketTranscript(TicketTranscript{Number: 2, OpenerName: "Ada", Subject: "Hi", Body: "There"})
	if strings.Contains(legacy, "Channel:") || strings.Contains(legacy, "Purpose:") {
		t.Fatalf("legacy transcript %q", legacy)
	}
	empty := FormatTicketTranscript(TicketTranscript{Number: 1, OpenerName: "Ada", Subject: "Hi", Body: "There"})
	if !hasAll(empty, "No messages were copied.") {
		t.Fatalf("empty transcript %q", empty)
	}
}

func TestParseTicketAction(t *testing.T) {
	action, id, ok := ParseTicketAction("sb:ticket:open")
	if !ok || action != "open" || id != 0 {
		t.Fatalf("open %s %d %v", action, id, ok)
	}
	action, id, ok = ParseTicketAction("sb:ticket:close-form:12")
	if !ok || action != "close-form" || id != 12 {
		t.Fatalf("close form %s %d %v", action, id, ok)
	}
	action, id, ok = ParseTicketAction("sb:ticket:open:4")
	if !ok || action != "open" || id != 4 {
		t.Fatalf("open lane %s %d %v", action, id, ok)
	}
	action, id, ok = ParseTicketAction("sb:ticket:form:4")
	if !ok || action != "form" || id != 4 {
		t.Fatalf("form lane %s %d %v", action, id, ok)
	}
	action, id, ok = ParseTicketAction("sb:ticket:pick")
	if !ok || action != "pick" || id != 0 {
		t.Fatalf("pick %s %d %v", action, id, ok)
	}
	if _, _, ok := ParseTicketAction("sb:confess:approve:1"); ok {
		t.Fatal("other buttons are not tickets")
	}
}

func TestTicketNumberMatches(t *testing.T) {
	if !TicketNumberMatches("12", 12) || !TicketNumberMatches("#12", 12) || !TicketNumberMatches("ticket 12", 12) || !TicketNumberMatches("ticket-12", 12) {
		t.Fatal("expected the ticket number to match")
	}
	if TicketNumberMatches("13", 12) || TicketNumberMatches("", 12) || TicketNumberMatches("12", 0) {
		t.Fatal("wrong number should not match")
	}
}

func hasAll(text string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(text, part) {
			return false
		}
	}
	return true
}
