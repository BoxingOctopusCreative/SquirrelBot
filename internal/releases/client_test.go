package releases

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRecent(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`[
			{"tag_name":"v3.0.0","draft":true,"published_at":null},
			{"tag_name":"v2.0.0-rc1","prerelease":true,"published_at":"2026-12-25T12:00:00Z"},
			{"tag_name":"v1.9.0","html_url":"https://example.com/v1.9.0","body":"Changes:","published_at":"2026-12-25T10:00:00Z"}
		]`))
	}))
	defer server.Close()
	client := &Client{url: server.URL, http: server.Client()}

	got, err := client.Recent(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Tag != "v1.9.0" || got[0].URL != "https://example.com/v1.9.0" || got[0].Body != "Changes:" ||
		!got[0].PublishedAt.Equal(time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("releases %+v", got)
	}

	status = http.StatusForbidden
	if _, err := client.Recent(t.Context()); err == nil {
		t.Fatal("a refused request should be an error")
	}
}
