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

// previewServer serves a small build with two public pages.
func previewServer(t *testing.T) *Server {
	t.Helper()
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
	return New(config.Config{
		PublicURL:     "https://mod.example.com",
		SessionSecret: "0123456789abcdef0123456789abcdef",
		WebDir:        dir,
	}, nil, nil, nil)
}

// Discord and Bluesky read a page's preview from the HTML and do not run its scripts.
func TestLinkPreviews(t *testing.T) {
	server := previewServer(t)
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

func TestSearchEngines(t *testing.T) {
	server := previewServer(t)
	get := func(path string) (*http.Response, string) {
		t.Helper()
		res, err := server.app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res, string(body)
	}

	for path, want := range map[string]int{
		"/":               http.StatusOK,
		"/help/server/":   http.StatusOK,
		"/app":            http.StatusOK,
		"/app/123/levels": http.StatusOK,
		"/favicon.svg":    http.StatusOK,
		"/nope":           http.StatusNotFound,
		"/help/nope":      http.StatusNotFound,
		"/apple":          http.StatusNotFound,
	} {
		res, body := get(path)
		if res.StatusCode != want {
			t.Errorf("%s: status %d, want %d", path, res.StatusCode, want)
		}
		// The dashboard draws the error page, so a missing page still needs the HTML.
		if want == http.StatusNotFound && !strings.Contains(body, "dashboard") {
			t.Errorf("%s: body %q", path, body)
		}
		if got, want := res.Header.Get("X-Robots-Tag") == "noindex", inDashboard(path); got != want {
			t.Errorf("%s: noindex %v, want %v", path, got, want)
		}
	}

	res, body := get("/robots.txt")
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") || !strings.Contains(body, "Sitemap: https://mod.example.com/sitemap.xml") {
		t.Errorf("robots.txt: %s %q", res.Header.Get("Content-Type"), body)
	}
	res, body = get("/sitemap.xml")
	if !strings.Contains(res.Header.Get("Content-Type"), "xml") {
		t.Errorf("sitemap.xml: %s", res.Header.Get("Content-Type"))
	}
	for _, loc := range []string{"https://mod.example.com/", "https://mod.example.com/help/server"} {
		if !strings.Contains(body, "<loc>"+loc+"</loc>") {
			t.Errorf("sitemap.xml is missing %s in %s", loc, body)
		}
	}
}
