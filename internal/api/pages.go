package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// linkPreview is the text a page shows when its link is posted somewhere, such as Discord.
type linkPreview struct {
	Path        string `json:"path"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// webPages holds the dashboard page with link preview tags for each public path. The sites
// that build previews do not run scripts, so the tags have to be in the HTML the server sends.
type webPages struct {
	byPath map[string][]byte
	// other is for every path without its own preview, such as the dashboard.
	other   []byte
	robots  []byte
	sitemap []byte
}

// loadWebPages reads 200.html and link-previews.json from the dashboard build. A build with
// no link-previews.json gets the page as it is.
func loadWebPages(webDir, origin string) (webPages, error) {
	shell, err := os.ReadFile(filepath.Join(webDir, "200.html"))
	if err != nil {
		return webPages{}, err
	}
	pages := webPages{byPath: map[string][]byte{}, other: shell}
	data, err := os.ReadFile(filepath.Join(webDir, "link-previews.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return pages, nil
	}
	if err != nil {
		return pages, err
	}
	var previews []linkPreview
	if err := json.Unmarshal(data, &previews); err != nil {
		return pages, fmt.Errorf("link-previews.json: %w", err)
	}
	for i, preview := range previews {
		page := []byte(strings.Replace(string(shell), "</head>", previewTags(preview, origin)+"</head>", 1))
		pages.byPath[preview.Path] = page
		if i == 0 {
			pages.other = page
		}
	}
	pages.robots = []byte("User-agent: *\nDisallow: /api/\nDisallow: /auth/\n\nSitemap: " + origin + "/sitemap.xml\n")
	pages.sitemap = sitemap(previews, origin)
	return pages, nil
}

// sitemap lists every public page for search engines.
func sitemap(previews []linkPreview, origin string) []byte {
	var body strings.Builder
	body.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	for _, preview := range previews {
		fmt.Fprintf(&body, "\t<url><loc>%s</loc></url>\n", html.EscapeString(origin+preview.Path))
	}
	body.WriteString("</urlset>\n")
	return []byte(body.String())
}

// missing reports whether path is not a page. The server cannot check paths inside the
// dashboard, and a build with no previews does not say which pages it has.
func (p webPages) missing(path string) bool {
	if len(p.byPath) == 0 || inDashboard(path) {
		return false
	}
	_, ok := p.find(path)
	return !ok
}

// inDashboard reports whether path is part of the signed-in dashboard.
func inDashboard(path string) bool {
	return path == "/app" || strings.HasPrefix(path, "/app/")
}

// find returns the page for path, and whether path has a preview of its own.
func (p webPages) find(path string) ([]byte, bool) {
	if path != "/" {
		path = strings.TrimRight(path, "/")
	}
	page, ok := p.byPath[path]
	if !ok {
		return p.other, false
	}
	return page, true
}

// previewTags needs origin because previews only accept full URLs.
func previewTags(preview linkPreview, origin string) string {
	const site = "SquirrelBot"
	tabTitle := preview.Title
	if tabTitle != site {
		tabTitle += " - " + site
	}
	var tags strings.Builder
	fmt.Fprintf(&tags, "<title>%s</title>\n", html.EscapeString(tabTitle))
	meta := func(attribute, name, content string) {
		fmt.Fprintf(&tags, "<meta %s=\"%s\" content=\"%s\" />\n", attribute, name, html.EscapeString(content))
	}
	meta("name", "description", preview.Description)
	meta("name", "theme-color", "#e77022")
	meta("property", "og:type", "website")
	meta("property", "og:site_name", site)
	meta("property", "og:title", preview.Title)
	meta("property", "og:description", preview.Description)
	meta("property", "og:url", origin+preview.Path)
	meta("property", "og:image", origin+"/link-preview.png")
	meta("property", "og:image:type", "image/png")
	meta("property", "og:image:width", "1200")
	meta("property", "og:image:height", "630")
	meta("property", "og:image:alt", "The SquirrelBot logo, a robot squirrel")
	meta("name", "twitter:card", "summary_large_image")
	return tags.String()
}
