package discord

import (
	"encoding/json"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func ticketMember(i *discordgo.InteractionCreate) (string, string, bool) {
	if i.GuildID == "" || i.Member == nil || i.Member.User == nil || i.Member.User.Bot {
		return "", "", false
	}
	return i.Member.User.ID, clipName(display(i.Member.User, i.Member)), true
}

func ticketView(cfg store.TicketConfig, item store.Ticket) domain.TicketView {
	lane := laneFor(cfg, item)
	return domain.TicketView{
		Number: item.Number, OpenerID: item.OpenerID, SupportRoleID: lane.SupportRoleID,
		ChannelName: item.ChannelName, ChannelPurpose: item.ChannelPurpose,
		Subject: item.Subject, Body: item.Body, Status: item.Status, ClaimerID: item.ClaimerID,
		ClosedByName: item.ClosedByName, CloseReason: item.CloseReason,
	}
}

func ticketMentions(openerID, claimerID, roleID string) *discordgo.MessageAllowedMentions {
	var users []string
	if domain.ValidSnowflake(openerID) {
		users = append(users, openerID)
	}
	if domain.ValidSnowflake(claimerID) && claimerID != openerID {
		users = append(users, claimerID)
	}
	var roles []string
	if domain.ValidSnowflake(roleID) {
		roles = append(roles, roleID)
	}
	return &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}, Users: users, Roles: roles}
}

func ticketPanelComponents(buttons []domain.PanelButton) []discordgo.MessageComponent {
	rows := []discordgo.MessageComponent{}
	var row []discordgo.MessageComponent
	for _, button := range buttons {
		row = append(row, discordgo.Button{Label: button.Label, Style: discordgo.PrimaryButton, CustomID: button.CustomID})
		if len(row) == 5 {
			rows = append(rows, discordgo.ActionsRow{Components: row})
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, discordgo.ActionsRow{Components: row})
	}
	return rows
}

func ticketOpenModal(laneID int64) *discordgo.InteractionResponse {
	return &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			CustomID:   domain.TicketCustomID("form", laneID),
			Title:      "Open a ticket",
			Components: ticketOpenFields(),
		},
	}
}

func ticketOpenFields() []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		modalLabel{Label: "Subject", Component: modalText{
			CustomID: "subject", Style: discordgo.TextInputShort,
			Placeholder: "Billing, a bug, a question", Required: true,
			MinLength: 1, MaxLength: domain.MaxTicketSubject,
		}},
		modalLabel{Label: "What do you need help with?", Component: modalText{
			CustomID: "details", Style: discordgo.TextInputParagraph,
			Placeholder: "What happened, and what you already tried", Required: true,
			MinLength: 1, MaxLength: domain.MaxTicketBody,
		}},
		modalLabel{
			Label:       "Files",
			Description: "Optional. Screenshots and other files. Up to 4, 8 MB each.",
			Component:   modalFileUpload{CustomID: "files", MaxValues: maxTicketFiles},
		},
	}
}

type modalText struct {
	CustomID    string
	Style       discordgo.TextInputStyle
	Placeholder string
	MinLength   int
	MaxLength   int
	Required    bool
}

func (modalText) Type() discordgo.ComponentType { return discordgo.TextInputComponent }

func (m modalText) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type        int    `json:"type"`
		CustomID    string `json:"custom_id"`
		Style       int    `json:"style"`
		Placeholder string `json:"placeholder,omitempty"`
		Required    bool   `json:"required"`
		MinLength   int    `json:"min_length,omitempty"`
		MaxLength   int    `json:"max_length,omitempty"`
	}{
		Type:        int(discordgo.TextInputComponent),
		CustomID:    m.CustomID,
		Style:       int(m.Style),
		Placeholder: m.Placeholder,
		Required:    m.Required,
		MinLength:   m.MinLength,
		MaxLength:   m.MaxLength,
	})
}

func ticketComponents(item store.Ticket) []discordgo.MessageComponent {
	if item.Status == domain.TicketClosed {
		return []discordgo.MessageComponent{
			discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{Label: "Reopen", Style: discordgo.PrimaryButton, CustomID: domain.TicketCustomID("reopen", item.ID)},
			}},
			discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{Label: "Delete ticket", Style: discordgo.DangerButton, CustomID: domain.TicketCustomID("delete", item.ID)},
			}},
		}
	}
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "Claim", Style: discordgo.PrimaryButton, CustomID: domain.TicketCustomID("claim", item.ID)},
			discordgo.Button{Label: "Release", Style: discordgo.SecondaryButton, CustomID: domain.TicketCustomID("release", item.ID)},
		}},
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "Close", Style: discordgo.DangerButton, CustomID: domain.TicketCustomID("close", item.ID)},
		}},
	}
}

func clipModalTitle(title string) string {
	if len(title) <= 45 {
		return title
	}
	return title[:45]
}
