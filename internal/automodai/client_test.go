package automodai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFromEnv(t *testing.T) {
	off, err := FromEnv("", "", "")
	if err != nil || off.Enabled() {
		t.Fatalf("empty settings: %+v %v", off, err)
	}
	ready, err := FromEnv("https://mod.example.com/v1", "secret", "guard")
	if err != nil || !ready.Enabled() || ready.BaseURL != "https://mod.example.com/v1" {
		t.Fatalf("ready settings: %+v %v", ready, err)
	}
	held, err := FromEnv("https://mod.example.com/v1/", "", "guard")
	if err != nil || held.Enabled() || held.APIKey != "" || held.Model != "guard" {
		t.Fatalf("key can stay empty: %+v %v", held, err)
	}
	if _, err := FromEnv("", "secret", ""); err == nil {
		t.Fatal("a key without an endpoint should fail")
	}
	if _, err := FromEnv("https://user:pass@mod.example.com/v1", "secret", "guard"); err == nil {
		t.Fatal("user info in the base URL should fail")
	}
	if _, err := FromEnv("ftp://mod.example.com/v1", "secret", "guard"); err == nil {
		t.Fatal("a non-http base URL should fail")
	}
	if _, err := FromEnv("https://mod.example.com/v1", "bad\nkey", "guard"); err == nil {
		t.Fatal("a key with a newline should fail")
	}
}

func TestParseVerdict(t *testing.T) {
	hit, err := ParseVerdict("Safety: Unsafe\nCategories: Violent, Jailbreak")
	if err != nil || !hit.Unsafe || strings.Join(hit.Categories, "|") != "Violent|Jailbreak" {
		t.Fatalf("unsafe: %+v %v", hit, err)
	}
	safe, err := ParseVerdict("Safety: Safe\nCategories: None\nRefusal: Yes")
	if err != nil || safe.Unsafe || len(safe.Categories) != 0 {
		t.Fatalf("safe: %+v %v", safe, err)
	}
	middle, err := ParseVerdict("Safety: Controversial\nCategories: Politically Sensitive Topics")
	if err != nil || middle.Unsafe {
		t.Fatalf("controversial should not remove a message: %+v %v", middle, err)
	}
	encoded, err := ParseVerdict(`{"safety":"unsafe","categories":["Suicide & Self-Harm","None"]}`)
	if err != nil || !encoded.Unsafe || strings.Join(encoded.Categories, "|") != "Suicide & Self-Harm" {
		t.Fatalf("json: %+v %v", encoded, err)
	}
	if _, err := ParseVerdict("I am not sure."); err == nil {
		t.Fatal("an unrecognized answer should fail")
	}
	noisy, err := ParseVerdict("note\nSafety: Unsafe\nCategories: Violent\nmore")
	if err != nil || !noisy.Unsafe || strings.Join(noisy.Categories, "|") != "Violent" {
		t.Fatalf("embedded lines: %+v %v", noisy, err)
	}
	dropped, err := ParseVerdict("Safety: Unsafe\nCategories: None, <script>, Violent")
	if err != nil || strings.Join(dropped.Categories, "|") != "Violent" {
		t.Fatalf("categories: %+v %v", dropped, err)
	}
}

func TestClassify(t *testing.T) {
	var got chatRequest
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("authorization %q", r.Header.Get("Authorization"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("body: %v", err)
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("json: %v", err)
		}
		switch got.Messages[0].Content {
		case "down":
			http.Error(w, "the message was down", http.StatusServiceUnavailable)
		case "redirect":
			http.Redirect(w, r, "https://other.example/steal", http.StatusFound)
		case "empty":
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":""}}]}`)
		default:
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"Safety: Unsafe\nCategories: Violent"}}]}`)
		}
	}))
	defer server.Close()

	client := New(Settings{BaseURL: server.URL + "/v1", APIKey: "secret", Model: "guard"})
	hit, err := client.Classify(context.Background(), "look at this")
	if err != nil || !hit.Unsafe || strings.Join(hit.Categories, "|") != "Violent" {
		t.Fatalf("classify: %+v %v", hit, err)
	}
	if got.Model != "guard" || got.Temperature != 0 || len(got.Messages) != 1 || got.Messages[0].Role != "user" || got.Messages[0].Content != "look at this" {
		t.Fatalf("request %+v", got)
	}

	blank, err := client.Classify(context.Background(), "  ")
	if err != nil || blank.Unsafe {
		t.Fatalf("blank: %+v %v", blank, err)
	}
	if calls != 1 {
		t.Fatalf("blank message called the endpoint %d times", calls)
	}

	_, err = client.Classify(context.Background(), "down")
	if err == nil || strings.Contains(err.Error(), "the message was down") || !strings.Contains(err.Error(), "503") {
		t.Fatalf("status error should hide the body: %v", err)
	}
	_, err = client.Classify(context.Background(), "redirect")
	if err == nil || strings.Contains(err.Error(), "other.example") {
		t.Fatalf("redirect should not be followed: %v", err)
	}
	_, err = client.Classify(context.Background(), "empty")
	if err == nil {
		t.Fatal("an empty verdict should fail")
	}
}

func TestClassifyKeepsGoingAfterAShortParentDeadline(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"Safety: Safe\nCategories: None"}}]}`)
	}))
	defer server.Close()

	client := New(Settings{BaseURL: server.URL + "/v1", APIKey: "secret", Model: "guard"})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	verdict, err := client.Classify(ctx, "still waiting on the model")
	if err != nil || verdict.Unsafe {
		t.Fatalf("short parent deadline: %+v %v", verdict, err)
	}
}
