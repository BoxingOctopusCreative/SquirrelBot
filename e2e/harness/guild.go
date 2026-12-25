package harness

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/secretbox"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
)

// Guild is one Discord server in the mock, with the same channels, roles,
// emoji and members as the default guild but ids of its own. A test that
// takes a fresh Guild can't see or disturb what other tests saved.
type Guild struct {
	ID                string
	Name              string
	GeneralChannelID  string
	AnnounceChannelID string
	MemberRoleID      string
	ModRoleID         string
	AdminRoleID       string
	BotRoleID         string
	EmojiID           string

	// Cookie signs in as UserID, who owns the guild. GuestCookie signs in as
	// GuestUserID, who holds only MemberRoleID. Each guild has its own
	// sessions, so the API's per-session guild cache stays separate too.
	Cookie      string
	GuestCookie string

	owner, guest string
}

// DiscordAnswers makes the next Discord sign-ins those of g's owner, or of its guest.
// Call the result to go back to the default guild's owner.
func (s *Stack) DiscordAnswers(g *Guild, guest bool) (restore func()) {
	access := g.owner
	if guest {
		access = g.guest
	}
	s.Discord.SetOAuth(access, "refresh")
	return func() { s.Discord.SetOAuth(s.access, s.refresh) }
}

// defaultGuild is the fixed guild Start seeds. The dashboard specs use it by name.
var defaultGuild = Guild{
	ID: GuildID, Name: GuildName,
	GeneralChannelID: GeneralChannelID, AnnounceChannelID: AnnounceChannelID,
	MemberRoleID: MemberRoleID, ModRoleID: ModRoleID, AdminRoleID: AdminRoleID,
	BotRoleID: BotRoleID, EmojiID: EmojiID,
	Cookie: SessionID, GuestCookie: GuestSessionID,
}

const (
	// invitePermissions is what the bot asks for when someone adds it to a server.
	invitePermissions = 1391905205334
	// everyonePermissions is View Channel, Send Messages, and Read Message History.
	everyonePermissions = 1<<10 | 1<<11 | 1<<16
)

// Fresh guild ids count up from here. They stay valid snowflakes and well
// clear of the fixed fixture ids.
const guildIDBase = 7_000_000_000_000_000_000

var guildSeq atomic.Int64

// NewGuild adds a fresh guild to the mock and the database and signs its
// owner and guest in.
func (s *Stack) NewGuild(ctx context.Context) (*Guild, error) {
	n := guildSeq.Add(1)
	id := func(k int64) string { return strconv.FormatInt(guildIDBase+n*100+k, 10) }
	g := &Guild{
		ID: id(0), Name: GuildName,
		GeneralChannelID: id(1), AnnounceChannelID: id(2),
		MemberRoleID: id(11), ModRoleID: id(12), AdminRoleID: id(13), BotRoleID: id(14),
		EmojiID:     id(21),
		Cookie:      fmt.Sprintf("e2e-session-%d", n),
		GuestCookie: fmt.Sprintf("e2e-guest-%d", n),
	}
	if err := s.store.EnsureGuild(ctx, g.ID, g.Name, ""); err != nil {
		return nil, err
	}
	creds, err := newCredentials()
	if err != nil {
		return nil, err
	}
	g.owner, g.guest = creds.access, creds.guest
	s.Discord.AddToken(creds.access, ownerUser(), []discordmock.UserGuild{
		{ID: g.ID, Name: g.Name, Owner: true, Permissions: "32"},
	})
	s.Discord.AddToken(creds.guest, guestUser(), []discordmock.UserGuild{
		{ID: g.ID, Name: g.Name, Owner: false, Permissions: "0"},
	})
	seedGuild(s.Discord, *g)
	if err := saveSessions(ctx, s.store, s.sessionKey, creds.refresh, []sessionSeed{
		{id: g.Cookie, userID: UserID, username: UserName, access: creds.access},
		{id: g.GuestCookie, userID: GuestUserID, username: "Guest", access: creds.guest},
	}); err != nil {
		return nil, err
	}
	return g, nil
}

func ownerUser() discordmock.User {
	return discordmock.User{ID: UserID, Username: "acorn", GlobalName: UserName}
}

func guestUser() discordmock.User {
	return discordmock.User{ID: GuestUserID, Username: "guest", GlobalName: "Guest"}
}

// seedGuild adds g's roles, channels, emoji and members to the mock.
func seedGuild(mock *discordmock.Server, g Guild) {
	mock.AddGuild(g.ID, g.Name, OwnerID)
	mock.AddRole(g.ID, g.ID, "@everyone", 0, false)
	mock.AddRole(g.ID, g.MemberRoleID, "Members", 10, false)
	mock.AddRole(g.ID, g.ModRoleID, "Mods", 20, false)
	mock.AddRole(g.ID, g.AdminRoleID, "Admins", 30, false)
	mock.AddRole(g.ID, g.BotRoleID, "SquirrelBot", 50, true)
	mock.SetRolePermissions(g.ID, g.ID, everyonePermissions)
	mock.SetRolePermissions(g.ID, g.BotRoleID, invitePermissions)
	mock.AddChannel(g.ID, g.GeneralChannelID, "general", 0)
	mock.AddChannel(g.ID, g.AnnounceChannelID, "announcements", 0)
	mock.AddEmoji(g.ID, g.EmojiID, "acorn", false)
	mock.AddMember(g.ID, discordmock.Member{
		ID: UserID, Username: "acorn", GlobalName: UserName, Roles: []string{g.AdminRoleID},
	})
	mock.AddMember(g.ID, discordmock.Member{
		ID: GuestUserID, Username: "guest", GlobalName: "Guest", Roles: []string{g.MemberRoleID},
	})
	mock.AddMember(g.ID, discordmock.Member{
		ID: TargetUserID, Username: TargetUsername, GlobalName: TargetName, Nick: TargetName, Roles: []string{g.MemberRoleID},
	})
	mock.AddMember(g.ID, discordmock.Member{
		ID: BotUserID, Username: "squirrelbot", GlobalName: "squirrelbot", Roles: []string{g.BotRoleID}, Bot: true,
	})
}

type sessionSeed struct {
	id, userID, username, access string
}

func saveSessions(ctx context.Context, st *store.Store, key []byte, refreshToken string, seeds []sessionSeed) error {
	refresh, err := secretbox.Seal(key, refreshToken)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, seed := range seeds {
		access, err := secretbox.Seal(key, seed.access)
		if err != nil {
			return err
		}
		if err := st.SaveSession(ctx, store.Session{
			ID: seed.id, UserID: seed.userID, Username: seed.username,
			AccessToken: access, RefreshToken: refresh,
			TokenExpiresAt: now.Add(time.Hour), ExpiresAt: now.Add(14 * 24 * time.Hour),
		}); err != nil {
			return fmt.Errorf("save session: %w", err)
		}
	}
	return nil
}
