package api

import (
	"errors"
	"sort"
	"strings"

	"github.com/bwmarrin/discordgo"
	"github.com/gofiber/fiber/v2"
)

const (
	memberPageSize = 1000
	memberPageCap  = 10
)

func (s *Server) searchMembers(c *fiber.Ctx) error {
	query := strings.TrimSpace(c.Query("q"))
	if len(query) > 32 || strings.ContainsAny(query, "\n\t") {
		return fail(c, fiber.StatusBadRequest, "That name is too long.")
	}
	if err := s.requireBot(); err != nil {
		return fail(c, fiber.StatusServiceUnavailable, err.Error())
	}
	members, err := s.guildMembers(c.Params("guildID"))
	if err != nil {
		var rest *discordgo.RESTError
		if errors.As(err, &rest) && rest.Response != nil && rest.Response.StatusCode == fiber.StatusForbidden {
			return fail(c, fiber.StatusForbidden, "Turn on the Server Members Intent, then restart the bot.")
		}
		return fail(c, fiber.StatusBadGateway, "Discord did not return members.")
	}
	type result struct {
		ID          string `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
	}
	out := []result{}
	for _, member := range members {
		username, display, ok := memberLabel(member)
		if !ok || !memberMatches(display, username, query) {
			continue
		}
		out = append(out, result{ID: member.User.ID, Username: username, DisplayName: display})
	}
	sort.Slice(out, func(i, j int) bool {
		left := strings.ToLower(out[i].DisplayName)
		right := strings.ToLower(out[j].DisplayName)
		if left == right {
			return out[i].Username < out[j].Username
		}
		return left < right
	})
	return c.JSON(fiber.Map{"members": out})
}

func (s *Server) guildMembers(guildID string) ([]*discordgo.Member, error) {
	var all []*discordgo.Member
	after := ""
	for page := 0; page < memberPageCap; page++ {
		batch, err := s.bot.Session().GuildMembers(guildID, after, memberPageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < memberPageSize {
			break
		}
		last := batch[len(batch)-1].User
		if last == nil || last.ID == "" || last.ID == after {
			break
		}
		after = last.ID
	}
	return all, nil
}

func memberLabel(member *discordgo.Member) (username, display string, ok bool) {
	if member == nil || member.User == nil || member.User.ID == "" {
		return "", "", false
	}
	username = member.User.Username
	display = username
	if member.Nick != "" {
		display = member.Nick
	} else if member.User.GlobalName != "" {
		display = member.User.GlobalName
	}
	return username, display, true
}

func memberMatches(display, username, query string) bool {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return true
	}
	return strings.Contains(strings.ToLower(display), needle) || strings.Contains(strings.ToLower(username), needle)
}
