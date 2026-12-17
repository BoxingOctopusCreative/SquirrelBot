package discord

import (
	"encoding/json"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) submitTicketFromGateway(s *discordgo.Session, interaction *discordgo.Interaction, customID string, values map[string]string, files ticketFormFiles) {
	i := &discordgo.InteractionCreate{Interaction: interaction}
	action, id, ok := domain.ParseTicketAction(customID)
	if !ok {
		_ = respondEphemeral(s, i, "That form is not a ticket.")
		return
	}
	switch action {
	case "form":
		b.submitTicket(s, i, id, values, files)
	case "close-form":
		b.submitCloseTicket(s, i, id, values)
	case "delete-form":
		b.submitDeleteTicket(s, i, id, values)
	default:
		_ = respondEphemeral(s, i, "That form is not a ticket.")
	}
}

type ticketFormFiles struct {
	Files       []fileRef
	MissingFile bool
}

func ticketFormFromEvent(raw []byte) (*discordgo.Interaction, string, map[string]string, ticketFormFiles, bool) {
	interaction, customID, values, ok := labeledFormFromEvent(raw, "sb:ticket:")
	if !ok {
		return nil, "", nil, ticketFormFiles{}, false
	}
	return interaction, customID, values, ticketFilesFromRaw(raw), true
}

func ticketFilesFromRaw(raw []byte) ticketFormFiles {
	var payload struct {
		Data struct {
			Components json.RawMessage `json:"components"`
			Resolved   struct {
				Attachments map[string]struct {
					Filename    string `json:"filename"`
					URL         string `json:"url"`
					ContentType string `json:"content_type"`
					Size        int    `json:"size"`
				} `json:"attachments"`
			} `json:"resolved"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return ticketFormFiles{}
	}
	ids := collectUploadIDs(payload.Data.Components, "files")
	if len(ids) == 0 {
		return ticketFormFiles{}
	}
	out := ticketFormFiles{Files: make([]fileRef, 0, len(ids))}
	for _, id := range ids {
		attachment, ok := payload.Data.Resolved.Attachments[id]
		if !ok || attachment.URL == "" {
			return ticketFormFiles{MissingFile: true}
		}
		out.Files = append(out.Files, fileRef{
			URL:         attachment.URL,
			Name:        attachment.Filename,
			ContentType: attachment.ContentType,
			Size:        attachment.Size,
			Authorized:  true,
		})
	}
	return out
}

func collectUploadIDs(raw json.RawMessage, customID string) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '[' {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return nil
		}
		var ids []string
		for _, item := range items {
			ids = append(ids, collectUploadIDs(item, customID)...)
		}
		return ids
	}
	var part struct {
		CustomID   string          `json:"custom_id"`
		Values     []string        `json:"values"`
		Component  json.RawMessage `json:"component"`
		Components json.RawMessage `json:"components"`
	}
	if json.Unmarshal(raw, &part) != nil {
		return nil
	}
	var ids []string
	if part.CustomID == customID {
		ids = append(ids, part.Values...)
	}
	ids = append(ids, collectUploadIDs(part.Component, customID)...)
	ids = append(ids, collectUploadIDs(part.Components, customID)...)
	return ids
}

func labeledFormFromEvent(raw []byte, prefix string) (*discordgo.Interaction, string, map[string]string, bool) {
	var payload struct {
		ID        string                    `json:"id"`
		AppID     string                    `json:"application_id"`
		Type      discordgo.InteractionType `json:"type"`
		GuildID   string                    `json:"guild_id"`
		ChannelID string                    `json:"channel_id"`
		Token     string                    `json:"token"`
		Member    *discordgo.Member         `json:"member"`
		User      *discordgo.User           `json:"user"`
		Data      struct {
			CustomID   string          `json:"custom_id"`
			Components json.RawMessage `json:"components"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, "", nil, false
	}
	if payload.Type != discordgo.InteractionModalSubmit || !strings.HasPrefix(payload.Data.CustomID, prefix) {
		return nil, "", nil, false
	}
	if !componentTreeHasType(payload.Data.Components, 18) {
		return nil, "", nil, false
	}
	values := map[string]string{}
	collectModalText(payload.Data.Components, values)
	return &discordgo.Interaction{
		ID:        payload.ID,
		AppID:     payload.AppID,
		Type:      payload.Type,
		GuildID:   payload.GuildID,
		ChannelID: payload.ChannelID,
		Token:     payload.Token,
		Member:    payload.Member,
		User:      payload.User,
	}, payload.Data.CustomID, values, true
}

func componentTreeHasType(raw json.RawMessage, want int) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	if raw[0] == '[' {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return false
		}
		for _, item := range items {
			if componentTreeHasType(item, want) {
				return true
			}
		}
		return false
	}
	var part struct {
		Type       int             `json:"type"`
		Component  json.RawMessage `json:"component"`
		Components json.RawMessage `json:"components"`
	}
	if json.Unmarshal(raw, &part) != nil {
		return false
	}
	return part.Type == want || componentTreeHasType(part.Component, want) || componentTreeHasType(part.Components, want)
}

func collectModalText(raw json.RawMessage, values map[string]string) {
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	if raw[0] == '[' {
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return
		}
		for _, item := range items {
			collectModalText(item, values)
		}
		return
	}
	var part struct {
		CustomID   string          `json:"custom_id"`
		Value      *string         `json:"value"`
		Component  json.RawMessage `json:"component"`
		Components json.RawMessage `json:"components"`
	}
	if json.Unmarshal(raw, &part) != nil {
		return
	}
	if part.CustomID != "" && part.Value != nil {
		values[part.CustomID] = *part.Value
	}
	collectModalText(part.Component, values)
	collectModalText(part.Components, values)
}
