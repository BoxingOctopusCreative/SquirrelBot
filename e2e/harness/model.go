package harness

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
)

// newModel is an OpenAI-compatible stand-in for the command script assistant.
// Asking for a coin flip first gets a script with a Lua 5.3 call, so the
// assistant's checker and repair round run; the repair answer is valid.
func newModel() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") || r.Header.Get("Authorization") != "Bearer e2e-model-key" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		last := req.Messages[len(req.Messages)-1].Content
		system := req.Messages[0].Content
		var answer string
		switch {
		case strings.Contains(last, "not working"):
			// Troubleshooting only works when the saved script and its diagnosis reach the model.
			if strings.Contains(system, "Editing a saved command") && strings.Contains(system, "sendMessage does not exist") && strings.Contains(system, "It failed with this error") {
				answer = "Found it: sendMessage is not part of the command API, so the script stops. reply sends the message instead.\n\n```lua\n-- !broken\nreply(\"hi\")\n```"
			} else {
				answer = "I cannot see the saved command or its test run."
			}
		case strings.Contains(last, "Compact our conversation"):
			answer = "The admin wants !coinflip to reply heads or tails.\n\n```lua\n-- !coinflip\nlocal sides = { \"Heads\", \"Tails\" }\nreturn sides[math.random(1, 2)]\n```"
		case strings.Contains(last, "checker rejected"):
			answer = "Swapped table.unpack for plain indexing.\n\n```lua\n-- !coinflip\nlocal sides = { \"Heads\", \"Tails\" }\nreturn sides[math.random(1, 2)]\n```"
		case strings.Contains(strings.ToLower(last), "coin"):
			answer = "Here you go.\n\n```lua\n-- !coinflip\nlocal a, b = table.unpack({ \"Heads\", \"Tails\" })\nreturn math.random(1, 2) == 1 and a or b\n```"
		default:
			answer = "Commands can reply, DM, react, delete, and change allowed roles."
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": answer}}},
			"usage":   map[string]any{"prompt_tokens": 3200, "completion_tokens": 60, "total_tokens": 3260},
		})
	}))
}
