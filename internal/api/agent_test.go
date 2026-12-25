package api

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/secretbox"
)

func TestAgentRedirects(t *testing.T) {
	client := agentClient{RedirectURIs: []string{
		"https://claude.ai/api/mcp/auth_callback", "http://localhost/callback", "http://127.0.0.1:3000/callback", "cursor://anysphere/callback",
	}}
	for uri, want := range map[string]bool{
		"https://claude.ai/api/mcp/auth_callback":     true,
		"http://localhost:51234/callback":             true,
		"http://127.0.0.1:9/callback":                 true,
		"cursor://anysphere/callback":                 true,
		"https://claude.ai:444/api/mcp/auth_callback": false,
		"https://claude.ai/api/mcp/auth_callback?a=b": false,
		"https://claude.ai@evil.example/callback":     false,
		"http://localhost:51234/other":                false,
		"http://localhost.evil.example/callback":      false,
		"https://localhost/callback":                  false,
		"http://user@localhost:51234/callback":        false,
		"cursor://anysphere/other":                    false,
		"":                                            false,
	} {
		if got := client.allowsRedirect(uri); got != want {
			t.Errorf("%q: got %v, want %v", uri, got, want)
		}
	}
	for _, uri := range []string{"javascript:alert(1)", "data:text/html,hi", "http://agent.example/callback", "https:///callback", "/callback", "https://agent.example/#x"} {
		if validRedirectURI(uri) {
			t.Errorf("%q should not register", uri)
		}
	}
}

func TestAgentClientIDs(t *testing.T) {
	s := &Server{key: secretbox.Key("one"), agentClients: newClientDocuments()}
	client, err := s.registerAgentClient(clientMetadata{ClientName: "Desk\u202e  Agent\n", RedirectURIs: []string{"http://localhost/callback"}})
	if err != nil {
		t.Fatal(err)
	}
	if client.Name != "Desk Agent" {
		t.Errorf("name %q", client.Name)
	}
	found, err := s.agentClientByID(t.Context(), client.ID)
	if err != nil || found.Name != client.Name || !found.allowsRedirect("http://localhost:1/callback") {
		t.Fatalf("found %+v, %v", found, err)
	}
	other := &Server{key: secretbox.Key("two"), agentClients: newClientDocuments()}
	if _, err := other.agentClientByID(t.Context(), client.ID); err == nil {
		t.Error("an id from another key should not work")
	}
	// Other sealed values use the same key and must not pass for a client id.
	sealed, err := secretbox.Seal(s.key, `{"r":["https://evil.example/"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.agentClientByID(t.Context(), registeredPrefix+sealed); err == nil {
		t.Error("another sealed value passed for a client id")
	}
	for _, id := range []string{"", "http://agent.example/client.json", "https://agent.example/", "https://a:b@agent.example/c", "https://agent.example/c#d", "https://127.0.0.1/c", "https://[::1]/c", "https://agent.example/" + strings.Repeat("a", 600)} {
		if _, err := s.agentClientByID(t.Context(), id); err == nil {
			t.Errorf("%q should be refused", id)
		}
	}
}

func TestPublicAddress(t *testing.T) {
	for addr, want := range map[string]bool{
		"1.1.1.1": true, "2606:4700::1111": true,
		"127.0.0.1": false, "10.0.0.1": false, "192.168.1.1": false, "169.254.169.254": false, "100.64.0.1": false,
		"0.0.0.0": false, "::1": false, "fd00::1": false, "fe80::1": false, "::ffff:10.0.0.1": false, "64:ff9b::a00:1": false, "2002:a00:1::": false,
	} {
		if got := publicAddress(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s: got %v, want %v", addr, got, want)
		}
	}
}
