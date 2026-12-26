package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

const (
	// setupFresh is how long checks share one look at a server. A change that Discord
	// announces ends it sooner.
	setupFresh = 30 * time.Second
	// setupCheckTimeout answers before an agent's app gives up, which can be after a minute.
	setupCheckTimeout = 30 * time.Second
)

// guildSetup is what every setup check needs to know about a server.
type guildSetup struct {
	channels []*discordgo.Channel
	roles    []*discordgo.Role
	member   *discordgo.Member
}

// setupCache lets checks share their requests. An agent often checks every feature at once,
// and discordgo waits out Discord's rate limits without saying so.
type setupCache struct {
	mu    sync.Mutex
	items map[string]*setupLoad
}

// setupLoad is one look at a server. found and err are set once done is closed.
type setupLoad struct {
	done  chan struct{}
	found guildSetup
	err   error
}

func (c *setupCache) forget(guildID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, guildID)
}

// drop forgets this load, unless a newer one has replaced it.
func (c *setupCache) drop(guildID string, load *setupLoad) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.items[guildID] == load {
		delete(c.items, guildID)
	}
}

// ForgetSetup makes the next check look at the server again.
func (b *Bot) ForgetSetup(guildID string) { b.setups.forget(guildID) }

// guildSetup joins a look at the server that is under way or recent, or starts one. The look
// goes on when ctx ends, so a retry can use it.
func (b *Bot) guildSetup(ctx context.Context, guildID string) (guildSetup, error) {
	b.setups.mu.Lock()
	load := b.setups.items[guildID]
	if load == nil {
		load = &setupLoad{done: make(chan struct{}), err: errors.New("look at the server: stopped early")}
		b.setups.items[guildID] = load
		b.goSafe("guild setup", func() {
			defer func() {
				if load.err != nil {
					b.setups.drop(guildID, load)
				} else {
					time.AfterFunc(setupFresh, func() { b.setups.drop(guildID, load) })
				}
				close(load.done)
			}()
			load.found, load.err = b.readGuildSetup(guildID)
		})
	}
	b.setups.mu.Unlock()
	select {
	case <-load.done:
		return load.found, load.err
	case <-ctx.Done():
		return guildSetup{}, ctx.Err()
	}
}

func (b *Bot) readGuildSetup(guildID string) (guildSetup, error) {
	channels, err := b.session.GuildChannels(guildID)
	if err != nil {
		return guildSetup{}, fmt.Errorf("read channels: %w", err)
	}
	roles, err := b.session.GuildRoles(guildID)
	if err != nil {
		return guildSetup{}, fmt.Errorf("read roles: %w", err)
	}
	member, err := b.session.GuildMember(guildID, b.session.State.User.ID)
	if err != nil {
		return guildSetup{}, fmt.Errorf("read own roles: %w", err)
	}
	return guildSetup{channels: channels, roles: roles, member: member}, nil
}

// onSetupChange forgets a server when Discord says its channels, its roles, or the bot's own
// roles changed.
func (b *Bot) onSetupChange(s *discordgo.Session, event *discordgo.Event) {
	if event == nil || s.State.User == nil {
		return
	}
	if guildID := changedSetup(event.Type, event.RawData, s.State.User.ID); guildID != "" {
		b.ForgetSetup(guildID)
	}
}

// changedSetup returns the server whose setup an event changed, or "".
func changedSetup(kind string, raw json.RawMessage, selfID string) string {
	switch {
	case kind == "CHANNEL_CREATE", kind == "CHANNEL_UPDATE", kind == "CHANNEL_DELETE":
	case strings.HasPrefix(kind, "GUILD_ROLE_"):
	case kind == "GUILD_MEMBER_UPDATE":
	default:
		return ""
	}
	var data struct {
		GuildID string `json:"guild_id"`
		User    struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if json.Unmarshal(raw, &data) != nil || (kind == "GUILD_MEMBER_UPDATE" && data.User.ID != selfID) {
		return ""
	}
	return data.GuildID
}
