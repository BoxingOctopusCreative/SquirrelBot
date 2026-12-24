package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/config"
)

// Discord and Bluesky read a page's preview from the HTML and do not run its scripts.
func TestLinkPreviews(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"200.html":    "<html><head></head><body>dashboard</body></html>",
		"favicon.svg": "icon",
		"link-previews.json": `[
			{"path":"/","title":"SquirrelBot","description":"A bot."},
			{"path":"/help/server","title":"Server - Help","description":"Say \"hi\" & <wave>."}
		]`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	server := New(config.Config{
		PublicURL:     "https://mod.example.com",
		SessionSecret: "0123456789abcdef0123456789abcdef",
		WebDir:        dir,
	}, nil, nil, nil)

	get := func(path string) string {
		t.Helper()
		res, err := server.app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: status %d", path, res.StatusCode)
		}
		return string(body)
	}

	home := []string{
		"<title>SquirrelBot</title>",
		`<meta property="og:url" content="https://mod.example.com/" />`,
		`<meta property="og:image" content="https://mod.example.com/link-preview.png" />`,
	}
	help := []string{
		"<title>Server - Help - SquirrelBot</title>",
		`<meta property="og:title" content="Server - Help" />`,
		`<meta property="og:description" content="Say &#34;hi&#34; &amp; &lt;wave&gt;." />`,
		`<meta property="og:url" content="https://mod.example.com/help/server" />`,
	}
	for path, tags := range map[string][]string{
		"/":             home,
		"/?error=oauth": home,
		"/app/123":      home,
		"/help/server":  help,
		"/help/server/": help,
	} {
		body := get(path)
		for _, tag := range tags {
			if !strings.Contains(body, tag) {
				t.Errorf("%s is missing %s in %s", path, tag, body)
			}
		}
	}
	if body := get("/favicon.svg"); body != "icon" {
		t.Errorf("favicon.svg: %q", body)
	}
}
