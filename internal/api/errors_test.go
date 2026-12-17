package api

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/config"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/gofiber/fiber/v2"
)

// Statuses follow an error's kind or identity, never its wording.
func TestErrorStatuses(t *testing.T) {
	cases := []struct {
		name string
		got  int
		want int
	}{
		{"bot connecting", commandRoleStatus(fmt.Errorf("roles: %w", errBotNotReady)), fiber.StatusServiceUnavailable},
		{"no roles", commandRoleStatus(errNoRoles), fiber.StatusBadGateway},
		{"bad role", commandRoleStatus(errors.New("Choose a role from this server.")), fiber.StatusBadRequest},
		{"intro storage", introductionError(domain.Internal("reworded")), fiber.StatusInternalServerError},
		{"intro discord", introductionError(domain.Upstream("reworded")), fiber.StatusBadGateway},
		{"intro input", introductionError(errors.New("Pick a channel.")), fiber.StatusBadRequest},
		{"confession storage", confessionButtonStatus(domain.Internal("reworded")), fiber.StatusInternalServerError},
		{"confession discord", confessionButtonStatus(errors.New("Discord said no.")), fiber.StatusBadGateway},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestServerErrorLogsTheCause(t *testing.T) {
	var logs bytes.Buffer
	server := New(config.Config{
		PublicURL:     "http://localhost:8080",
		SessionSecret: "0123456789abcdef0123456789abcdef",
		WebDir:        "missing",
	}, nil, nil, slog.New(slog.NewTextHandler(&logs, nil)))
	server.app.Get("/fails", func(c *fiber.Ctx) error {
		return server.serverError(c, errors.New("connection refused"), "Could not load levels.")
	})
	res, err := server.app.Test(httptest.NewRequest(http.MethodGet, "/fails", nil))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status %d", res.StatusCode)
	}
	if !strings.Contains(logs.String(), "connection refused") || !strings.Contains(logs.String(), "/fails") {
		t.Fatalf("cause not logged: %s", logs.String())
	}
}
