package api

import (
	"github.com/BoxingOctopus/squirrelbot/internal/store"
	"github.com/gofiber/fiber/v2"
)

type introductionBody struct {
	Enabled     bool   `json:"enabled"`
	ChannelName string `json:"channelName"`
	Template    string `json:"template"`
	CategoryID  string `json:"categoryId"`
}

type introductionView struct {
	Enabled        bool   `json:"enabled"`
	ChannelName    string `json:"channelName"`
	ChannelID      string `json:"channelId"`
	Template       string `json:"template"`
	CategoryID     string `json:"categoryId"`
	ChannelMissing bool   `json:"channelMissing"`
}

func (s *Server) introductions(c *fiber.Ctx) error {
	cfg, err := s.store.GetIntroductionConfig(c.UserContext(), c.Params("guildID"))
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "Could not load introductions.")
	}
	return c.JSON(s.introductionView(cfg))
}

func (s *Server) putIntroductions(c *fiber.Ctx) error {
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	var body introductionBody
	if err := c.BodyParser(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "Could not read that request.")
	}
	saved, err := s.bot.SaveIntroductions(c.UserContext(), store.IntroductionConfig{
		GuildID:     c.Params("guildID"),
		Enabled:     body.Enabled,
		ChannelName: body.ChannelName,
		Template:    body.Template,
		CategoryID:  body.CategoryID,
	})
	if err != nil {
		return fail(c, introductionError(err), err.Error())
	}
	return c.JSON(s.introductionView(saved))
}

func (s *Server) introductionView(cfg store.IntroductionConfig) introductionView {
	missing := false
	if cfg.ChannelID != "" && s.bot != nil && s.bot.Ready() {
		missing = s.bot.IntroductionChannelMissing(cfg.ChannelID)
	}
	return introductionView{
		Enabled:        cfg.Enabled,
		ChannelName:    cfg.ChannelName,
		ChannelID:      cfg.ChannelID,
		Template:       cfg.Template,
		CategoryID:     cfg.CategoryID,
		ChannelMissing: missing,
	}
}

func introductionError(err error) int {
	switch err.Error() {
	case "Could not save introductions.":
		return fiber.StatusInternalServerError
	case "Could not post the introduction button.", "Discord refused that channel.", "I need Manage Channels to create that channel.", "Discord refused to put that channel in its category.":
		return fiber.StatusBadGateway
	default:
		return fiber.StatusBadRequest
	}
}
