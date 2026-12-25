package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/secretbox"
)

const (
	maxClientDocument  = 64 << 10
	maxRedirectURIs    = 10
	maxRedirectURI     = 512
	maxClientName      = 60
	clientDocumentTTL  = time.Hour
	clientDocumentHeld = 200
	registeredPrefix   = "sbc_"
	registeredKind     = "mcp-client"
)

// agentClient is an app that wants to connect to the MCP server, such as Claude.
type agentClient struct {
	ID           string
	Name         string
	RedirectURIs []string
	// Host is the site that published the client's metadata. It is empty for an app that
	// registered itself, because nothing proves who that app is.
	Host string
}

type clientMetadata struct {
	ClientID     string   `json:"client_id"`
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

// registeredClient is what a self-registered client id carries. The id is sealed, so the
// server recognizes its own ids without saving a row for every app that asks.
type registeredClient struct {
	Kind         string   `json:"k"`
	Name         string   `json:"n"`
	RedirectURIs []string `json:"r"`
}

func (s *Server) registerAgentClient(meta clientMetadata) (agentClient, error) {
	if err := checkRedirectURIs(meta.RedirectURIs); err != nil {
		return agentClient{}, err
	}
	name := cleanClientName(meta.ClientName)
	raw, err := json.Marshal(registeredClient{Kind: registeredKind, Name: name, RedirectURIs: meta.RedirectURIs})
	if err != nil {
		return agentClient{}, err
	}
	sealed, err := secretbox.Seal(s.key, string(raw))
	if err != nil {
		return agentClient{}, err
	}
	return agentClient{ID: registeredPrefix + sealed, Name: name, RedirectURIs: meta.RedirectURIs}, nil
}

// agentClientByID resolves a client id: the URL of a metadata document, or an id from
// registerAgentClient.
func (s *Server) agentClientByID(ctx context.Context, id string) (agentClient, error) {
	if sealed, ok := strings.CutPrefix(id, registeredPrefix); ok {
		raw, err := secretbox.Open(s.key, sealed)
		if err != nil {
			return agentClient{}, errors.New("unknown client")
		}
		var saved registeredClient
		if err := json.Unmarshal([]byte(raw), &saved); err != nil || saved.Kind != registeredKind {
			return agentClient{}, errors.New("unknown client")
		}
		return agentClient{ID: id, Name: saved.Name, RedirectURIs: saved.RedirectURIs}, nil
	}
	return s.agentClients.get(ctx, id)
}

// clientDocuments fetches and remembers client metadata documents. The person who starts a
// sign-in picks the URL, so the fetch is held to public addresses and a small answer.
type clientDocuments struct {
	client *http.Client
	slots  chan struct{}
	mu     sync.Mutex
	items  map[string]clientDocument
}

type clientDocument struct {
	client  agentClient
	expires time.Time
}

func newClientDocuments() *clientDocuments {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: publicAddressOnly}
	return &clientDocuments{
		client: &http.Client{
			Timeout: 5 * time.Second,
			// No proxy from the environment: the address check has to see the real destination.
			Transport:     &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second, DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		slots: make(chan struct{}, 8),
		items: map[string]clientDocument{},
	}
}

func (d *clientDocuments) get(ctx context.Context, id string) (agentClient, error) {
	location, err := clientDocumentURL(id)
	if err != nil {
		return agentClient{}, err
	}
	d.mu.Lock()
	held, ok := d.items[id]
	d.mu.Unlock()
	if ok && time.Now().Before(held.expires) {
		return held.client, nil
	}
	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	default:
		return agentClient{}, errors.New("too many sign-ins at once")
	}
	client, err := d.fetch(ctx, id, location)
	if err != nil {
		return agentClient{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.items) >= clientDocumentHeld {
		d.items = map[string]clientDocument{}
	}
	d.items[id] = clientDocument{client: client, expires: time.Now().Add(clientDocumentTTL)}
	return client, nil
}

func (d *clientDocuments) fetch(ctx context.Context, id string, location *url.URL) (agentClient, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, id, nil)
	if err != nil {
		return agentClient{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "SquirrelBot (https://github.com/BoxingOctopusCreative/SquirrelBot)")
	res, err := d.client.Do(req)
	if err != nil {
		return agentClient{}, fmt.Errorf("client metadata: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return agentClient{}, fmt.Errorf("client metadata status %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxClientDocument+1))
	if err != nil {
		return agentClient{}, fmt.Errorf("client metadata: %w", err)
	}
	if len(body) > maxClientDocument {
		return agentClient{}, errors.New("client metadata is too long")
	}
	var meta clientMetadata
	if err := json.Unmarshal(body, &meta); err != nil {
		return agentClient{}, fmt.Errorf("client metadata: %w", err)
	}
	if meta.ClientID != id {
		return agentClient{}, errors.New("client metadata names another client")
	}
	if err := checkRedirectURIs(meta.RedirectURIs); err != nil {
		return agentClient{}, err
	}
	return agentClient{ID: id, Name: cleanClientName(meta.ClientName), RedirectURIs: meta.RedirectURIs, Host: location.Host}, nil
}

func clientDocumentURL(id string) (*url.URL, error) {
	location, err := url.Parse(id)
	if err != nil || len(id) > maxRedirectURI || location.Scheme != "https" || location.Hostname() == "" ||
		location.User != nil || strings.Contains(id, "#") || strings.Trim(location.Path, "/") == "" {
		return nil, errors.New("unknown client")
	}
	return location, nil
}

// publicAddressOnly refuses a connection to this machine or its private network. It runs
// after the name is resolved, so a public name for a private address is refused too.
func publicAddressOnly(_, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !publicAddress(target.Addr()) {
		return errors.New("client metadata is not on a public address")
	}
	return nil
}

var reservedNetworks = func() []netip.Prefix {
	var out []netip.Prefix
	for _, raw := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		// These carry an IPv4 address inside, which could be a private one.
		"64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "2001::/32",
	} {
		out = append(out, netip.MustParsePrefix(raw))
	}
	return out
}()

func publicAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	for _, network := range reservedNetworks {
		if network.Contains(addr) {
			return false
		}
	}
	return true
}

func checkRedirectURIs(uris []string) error {
	if len(uris) == 0 || len(uris) > maxRedirectURIs {
		return errors.New("send 1 to 10 redirect_uris")
	}
	for _, uri := range uris {
		if !validRedirectURI(uri) {
			return errors.New("a redirect_uri is not allowed")
		}
	}
	return nil
}

// validRedirectURI allows https, http on the person's own computer, and an app's own scheme.
func validRedirectURI(raw string) bool {
	uri, err := url.Parse(raw)
	if err != nil || len(raw) > maxRedirectURI || uri.User != nil || strings.Contains(raw, "#") {
		return false
	}
	switch uri.Scheme {
	case "":
		return false
	case "https":
		return uri.Hostname() != ""
	case "http":
		return loopbackHost(uri.Hostname())
	case "javascript", "data", "vbscript", "file", "blob", "about", "ftp", "ws", "wss", "view-source":
		return false
	}
	return true
}

func loopbackHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// allowsRedirect matches exactly, except that an app on the person's own computer may use
// any port, since it picks a free one each time.
func (c agentClient) allowsRedirect(raw string) bool {
	if !validRedirectURI(raw) {
		return false
	}
	asked, err := url.Parse(raw)
	if err != nil {
		return false
	}
	for _, saved := range c.RedirectURIs {
		if saved == raw {
			return true
		}
		known, err := url.Parse(saved)
		if err != nil || known.Scheme != "http" || asked.Scheme != "http" {
			continue
		}
		if loopbackHost(known.Hostname()) && known.Hostname() == asked.Hostname() &&
			known.EscapedPath() == asked.EscapedPath() && known.RawQuery == asked.RawQuery {
			return true
		}
	}
	return false
}

func cleanClientName(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		// Hidden characters, such as a direction override, could disguise a name.
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, ""))), " ")
	if name == "" {
		return "An AI agent"
	}
	if utf8.RuneCountInString(name) > maxClientName {
		name = string([]rune(name)[:maxClientName])
	}
	return name
}
