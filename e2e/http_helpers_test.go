//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func call(t *testing.T, method, path string, payload any, cookie string) (int, []byte) {
	t.Helper()
	res := do(t, request(t, method, path, payload, cookie))
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

func raw(t *testing.T, method, path string, payload any, cookie string) *http.Response {
	t.Helper()
	return do(t, request(t, method, path, payload, cookie))
}

func noFollow(t *testing.T, method, path string, payload any, cookie string) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: stopRedirect, Timeout: 10 * time.Second}
	res, err := client.Do(request(t, method, path, payload, cookie))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func oauthScope(t *testing.T, location string) string {
	t.Helper()
	parsed, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Query().Get("scope")
}

func request(t *testing.T, method, path string, payload any, cookie string) *http.Request {
	t.Helper()
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, stack.BaseURL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Origin", stack.Origin)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "sb_session", Value: cookie})
	}
	return req
}

func do(t *testing.T, req *http.Request) *http.Response {
	t.Helper()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func must(t *testing.T, status int, body []byte, want int) {
	t.Helper()
	if status != want {
		t.Fatalf("status %d, want %d, body %s", status, want, body)
	}
}

func asMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("json: %v body %s", err, body)
	}
	return out
}

func stopRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}
