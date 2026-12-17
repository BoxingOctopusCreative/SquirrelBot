package api

import (
	"errors"
	"strconv"
	"strings"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/gofiber/fiber/v2"
)

var (
	errBotNotReady = errors.New("The bot is still connecting to Discord.")
	errNoRoles     = errors.New("Discord did not return roles.")
)

func (s *Server) requireBot() error {
	if s.bot == nil || !s.bot.Ready() {
		return errBotNotReady
	}
	return nil
}

func optionalID(id string) bool {
	return domain.OptionalSnowflake(id)
}

func idList(ids []string, max int) bool {
	if len(ids) > max {
		return false
	}
	for _, id := range ids {
		if !domain.ValidSnowflake(id) {
			return false
		}
	}
	return true
}

func pathID(c *fiber.Ctx, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Params(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func validEmoji(emoji string) bool {
	if emoji == "" || len(emoji) > 64 || strings.ContainsAny(emoji, " \n\t") {
		return false
	}
	if strings.Contains(emoji, ":") {
		name, id, ok := strings.Cut(emoji, ":")
		return ok && name != "" && !strings.Contains(id, ":") && domain.ValidSnowflake(id)
	}
	return true
}
