package api

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/config"
	"github.com/gofiber/fiber/v2"
)

func TestHandlerPanicBecomesA500(t *testing.T) {
	var logs bytes.Buffer
	server := New(config.Config{
		PublicURL:     "http://localhost:8080",
		SessionSecret: "0123456789abcdef0123456789abcdef",
		WebDir:        "missing",
	}, nil, nil, slog.New(slog.NewTextHandler(&logs, nil)))
	server.app.Get("/boom", func(c *fiber.Ctx) error { panic("kaboom") })

	for i := 0; i < 2; i++ {
		res, err := server.app.Test(httptest.NewRequest(http.MethodGet, "/boom", nil))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusInternalServerError || !strings.Contains(string(body), "Something went wrong.") {
			t.Fatalf("status %d body %s", res.StatusCode, body)
		}
		if strings.Contains(string(body), "kaboom") {
			t.Fatalf("panic text leaked to the client: %s", body)
		}
	}
	if !strings.Contains(logs.String(), "request panic") || !strings.Contains(logs.String(), "kaboom") {
		t.Fatalf("panic was not logged: %s", logs.String())
	}
	res, err := server.app.Test(httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("server stopped answering after a panic: %v %v", res, err)
	}
}
