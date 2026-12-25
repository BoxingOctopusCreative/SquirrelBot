package api

import (
	"context"
	"errors"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/gofiber/fiber/v2"
)

// setupCheck reports whether a feature works in Discord right now.
func (s *Server) setupCheck(c *fiber.Ctx) error {
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	check, err := s.bot.CheckSetup(c.UserContext(), c.Params("guildID"), c.Params("feature"))
	if domain.KindOf(err) == domain.KindInvalid {
		return fail(c, fiber.StatusNotFound, err.Error())
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fail(c, fiber.StatusGatewayTimeout, "Discord is taking a while to answer. Wait a minute, then check again.")
	}
	if err != nil {
		s.log.Error("setup check", "guild", c.Params("guildID"), "feature", c.Params("feature"), "err", err)
		return fail(c, fiber.StatusBadGateway, "Could not check that with Discord. Try again in a moment.")
	}
	return c.JSON(check)
}
