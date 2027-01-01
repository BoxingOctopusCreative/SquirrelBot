package discord

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

const (
	colorCopper  = 0xD08A4A
	colorFoxfire = 0x7DCEA0
	colorBerry   = 0xE15D52
	colorMist    = 0x8E99AE
)

type Bot struct {
	session   *discordgo.Session
	store     *store.Store
	log       *slog.Logger
	ready     atomic.Bool
	spam      *spamTracker
	muted     *recentIDs
	refused   *recentIDs
	xp        *xpGrants
	voices    *voiceRoster
	automodAI automodClassifier
	seen      *seenInteractions
	setups    *setupCache
	once      sync.Once

	releases         releaseFeed
	nextReleaseCheck time.Time
}

func New(token string, st *store.Store, log *slog.Logger) (*Bot, error) {
	if !strings.HasPrefix(token, "Bot ") {
		token = "Bot " + token
	}
	session, err := discordgo.New(token)
	if err != nil {
		return nil, err
	}
	ignoreUnknownComponentLogs()
	session.Identify.Intents = discordgo.IntentGuilds |
		discordgo.IntentGuildMembers |
		discordgo.IntentGuildModeration |
		discordgo.IntentGuildMessages |
		discordgo.IntentGuildMessageReactions |
		discordgo.IntentGuildVoiceStates |
		discordgo.IntentMessageContent
	session.State.MaxMessageCount = 80
	session.State.TrackMembers = false
	session.State.TrackPresences = false
	session.State.TrackVoice = false
	session.State.TrackEmojis = false
	session.State.TrackStickers = false
	session.State.TrackThreadMembers = false

	bot := &Bot{
		session: session,
		store:   st,
		log:     log,
		spam:    newSpamTracker(),
		muted:   newRecentIDs(),
		refused: newRecentIDs(),
		xp:      newXPGrants(),
		voices:  newVoiceRoster(),
		seen:    newSeenInteractions(),
		setups:  &setupCache{items: map[string]*setupLoad{}},
	}
	// With SyncEvents off, discordgo runs every handler on its own goroutine, so a slow
	// handler never holds the gateway read loop. Nothing recovers a panic there, though,
	// and one would end the process, dashboard included, so each handler goes through handle.
	session.SyncEvents = false
	session.AddHandler(handle(bot, "ready", bot.onReady))
	session.AddHandler(handle(bot, "guild create", bot.onGuildCreate))
	session.AddHandler(handle(bot, "interaction", bot.onInteraction))
	session.AddHandler(handle(bot, "gateway", bot.onGatewayEvent))
	session.AddHandler(handle(bot, "setup change", bot.onSetupChange))
	session.AddHandler(handle(bot, "message", bot.onMessage))
	session.AddHandler(handle(bot, "member join", bot.onJoin))
	session.AddHandler(handle(bot, "member leave", bot.onLeave))
	session.AddHandler(handle(bot, "member update", bot.onMemberUpdate))
	session.AddHandler(handle(bot, "message delete", bot.onDelete))
	session.AddHandler(handle(bot, "message edit", bot.onEdit))
	session.AddHandler(handle(bot, "bulk delete", bot.onBulkDelete))
	session.AddHandler(handle(bot, "ban", bot.onBan))
	session.AddHandler(handle(bot, "reaction add", bot.onReactionAdd))
	session.AddHandler(handle(bot, "reaction remove", bot.onReactionRemove))
	session.AddHandler(handle(bot, "reaction remove all", bot.onReactionRemoveAll))
	session.AddHandler(handle(bot, "voice state", bot.onVoiceState))
	session.AddHandler(handle(bot, "channel update", bot.onChannelUpdate))
	session.AddHandler(handle(bot, "channel create", bot.onChannelCreate))
	session.AddHandler(handle(bot, "channel delete", bot.onChannelDelete))
	session.AddHandler(handle(bot, "role delete", bot.onRoleDelete))
	return bot, nil
}

// handle wraps a discordgo handler so a panic is logged instead of ending the process.
// The wrapper keeps the handler's exact func type, which AddHandler switches on.
func handle[E any](b *Bot, name string, fn func(*discordgo.Session, E)) func(*discordgo.Session, E) {
	return func(s *discordgo.Session, event E) {
		defer b.recoverPanic(name)
		fn(s, event)
	}
}

// recoverPanic logs a recovered panic with its stack. Call it deferred.
func (b *Bot) recoverPanic(name string) {
	if recovered := recover(); recovered != nil {
		b.log.Error(name+" panic", "recover", fmt.Sprint(recovered), "stack", string(debug.Stack()))
	}
}

func ignoreUnknownComponentLogs() {
	discordgo.Logger = func(level, caller int, format string, args ...interface{}) {
		msg := fmt.Sprintf(format, args...)
		if strings.Contains(msg, "unknown component type") {
			return
		}
		pc, file, line, _ := runtime.Caller(caller + 1)
		parts := strings.Split(file, "/")
		file = parts[len(parts)-1]
		name := runtime.FuncForPC(pc).Name()
		names := strings.Split(name, ".")
		name = names[len(names)-1]
		log.Printf("[DG%d] %s:%d:%s() %s\n", level, file, line, name, msg)
	}
}

// goSafe starts fn on its own goroutine and logs a panic instead of ending the process.
func (b *Bot) goSafe(name string, fn func()) {
	go func() {
		defer b.recoverPanic(name)
		fn()
	}()
}

func (b *Bot) Open() error { return b.session.Open() }

func (b *Bot) Close() error { return b.session.Close() }

func (b *Bot) Ready() bool { return b.ready.Load() }

// SetReady records whether the gateway is connected.
// The ready event sets this during a normal run. Tests set it when Discord is stubbed.
func (b *Bot) SetReady(ready bool) { b.ready.Store(ready) }

// SetAutomodAI attaches the classifier for AI-augmented auto-moderation.
// Nil leaves that check off. Set it before the gateway opens.
func (b *Bot) SetAutomodAI(c automodClassifier) {
	b.automodAI = c
}

// AutomodAIEnabled reports whether the process can classify messages.
func (b *Bot) AutomodAIEnabled() bool {
	return b != nil && b.automodAI != nil
}

func (b *Bot) Session() *discordgo.Session { return b.session }

// HandleInteraction runs one slash command, button, or modal through the bot session.
func (b *Bot) HandleInteraction(i *discordgo.InteractionCreate) {
	b.onInteraction(b.session, i)
}

// HandleGatewayEvent runs one raw gateway payload through the bot session.
func (b *Bot) HandleGatewayEvent(event *discordgo.Event) {
	b.onGatewayEvent(b.session, event)
}

// HandleMessageDelete runs the delete handler for one message.
func (b *Bot) HandleMessageDelete(event *discordgo.MessageDelete) {
	b.onDelete(b.session, event)
}

// HandleMessage runs custom commands and automod for one message.
func (b *Bot) HandleMessage(m *discordgo.MessageCreate) {
	b.onMessage(b.session, m)
}

// HandleReactionAdd runs reaction roles and the starboard for one added reaction.
func (b *Bot) HandleReactionAdd(event *discordgo.MessageReactionAdd) {
	b.onReactionAdd(b.session, event)
}

// HandleReactionRemove runs reaction roles and the starboard for one removed reaction.
func (b *Bot) HandleReactionRemove(event *discordgo.MessageReactionRemove) {
	b.onReactionRemove(b.session, event)
}

// HandleMemberRemove runs the leave message and member-leave log for one departure.
func (b *Bot) HandleMemberRemove(event *discordgo.GuildMemberRemove) {
	b.onLeave(b.session, event)
}

// HandleMemberAdd runs the join handler for one member.
func (b *Bot) HandleMemberAdd(event *discordgo.GuildMemberAdd) {
	b.onJoin(b.session, event)
}

// HandleMemberUpdate runs the handler for a member whose roles changed.
func (b *Bot) HandleMemberUpdate(event *discordgo.GuildMemberUpdate) {
	b.onMemberUpdate(b.session, event)
}

// HandleChannelCreate runs the handler for a new channel.
func (b *Bot) HandleChannelCreate(event *discordgo.ChannelCreate) {
	b.onChannelCreate(b.session, event)
}

// HandleChannelUpdate runs the handler for a changed channel.
func (b *Bot) HandleChannelUpdate(event *discordgo.ChannelUpdate) {
	b.onChannelUpdate(b.session, event)
}

// HandleChannelDelete runs the handler for a deleted channel.
func (b *Bot) HandleChannelDelete(event *discordgo.ChannelDelete) {
	b.onChannelDelete(b.session, event)
}

// HandleRoleDelete runs the handler for a deleted role.
func (b *Bot) HandleRoleDelete(event *discordgo.GuildRoleDelete) {
	b.onRoleDelete(b.session, event)
}

func (b *Bot) registerCommands(s *discordgo.Session, appID string) error {
	body, err := commandPayload()
	if err != nil {
		return err
	}
	endpoint := discordgo.EndpointApplicationGlobalCommands(appID)
	_, err = s.RequestWithBucketID("PUT", endpoint, json.RawMessage(body), endpoint)
	return err
}

func (b *Bot) onReady(s *discordgo.Session, r *discordgo.Ready) {
	b.ready.Store(true)
	b.goSafe("restore intro buttons", func() { b.RestoreIntroButtons(context.Background()) })
	b.goSafe("restore confession buttons", func() { b.RestoreConfessionButtons(context.Background()) })
	// Anything may have changed while the bot was away.
	b.goSafe("queue mutes", func() {
		if err := b.store.RecheckMutes(context.Background(), ""); err != nil {
			b.log.Error("queue mutes", "err", err)
		}
	})
	b.once.Do(func() {
		if err := b.registerCommands(s, r.User.ID); err != nil {
			b.log.Error("register commands", "err", err)
		} else {
			b.log.Info("registered slash commands")
		}
	})
}

func (b *Bot) onGuildCreate(s *discordgo.Session, g *discordgo.GuildCreate) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := b.store.EnsureGuild(ctx, g.ID, g.Name, g.Icon); err != nil {
		b.log.Error("ensure guild", "guild", g.ID, "err", err)
	}
	if g.Guild != nil {
		b.seedVoice(g.VoiceStates)
	}
}

func (b *Bot) RememberGuild(ctx context.Context, guildID string) error {
	if b == nil || !domain.ValidSnowflake(guildID) {
		return nil
	}
	guild, err := b.session.Guild(guildID, discordgo.WithContext(ctx))
	if err != nil {
		return err
	}
	return b.store.EnsureGuild(ctx, guild.ID, guild.Name, guild.Icon)
}

func (b *Bot) touchGuild(ctx context.Context, guildID string) (store.Guild, error) {
	name, icon := "", ""
	if g, err := b.session.State.Guild(guildID); err == nil && g != nil {
		name, icon = g.Name, g.Icon
	}
	if err := b.store.EnsureGuild(ctx, guildID, name, icon); err != nil {
		return store.Guild{}, err
	}
	return b.store.GetGuild(ctx, guildID)
}

func (b *Bot) guildName(guildID string) string {
	if g, err := b.session.State.Guild(guildID); err == nil && g != nil && g.Name != "" {
		return g.Name
	}
	return "this server"
}
