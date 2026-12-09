package discord

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestWithBotChannelAccessKeepsExistingOverwrites(t *testing.T) {
	everyone := &discordgo.PermissionOverwrite{
		ID: "111111111111111111", Type: discordgo.PermissionOverwriteTypeRole, Deny: discordgo.PermissionViewChannel,
	}
	bot := &discordgo.PermissionOverwrite{
		ID: "222222222222222222", Type: discordgo.PermissionOverwriteTypeRole, Deny: discordgo.PermissionViewChannel,
	}
	out := withBotChannelAccess([]*discordgo.PermissionOverwrite{everyone, bot}, bot.ID)
	if len(out) != 2 {
		t.Fatalf("len %d", len(out))
	}
	if out[0] == everyone || out[0].Deny != discordgo.PermissionViewChannel {
		t.Fatal("everyone overwrite changed")
	}
	if out[1].Allow&discordgo.PermissionViewChannel == 0 || out[1].Deny&discordgo.PermissionViewChannel != 0 {
		t.Fatalf("bot overwrite %+v", out[1])
	}
	if bot.Deny&discordgo.PermissionViewChannel == 0 {
		t.Fatal("original bot overwrite was mutated")
	}
	added := withBotChannelAccess(nil, bot.ID)
	if len(added) != 1 || added[0].ID != bot.ID || added[0].Allow&discordgo.PermissionSendMessages == 0 {
		t.Fatalf("added %+v", added)
	}
}

func TestTicketOpenModalUsesLabels(t *testing.T) {
	raw, err := json.Marshal(ticketOpenModal(4).Data.Components)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, piece := range []string{`"type":18`, `"type":19`, `"custom_id":"subject"`, `"custom_id":"details"`, `"custom_id":"files"`, `"max_values":4`, `"label":"Subject"`, `"required":false`} {
		if !strings.Contains(body, piece) {
			t.Fatalf("missing %s in %s", piece, body)
		}
	}
	if strings.Contains(body, `"type":1,`) || strings.Contains(body, `"type":1}`) {
		t.Fatalf("text inputs are still in an action row: %s", body)
	}
}

func TestLabelModalSubmitIsReadFromTheRawEvent(t *testing.T) {
	raw := []byte(`{
		"id": "123456789012345678",
		"application_id": "555555555555555555",
		"type": 5,
		"guild_id": "111111111111111111",
		"channel_id": "777777777777777771",
		"token": "token",
		"member": {"user": {"id": "222222222222222222", "username": "acorn"}},
		"data": {
			"custom_id": "sb:ticket:form",
			"components": [
				{"type": 18, "component": {"type": 4, "custom_id": "subject", "value": "Map pin"}},
				{"type": 18, "component": {"type": 4, "custom_id": "details", "value": "The pin is missing."}}
			]
		}
	}`)
	var created discordgo.InteractionCreate
	if err := json.Unmarshal(raw, &created); err == nil && created.Interaction != nil && created.Data != nil {
		t.Fatal("discordgo parsed a label modal, so the raw parser would open a second ticket")
	}
	interaction, customID, values, files, ok := ticketFormFromEvent(raw)
	if !ok || customID != "sb:ticket:form" || interaction.Member.User.ID != "222222222222222222" {
		t.Fatalf("interaction %+v id %s ok %v", interaction, customID, ok)
	}
	if values["subject"] != "Map pin" || values["details"] != "The pin is missing." {
		t.Fatalf("values %v", values)
	}
	if files.MissingFile || len(files.Files) != 0 {
		t.Fatalf("files %+v", files)
	}
	actionRow := []byte(`{"type":5,"data":{"custom_id":"sb:ticket:form","components":[{"type":1,"components":[{"type":4,"custom_id":"subject","value":"Map pin"}]}]}}`)
	if _, _, _, _, ok := ticketFormFromEvent(actionRow); ok {
		t.Fatal("an action row submit would be handled twice")
	}
}

func TestTicketFormReadsImageAttachments(t *testing.T) {
	raw := []byte(`{
		"type": 5,
		"data": {
			"custom_id": "sb:ticket:form:4",
			"components": [
				{"type": 18, "component": {"type": 4, "custom_id": "subject", "value": "Map pin"}},
				{"type": 18, "component": {"type": 4, "custom_id": "details", "value": "The pin is missing."}},
				{"type": 18, "component": {"type": 19, "custom_id": "files", "values": ["999999999999999999", "888888888888888888"]}}
			],
			"resolved": {
				"attachments": {
					"999999999999999999": {
						"filename": "pin.png",
						"url": "https://cdn.discordapp.com/ephemeral-attachments/1/2/pin.png",
						"content_type": "image/png",
						"size": 12
					},
					"888888888888888888": {
						"filename": "pin.png",
						"url": "https://cdn.discordapp.com/ephemeral-attachments/1/3/pin.png",
						"content_type": "image/png",
						"size": 14
					}
				}
			}
		}
	}`)
	_, customID, values, files, ok := ticketFormFromEvent(raw)
	if !ok || customID != "sb:ticket:form:4" || files.MissingFile || len(files.Files) != 2 {
		t.Fatalf("form %s %+v ok %v", customID, files, ok)
	}
	if values["subject"] != "Map pin" || files.Files[0].Name != "pin.png" || files.Files[1].Size != 14 || !files.Files[0].Authorized {
		t.Fatalf("values %v files %+v", values, files)
	}
	missing := []byte(`{
		"type": 5,
		"data": {
			"custom_id": "sb:ticket:form:4",
			"components": [
				{"type": 18, "component": {"type": 4, "custom_id": "subject", "value": "Map pin"}},
				{"type": 18, "component": {"type": 19, "custom_id": "files", "values": ["999999999999999999"]}}
			],
			"resolved": {"attachments": {}}
		}
	}`)
	if _, _, _, files, ok := ticketFormFromEvent(missing); !ok || !files.MissingFile {
		t.Fatalf("missing file %+v ok %v", files, ok)
	}
}

func TestTicketMessageTextNamesImages(t *testing.T) {
	text := ticketMessageText("The pin is missing.", []*discordgo.MessageAttachment{
		{Filename: "pin.png"},
		nil,
		{Filename: `..\secret\shot.jpg`},
	})
	if text != "The pin is missing. [file: pin.png] [file: shot.jpg]" {
		t.Fatalf("text %q", text)
	}
	if ticketMessageText("  ", []*discordgo.MessageAttachment{{Filename: "only.png"}}) != "[file: only.png]" {
		t.Fatal("image only message dropped")
	}
}

func TestBatchTicketFilesKeepsEachBatchUnderTheLimit(t *testing.T) {
	files := []*confessionFile{
		{Name: "a.png", Data: []byte("12345")},
		{Name: "b.png", Data: []byte("12345")},
		{Name: "c.png", Data: []byte("123")},
		nil,
		{Name: "empty.png", Data: nil},
	}
	batches := batchTicketFiles(files, 8)
	if len(batches) != 2 || len(batches[0]) != 1 || len(batches[1]) != 2 {
		t.Fatalf("batches %#v", batches)
	}
	if batches[1][0].Name != "b.png" || batches[1][1].Name != "c.png" {
		t.Fatalf("second %#v", batches[1])
	}
}

func TestUniqueAttachmentName(t *testing.T) {
	used := map[string]int{}
	if got := uniqueAttachmentName("pin.png", used); got != "pin.png" {
		t.Fatalf("first %q", got)
	}
	if got := uniqueAttachmentName("PIN.PNG", used); got != "PIN-2.PNG" {
		t.Fatalf("second %q", got)
	}
}
