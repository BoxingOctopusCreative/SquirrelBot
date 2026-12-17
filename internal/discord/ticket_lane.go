package discord

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) laneFor(cfg store.TicketConfig, item store.Ticket) store.TicketChannel {
	return laneFor(cfg, item)
}

func laneFor(cfg store.TicketConfig, item store.Ticket) store.TicketChannel {
	if item.TicketChannelID > 0 {
		for _, channel := range cfg.Channels {
			if channel.ID == item.TicketChannelID {
				return channel
			}
		}
	}
	if len(cfg.Channels) > 0 {
		return cfg.Channels[0]
	}
	return store.TicketChannel{}
}

func domainLanes(channels []store.TicketChannel) []domain.TicketLane {
	lanes := make([]domain.TicketLane, len(channels))
	for i, channel := range channels {
		lanes[i] = domain.TicketLane{
			ID: channel.ID, Name: channel.Name, Purpose: channel.Purpose, Enabled: channel.Enabled,
			CategoryID: channel.CategoryID, SupportRoleID: channel.SupportRoleID, LogChannelID: channel.LogChannelID,
		}
	}
	return lanes
}

func storeLane(lane domain.TicketLane) store.TicketChannel {
	return store.TicketChannel{
		ID: lane.ID, Name: lane.Name, Purpose: lane.Purpose, Enabled: lane.Enabled,
		CategoryID: lane.CategoryID, SupportRoleID: lane.SupportRoleID, LogChannelID: lane.LogChannelID,
	}
}

func resolveOpenLane(cfg store.TicketConfig, laneID int64) (store.TicketChannel, string, bool) {
	if !cfg.Enabled {
		return store.TicketChannel{}, "Support tickets are off. Turn them on in the dashboard.", false
	}
	ready := domain.ReadyLanes(domainLanes(cfg.Channels))
	if laneID <= 0 {
		switch len(ready) {
		case 0:
			return store.TicketChannel{}, "New tickets are not available.", false
		case 1:
			return storeLane(ready[0]), "", false
		default:
			return store.TicketChannel{}, "", true
		}
	}
	for _, channel := range cfg.Channels {
		if channel.ID != laneID {
			continue
		}
		if !channel.Enabled {
			return store.TicketChannel{}, "That ticket channel is off.", false
		}
		if err := domain.TicketOpenReady(channel.CategoryID, channel.SupportRoleID); err != nil {
			return store.TicketChannel{}, err.Error(), false
		}
		return channel, "", false
	}
	return store.TicketChannel{}, "That ticket channel is not available. Use the latest panel.", false
}

func (b *Bot) openTicketBlocked(ctx context.Context, i *discordgo.InteractionCreate, userID string, laneID int64) string {
	existing, err := b.store.OpenTicketForLane(ctx, i.GuildID, userID, laneID)
	if errors.Is(err, store.ErrNotFound) {
		return ""
	}
	if err != nil {
		b.log.Error("ticket lookup", "guild", i.GuildID, "err", err)
		return "I could not check your open ticket."
	}
	found, lookErr := b.channelPresent(i.GuildID, existing.ChannelID)
	if lookErr != nil {
		return "I could not check your open ticket."
	}
	if !found {
		if err := b.store.RetireMissingTicket(ctx, i.GuildID, existing.ID); err != nil {
			b.log.Error("ticket retire", "guild", i.GuildID, "err", err)
			return "I could not close the ticket whose channel is gone."
		}
		return ""
	}
	return fmt.Sprintf("You already have ticket %d open: <#%s>", existing.Number, existing.ChannelID)
}

func (b *Bot) replyLaneSelect(s *discordgo.Session, i *discordgo.InteractionCreate, ready []domain.TicketLane) {
	options := make([]discordgo.SelectMenuOption, 0, len(ready))
	for _, lane := range ready {
		options = append(options, discordgo.SelectMenuOption{
			Label: lane.Name, Value: strconv.FormatInt(lane.ID, 10), Description: domain.SelectPurpose(lane.Purpose),
		})
	}
	err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Flags:   discordgo.MessageFlagsEphemeral,
			Content: "Choose a ticket channel.",
			Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{Components: []discordgo.MessageComponent{
					discordgo.SelectMenu{
						MenuType:    discordgo.StringSelectMenu,
						CustomID:    domain.TicketCustomID("pick", 0),
						Placeholder: "Choose a ticket channel",
						Options:     options,
					},
				}},
			},
		},
	})
	if err != nil {
		b.log.Warn("ticket lane select", "guild", i.GuildID, "err", err)
	}
}
