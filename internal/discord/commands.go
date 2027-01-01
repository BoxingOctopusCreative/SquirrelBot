package discord

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/bwmarrin/discordgo"
)

func commandDefs() []*discordgo.ApplicationCommand {
	dm := false
	user := func(name, desc string, required bool) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionUser, Name: name, Description: desc, Required: required}
	}
	text := func(name, desc string, required bool) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: name, Description: desc, Required: required, MaxLength: 400}
	}
	channel := func(name, desc string, required bool) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{
			Type: discordgo.ApplicationCommandOptionChannel, Name: name, Description: desc, Required: required,
			ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews},
		}
	}
	anyChannel := func(desc string, required bool) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{
			Type: discordgo.ApplicationCommandOptionChannel, Name: "channel", Description: desc, Required: required,
			ChannelTypes: []discordgo.ChannelType{
				discordgo.ChannelTypeGuildText, discordgo.ChannelTypeGuildNews, discordgo.ChannelTypeGuildForum, discordgo.ChannelTypeGuildMedia,
			},
		}
	}
	role := func(name, desc string, required bool) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionRole, Name: name, Description: desc, Required: required}
	}
	integer := func(name, desc string, required bool, min, max float64) *discordgo.ApplicationCommandOption {
		minCopy := min
		return &discordgo.ApplicationCommandOption{
			Type: discordgo.ApplicationCommandOptionInteger, Name: name, Description: desc, Required: required,
			MinValue: &minCopy, MaxValue: max,
		}
	}
	cmd := func(name, desc string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommand {
		if options == nil {
			options = []*discordgo.ApplicationCommandOption{}
		}
		return &discordgo.ApplicationCommand{
			Name: name, Description: desc, DMPermission: &dm, Options: options,
		}
	}
	moreUsers := func(verb string) []*discordgo.ApplicationCommandOption {
		var out []*discordgo.ApplicationCommandOption
		for number := 2; number <= domain.MaxMuteMembers; number++ {
			out = append(out, user(fmt.Sprintf("user%d", number), "Another member to "+verb, false))
		}
		return out
	}
	return []*discordgo.ApplicationCommand{
		cmd("warn", "Warn a member and record a case",
			user("user", "Member to warn", true),
			text("reason", "Why you are warning them", true)),
		cmd("kick", "Remove a member from the server",
			user("user", "Member to kick", true),
			text("reason", "Why you are kicking them", true)),
		cmd("ban", "Ban a member from the server",
			user("user", "Member to ban", true),
			text("reason", "Why you are banning them", true),
			integer("delete_days", "Days of their messages to delete", false, 0, 7)),
		cmd("timeout", "Stop a member from chatting for a while",
			user("user", "Member to time out", true),
			text("duration", "How long, such as 30m, 2h, or 1d", true),
			text("reason", "Why you are timing them out", true)),
		cmd("untimeout", "Remove a member's timeout",
			user("user", "Member to restore", true),
			text("reason", "Why you are ending the timeout", false)),
		cmd("mute", "Stop members from posting, using threads, or reacting, in one channel or everywhere",
			append([]*discordgo.ApplicationCommandOption{
				user("user", "Member to mute", true),
				text("reason", "Why you are muting them", true),
				text("duration", "How long, such as 30m, 2h, or 7d. Leave empty to mute until /unmute", false),
				anyChannel("Channel to mute them in. Leave empty for the whole server", false),
			}, moreUsers("mute")...)...),
		cmd("unmute", "End a mute in one channel or across the server",
			append([]*discordgo.ApplicationCommandOption{
				user("user", "Member to unmute", true),
				text("reason", "Why you are ending the mute", false),
				anyChannel("Channel to unmute them in. Leave empty for the mute across the server", false),
			}, moreUsers("unmute")...)...),
		cmd("cases", "Show recent cases for a member",
			user("user", "Member to look up", true)),
		cmd("purge", "Delete recent messages in this channel",
			integer("count", "How many messages, up to 100", true, 1, 100)),
		cmd("slowmode", "Set how slowly people can talk in this channel",
			integer("seconds", "Seconds between messages. 0 turns slowmode off", true, 0, 21600)),
		cmd("lock", "Let only the allowed roles post, use threads, or react in a channel",
			anyChannel("Channel to lock. Leave empty for this one", false)),
		cmd("unlock", "Put a locked channel's permissions back the way they were",
			anyChannel("Channel to unlock. Leave empty for this one", false)),
		cmd("archive", "Lock a channel, hide it from all but the allowed roles, and move it to the archive",
			anyChannel("Channel to archive. Leave empty for this one", false)),
		cmd("unarchive", "Put an archived channel back where it was, with the permissions it had",
			anyChannel("Channel to bring back. Leave empty for this one", false)),
		cmd("thread-cleanup", "Archive, close, or delete threads and forum posts nobody uses",
			sub("set", "Clean up idle threads in a channel or forum",
				anyChannel("Channel or forum to watch", true),
				&discordgo.ApplicationCommandOption{
					Type: discordgo.ApplicationCommandOptionString, Name: "idle",
					Description: "How long without a message, such as 36h, 7d, or 2w", Required: true, MaxLength: 20,
				},
				&discordgo.ApplicationCommandOption{
					Type: discordgo.ApplicationCommandOptionString, Name: "action", Description: "What to do with an idle thread", Required: true,
					Choices: []*discordgo.ApplicationCommandOptionChoice{
						{Name: "Archive: anyone can reopen it by posting", Value: domain.ThreadArchive},
						{Name: "Close: only moderators can reopen it", Value: domain.ThreadClose},
						{Name: "Delete: gone for good", Value: domain.ThreadDelete},
					},
				}),
			sub("remove", "Stop cleaning up a channel or forum",
				anyChannel("Channel or forum to leave alone", true)),
			sub("list", "Show the channels with thread cleanup")),
		cmd("announce", "Post or schedule a mod team announcement",
			channel("channel", "Where to post it", true),
			text("title", "Announcement title", true),
			&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "body", Description: "Announcement text", Required: true, MaxLength: 4000},
			role("ping", "Role to mention", false),
			&discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "in", Description: "Delay, such as 2h. Leave empty to send now", Required: false, MaxLength: 20}),
		cmd("escalate", "Grant a mod or admin role until it expires",
			user("user", "Member to promote", true),
			role("role", "Admin firecall role from the allowlist", true),
			text("duration", "How long, such as 4h, 2d, or 1w", true),
			text("reason", "Why they need the role", true)),
		cmd("deescalate", "Remove a temporary mod or admin role now",
			user("user", "Member to demote", true),
			role("role", "Admin firecall role to remove", true),
			text("reason", "Why you are ending it early", false)),
		cmd("escalations", "List active admin firecall access"),
		cmd("confession", "Send an anonymous confession for moderators to review",
			&discordgo.ApplicationCommandOption{
				Type: discordgo.ApplicationCommandOptionString, Name: "text",
				Description: "Confession text. Your name stays off the public post",
				Required:    true, MaxLength: domain.MaxConfession,
			},
			&discordgo.ApplicationCommandOption{
				Type: discordgo.ApplicationCommandOptionString, Name: "room",
				Description: "Confession room name, when the server has more than one",
				Required:    false, MaxLength: domain.MaxConfessionRoomName,
			}),
		cmd("confession-review", "Set the channel where moderators review confessions",
			channel("channel", "Private channel for the mod team", true),
			&discordgo.ApplicationCommandOption{
				Type: discordgo.ApplicationCommandOptionString, Name: "room",
				Description: "Confession room name. Creates one if it does not exist",
				Required:    false, MaxLength: domain.MaxConfessionRoomName,
			}),
		cmd("confession-channel", "Set the channel where approved confessions are posted",
			channel("channel", "Channel members can read", true),
			&discordgo.ApplicationCommandOption{
				Type: discordgo.ApplicationCommandOptionString, Name: "room",
				Description: "Confession room name. Creates one if it does not exist",
				Required:    false, MaxLength: domain.MaxConfessionRoomName,
			}),
		cmd("confession-log", "Set the channel where approved and rejected confessions are recorded",
			channel("channel", "Private channel for the mod team", true),
			&discordgo.ApplicationCommandOption{
				Type: discordgo.ApplicationCommandOptionString, Name: "room",
				Description: "Confession room name. Creates one if it does not exist",
				Required:    false, MaxLength: domain.MaxConfessionRoomName,
			}),
		cmd("gate", "Check the application deadline or post the application message",
			&discordgo.ApplicationCommandOption{
				Type: discordgo.ApplicationCommandOptionString, Name: "action", Description: "What to do", Required: true,
				Choices: []*discordgo.ApplicationCommandOptionChoice{
					{Name: "Status", Value: "status"},
					{Name: "Post the message", Value: "panel"},
				},
			},
			channel("channel", "Channel for the message. Required for Post the message", false)),
		cmd("rank", "Show a member's level, XP, and place on the leaderboard",
			user("user", "Member to check. Leave this empty for yourself", false)),
		cmd("leaderboard", "List members with the most XP",
			integer("page", "Page of results, 10 members each", false, 1, float64(domain.MaxLevelPage))),
		cmd("level", "Add XP, set a level, reset progress, or show recent level ups",
			sub("add", "Add XP to a member",
				user("user", "Member", true),
				integer("amount", "XP to add, from 1 to 1000", true, 1, 1000)),
			sub("set", "Set a member's level. 0 clears that member",
				user("user", "Member", true),
				integer("level", "Level, from 0 to 100", true, 0, float64(domain.MaxLevel))),
			sub("reset", "Clear one member's XP. This one is not backed up",
				user("user", "Member", true)),
			sub("reset-all", "Back up every score, then clear the server"),
			sub("restore", "Restore the last server-wide backup"),
			sub("log", "Show the last 25 level ups")),
		cmd("birthday", "Register, update, view, or delete your birthday",
			sub("set", "Register or update your birthday",
				integer("month", "Birth month, from 1 to 12", true, 1, 12),
				integer("day", "Birth day, from 1 to 31", true, 1, 31),
				integer("year", "Optional birth year, such as 1995", false, float64(domain.MinBirthYear), 2100)),
			sub("edit", "Update your saved birthday",
				integer("month", "Birth month, from 1 to 12", true, 1, 12),
				integer("day", "Birth day, from 1 to 31", true, 1, 31),
				integer("year", "Optional birth year, such as 1995", false, float64(domain.MinBirthYear), 2100)),
			sub("delete", "Remove your saved birthday"),
			sub("view", "Show your saved birthday")),
	}
}

func sub(name, desc string, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{
		Type:        discordgo.ApplicationCommandOptionSubCommand,
		Name:        name,
		Description: desc,
		Options:     options,
	}
}

// commandPayload drops null option fields Discord rejects on command registration.
func commandPayload() ([]byte, error) {
	body, err := json.Marshal(commandDefs())
	if err != nil {
		return nil, err
	}
	for _, field := range []string{"channel_types", "choices", "options"} {
		body = bytes.ReplaceAll(body, []byte(`,"`+field+`":null`), nil)
		body = bytes.ReplaceAll(body, []byte(`"`+field+`":null,`), nil)
	}
	return body, nil
}
