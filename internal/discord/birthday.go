package discord

import (
	"context"
	"fmt"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

func (b *Bot) birthdayCommand(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.GuildID == "" || i.Member == nil || i.Member.User == nil {
		_ = respondEphemeral(s, i, "Use this command in a server.")
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, err := b.store.GetBirthdayConfig(ctx, i.GuildID)
	if err != nil {
		b.log.Warn("birthday config", "guild", i.GuildID, "err", err)
		_ = respondEphemeral(s, i, "I could not load birthday settings.")
		return
	}
	if !cfg.Enabled {
		_ = respondEphemeral(s, i, "Birthday notifications are off in this server.")
		return
	}
	sub, opts := commandSub(i)
	if sub == nil {
		_ = respondEphemeral(s, i, "Choose an action.")
		return
	}
	switch sub.Name {
	case "set":
		b.birthdaySet(ctx, s, i, cfg, opts, false)
	case "edit":
		b.birthdaySet(ctx, s, i, cfg, opts, true)
	case "delete":
		b.birthdayDelete(ctx, s, i)
	case "view":
		b.birthdayView(ctx, s, i)
	default:
		_ = respondEphemeral(s, i, "I don't know that birthday action.")
	}
}

func (b *Bot) birthdaySet(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate, cfg store.BirthdayConfig, opts []*discordgo.ApplicationCommandInteractionDataOption, mustExist bool) {
	user := i.Member.User
	if mustExist {
		_, found, err := b.store.GetBirthday(ctx, i.GuildID, user.ID)
		if err != nil {
			b.log.Warn("birthday get", "guild", i.GuildID, "user", user.ID, "err", err)
			_ = respondEphemeral(s, i, "I could not load your birthday.")
			return
		}
		if !found {
			_ = respondEphemeral(s, i, "You do not have a birthday saved yet. Use `/birthday set` to register one.")
			return
		}
	}
	month := subInt(opts, "month", 0)
	day := subInt(opts, "day", 0)
	var year *int
	for _, opt := range opts {
		if opt != nil && opt.Name == "year" {
			v := int(opt.IntValue())
			year = &v
			break
		}
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	if err := domain.ValidateBirthday(month, day, year, now); err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	saved, err := b.store.UpsertBirthday(ctx, store.Birthday{
		GuildID:   i.GuildID,
		UserID:    user.ID,
		UserName:  display(user, i.Member),
		Month:     month,
		Day:       day,
		BirthYear: year,
	})
	if err != nil {
		b.log.Warn("birthday upsert", "guild", i.GuildID, "user", user.ID, "err", err)
		_ = respondEphemeral(s, i, "I could not save your birthday.")
		return
	}
	verb := "Saved"
	if mustExist {
		verb = "Updated"
	}
	_ = respondEphemeral(s, i, fmt.Sprintf("%s your birthday: %s.", verb, domain.FormatBirthday(saved.Month, saved.Day, saved.BirthYear)))
}

func (b *Bot) birthdayDelete(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) {
	deleted, err := b.store.DeleteBirthday(ctx, i.GuildID, i.Member.User.ID)
	if err != nil {
		b.log.Warn("birthday delete", "guild", i.GuildID, "user", i.Member.User.ID, "err", err)
		_ = respondEphemeral(s, i, "I could not remove your birthday.")
		return
	}
	if !deleted {
		_ = respondEphemeral(s, i, "You do not have a birthday saved.")
		return
	}
	_ = respondEphemeral(s, i, "Removed your saved birthday.")
}

func (b *Bot) birthdayView(ctx context.Context, s *discordgo.Session, i *discordgo.InteractionCreate) {
	row, found, err := b.store.GetBirthday(ctx, i.GuildID, i.Member.User.ID)
	if err != nil {
		b.log.Warn("birthday view", "guild", i.GuildID, "user", i.Member.User.ID, "err", err)
		_ = respondEphemeral(s, i, "I could not load your birthday.")
		return
	}
	if !found {
		_ = respondEphemeral(s, i, "You do not have a birthday saved. Use `/birthday set` to register one.")
		return
	}
	_ = respondEphemeral(s, i, fmt.Sprintf("Your saved birthday is %s.", domain.FormatBirthday(row.Month, row.Day, row.BirthYear)))
}

func (b *Bot) sendDueBirthdays(ctx context.Context) {
	configs, err := b.store.ListEnabledBirthdayConfigs(ctx)
	if err != nil {
		b.log.Error("list birthday configs", "err", err)
		return
	}
	for _, cfg := range configs {
		loc, err := time.LoadLocation(cfg.Timezone)
		if err != nil {
			loc = time.UTC
		}
		now := time.Now().In(loc)
		year, month, day := now.Date()
		includeFeb29 := month == time.February && day == 28 && !domain.IsLeapYear(year)
		due, err := b.store.DueBirthdays(ctx, cfg.GuildID, int(month), day, year, includeFeb29)
		if err != nil {
			b.log.Error("due birthdays", "guild", cfg.GuildID, "err", err)
			continue
		}
		for _, row := range due {
			content := domain.RenderBirthdayMessage(cfg.Message, row.UserID, row.UserName, row.BirthYear, year)
			_, err := b.session.ChannelMessageSendComplex(cfg.ChannelID, &discordgo.MessageSend{
				Content: content,
				AllowedMentions: &discordgo.MessageAllowedMentions{
					Users: []string{row.UserID},
				},
			})
			if err != nil {
				b.log.Warn("send birthday notification", "guild", cfg.GuildID, "user", row.UserID, "err", err)
				continue
			}
			if err := b.store.MarkBirthdayNotified(ctx, cfg.GuildID, row.UserID, year); err != nil {
				b.log.Error("mark birthday notified", "guild", cfg.GuildID, "user", row.UserID, "err", err)
			}
		}
	}
}
