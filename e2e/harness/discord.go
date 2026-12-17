package harness

import "github.com/BoxingOctopusCreative/SquirrelBot/internal/discordmock"

func newDiscord(access, guest, refresh string) *discordmock.Server {
	mock := discordmock.New()
	mock.SetOAuth(access, refresh)
	mock.AddToken(access, ownerUser(), []discordmock.UserGuild{
		{ID: GuildID, Name: GuildName, Owner: true, Permissions: "32"},
		{ID: HollowGuildID, Name: "Hollow", Owner: true, Permissions: "32"},
	})
	mock.AddToken(guest, guestUser(), []discordmock.UserGuild{
		{ID: GuildID, Name: GuildName, Owner: false, Permissions: "0"},
	})
	seedGuild(mock, defaultGuild)
	return mock
}
