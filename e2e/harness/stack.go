package harness

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/api"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/config"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/db"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discord"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/secretbox"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Options selects where the API listens and which origin the browser uses.
// PublicURL defaults to the listen address. The dashboard dev server sets
// PublicURL to its own origin so same-origin checks match the browser.
type Options struct {
	Addr      string
	PublicURL string
}

// Stack is a migrated database, a Discord stand-in, and the HTTP API.
type Stack struct {
	BaseURL     string
	Origin      string
	Cookie      string
	GuestCookie string
	Bot         *discord.Bot
	Discord     *discordmock.Server
	pool        *pgxpool.Pool
	close       func()
}

// Start boots the stack. Close drops the database.
func Start(ctx context.Context, opt Options) (*Stack, error) {
	dbName, appURL, admin, err := openDatabase(ctx)
	if err != nil {
		return nil, err
	}
	stack := &Stack{}
	var cleanups []func()
	fail := func(err error) (*Stack, error) {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
		_ = dropDatabase(context.Background(), admin, dbName)
		return nil, err
	}
	pool, err := db.Connect(ctx, appURL)
	if err != nil {
		return fail(err)
	}
	cleanups = append(cleanups, func() { pool.Close() })
	if err := db.Migrate(ctx, pool); err != nil {
		return fail(err)
	}
	st := store.New(pool)
	if err := st.EnsureGuild(ctx, GuildID, GuildName, ""); err != nil {
		return fail(err)
	}
	creds, err := newCredentials()
	if err != nil {
		return fail(err)
	}
	if err := seedSessions(ctx, st, creds); err != nil {
		return fail(err)
	}

	fake := newDiscord(creds.access, creds.guest, creds.refresh)
	discordServer := http.Server{Handler: fake}
	discordLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fail(err)
	}
	go discordServer.Serve(discordLn)
	cleanups = append(cleanups, func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = discordServer.Shutdown(shutdownCtx)
	})
	dest, err := url.Parse("http://" + discordLn.Addr().String())
	if err != nil {
		return fail(err)
	}
	transport := discordmock.NewTransport(nil, dest)
	client := &http.Client{Timeout: 15 * time.Second, Transport: transport}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	bot, err := discord.New(creds.botToken, st, log)
	if err != nil {
		return fail(err)
	}
	bot.SetReady(true)
	session := bot.Session()
	session.Client = &http.Client{Timeout: 15 * time.Second, Transport: transport}
	session.State.User = &discordgo.User{ID: BotUserID, Username: "squirrelbot", Bot: true}

	addr := opt.Addr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fail(err)
	}
	publicURL := opt.PublicURL
	if publicURL == "" {
		publicURL = "http://" + ln.Addr().String()
	}
	server := api.New(config.Config{
		PublicURL:           publicURL,
		SessionSecret:       creds.session,
		DiscordClientID:     "e2e-client",
		DiscordClientSecret: creds.clientSecret,
		DiscordToken:        creds.botToken,
		WebDir:              "missing",
	}, st, bot, log)
	server.SetHTTPClient(client)
	go func() {
		if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("e2e api", "err", err)
		}
	}()
	base := "http://" + ln.Addr().String()
	if err := waitHealthy(ctx, base); err != nil {
		_ = server.Shutdown()
		return fail(err)
	}
	stack.BaseURL = base
	stack.Origin = config.Config{PublicURL: publicURL}.Origin()
	stack.Cookie = SessionID
	stack.GuestCookie = GuestSessionID
	stack.Bot = bot
	stack.Discord = fake
	stack.pool = pool
	var poolRef *pgxpool.Pool = pool
	stack.close = func() {
		_ = server.Shutdown()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = discordServer.Shutdown(shutdownCtx)
		poolRef.Close()
		_ = dropDatabase(context.Background(), admin, dbName)
	}
	return stack, nil
}

// MakePurgeDue moves a saved schedule into the past so a test can run one wipe.
func (s *Stack) MakePurgeDue(ctx context.Context, guildID, channelID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE channel_purges
		SET next_run_at = now() - interval '1 minute', status = 'scheduled', cursor_id = ''
		WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("no purge schedule")
	}
	return nil
}

// InterruptPurge leaves a schedule mid-wipe, as if the bot stopped after it
// deleted every message newer than cursor.
func (s *Stack) InterruptPurge(ctx context.Context, guildID, channelID, cursor string, removed int) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE channel_purges
		SET status = 'running', generation = generation + 1, cursor_id = $3, removed_count = $4, updated_at = now()
		WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID, cursor, removed)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("no purge schedule")
	}
	return nil
}

// MakeExpiryDue moves a message lifetime's next sweep into the past.
func (s *Stack) MakeExpiryDue(ctx context.Context, guildID, channelID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE channel_expiries SET next_sweep_at = now() - interval '1 minute'
		WHERE guild_id = $1 AND channel_id = $2`, guildID, channelID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("no message lifetime")
	}
	return nil
}

// MakeSelfDestructsDue runs out every post timer in a channel.
func (s *Stack) MakeSelfDestructsDue(ctx context.Context, channelID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE self_destruct_posts SET delete_at = now() - interval '1 minute' WHERE channel_id = $1`, channelID)
	return err
}

// MakeBacklogDue runs out the timer on posts that were in a channel before self-destruct.
func (s *Stack) MakeBacklogDue(ctx context.Context, guildID, channelID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE self_destruct_channels SET backlog_at = now() - interval '1 minute'
		WHERE guild_id = $1 AND channel_id = $2 AND backlog_at IS NOT NULL`, guildID, channelID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("no self-destruct backlog")
	}
	return nil
}

// Restart runs the recovery the bot does at startup.
func (s *Stack) Restart(ctx context.Context) error {
	return store.New(s.pool).RecoverStuckWork(ctx)
}

// Close stops the API and drops the database.
func (s *Stack) Close() {
	if s != nil && s.close != nil {
		s.close()
	}
}

type credentials struct {
	session      string
	access       string
	guest        string
	refresh      string
	clientSecret string
	botToken     string
}

func newCredentials() (credentials, error) {
	values := make([]string, 6)
	for i := range values {
		raw := make([]byte, 24)
		if _, err := rand.Read(raw); err != nil {
			return credentials{}, err
		}
		values[i] = hex.EncodeToString(raw)
	}
	return credentials{
		session: values[0], access: values[1], guest: values[2],
		refresh: values[3], clientSecret: values[4], botToken: values[5],
	}, nil
}

func seedSessions(ctx context.Context, st *store.Store, creds credentials) error {
	key := secretbox.Key(creds.session)
	access, err := secretbox.Seal(key, creds.access)
	if err != nil {
		return err
	}
	refresh, err := secretbox.Seal(key, creds.refresh)
	if err != nil {
		return err
	}
	guestAccess, err := secretbox.Seal(key, creds.guest)
	if err != nil {
		return err
	}
	now := time.Now()
	sessions := []store.Session{
		{
			ID: SessionID, UserID: UserID, Username: UserName,
			AccessToken: access, RefreshToken: refresh,
			TokenExpiresAt: now.Add(time.Hour), ExpiresAt: now.Add(14 * 24 * time.Hour),
		},
		{
			ID: GuestSessionID, UserID: GuestUserID, Username: "Guest",
			AccessToken: guestAccess, RefreshToken: refresh,
			TokenExpiresAt: now.Add(time.Hour), ExpiresAt: now.Add(14 * 24 * time.Hour),
		},
	}
	for _, session := range sessions {
		if err := st.SaveSession(ctx, session); err != nil {
			return fmt.Errorf("save session: %w", err)
		}
	}
	return nil
}

func waitHealthy(ctx context.Context, base string) error {
	deadline := time.Now().Add(5 * time.Second)
	var last error
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/healthz", nil)
		if err != nil {
			return err
		}
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
			last = fmt.Errorf("health status %d", res.StatusCode)
		} else {
			last = err
		}
		time.Sleep(20 * time.Millisecond)
	}
	if last == nil {
		last = errors.New("api did not start")
	}
	return last
}
