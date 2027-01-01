package discord

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/domain"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/bwmarrin/discordgo"
)

const introDraftTTL = 15 * time.Minute

type introDraft struct {
	answers map[string]string
	page    int
	nonce   string
	expires time.Time
}

var (
	introGuards sync.Map
	introDrafts = struct {
		sync.Mutex
		items map[string]introDraft
	}{items: map[string]introDraft{}}
)

func introGuard(guildID string) *sync.Mutex {
	value, _ := introGuards.LoadOrStore(guildID, &sync.Mutex{})
	return value.(*sync.Mutex)
}

func (b *Bot) introComponent(s *discordgo.Session, i *discordgo.InteractionCreate) {
	action, extra, ok := domain.ParseIntroID(i.MessageComponentData().CustomID)
	if !ok {
		_ = respondEphemeral(s, i, "That button is not an introduction.")
		return
	}
	switch action {
	case "open":
		b.openIntroduction(s, i)
	case "continue":
		b.continueIntroduction(s, i, extra)
	default:
		_ = respondEphemeral(s, i, "That button is not an introduction.")
	}
}

func (b *Bot) openIntroduction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, blanks, err := b.introReady(ctx, i.GuildID)
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	userID := interactionUserID(i)
	if b.mutedIn(ctx, i.GuildID, userID, cfg.ChannelID) {
		_ = respondEphemeral(s, i, "You are muted, so you can't post an introduction right now.")
		return
	}
	pages := domain.IntroductionPages(blanks)
	if len(pages) == 0 {
		if err := b.publishIntroduction(ctx, s, cfg, userID, map[string]string{}); err != nil {
			b.log.Error("post introduction", "guild", i.GuildID, "user", userID, "channel", cfg.ChannelID, "err", err)
			_ = respondEphemeral(s, i, err.Error())
			return
		}
		_ = respondEphemeral(s, i, "Your introduction is posted.")
		return
	}
	setIntroDraft(i.GuildID, userID, introDraft{
		answers: map[string]string{}, page: 0, nonce: newIntroNonce(), expires: time.Now().Add(introDraftTTL),
	})
	if err := s.InteractionRespond(i.Interaction, introModal(0, len(pages), pages[0])); err != nil {
		b.log.Error("open introduction", "guild", i.GuildID, "user", userID, "err", err)
	}
}

func (b *Bot) continueIntroduction(s *discordgo.Session, i *discordgo.InteractionCreate, nonce string) {
	ctx, cancel := contextTimeout()
	defer cancel()
	_, blanks, err := b.introReady(ctx, i.GuildID)
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	userID := interactionUserID(i)
	draft, ok := getIntroDraft(i.GuildID, userID)
	if !ok || draft.nonce != nonce || time.Now().After(draft.expires) {
		_ = respondEphemeral(s, i, "Start again from the button in the channel.")
		return
	}
	pages := domain.IntroductionPages(blanks)
	if draft.page < 0 || draft.page >= len(pages) {
		_ = respondEphemeral(s, i, "Start again from the button in the channel.")
		return
	}
	if err := s.InteractionRespond(i.Interaction, introModal(draft.page, len(pages), pages[draft.page])); err != nil {
		b.log.Error("continue introduction", "guild", i.GuildID, "user", userID, "err", err)
	}
}

func (b *Bot) submitIntroFromGateway(s *discordgo.Session, interaction *discordgo.Interaction, customID string, values map[string]string) {
	i := &discordgo.InteractionCreate{Interaction: interaction}
	action, extra, ok := domain.ParseIntroID(customID)
	if !ok || action != "form" {
		_ = respondEphemeral(s, i, "That form is not an introduction.")
		return
	}
	page, err := strconv.Atoi(extra)
	if err != nil {
		_ = respondEphemeral(s, i, "Start again from the button in the channel.")
		return
	}
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, blanks, err := b.introReady(ctx, i.GuildID)
	if err != nil {
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	userID := interactionUserID(i)
	if b.mutedIn(ctx, i.GuildID, userID, cfg.ChannelID) {
		_ = respondEphemeral(s, i, "You are muted, so you can't post an introduction right now.")
		return
	}
	pages := domain.IntroductionPages(blanks)
	if page < 0 || page >= len(pages) {
		_ = respondEphemeral(s, i, "Start again from the button in the channel.")
		return
	}
	draft, ok := getIntroDraft(i.GuildID, userID)
	if !ok || time.Now().After(draft.expires) || draft.page != page {
		if page != 0 {
			_ = respondEphemeral(s, i, "Start again from the button in the channel.")
			return
		}
		draft = introDraft{answers: map[string]string{}, page: 0, nonce: newIntroNonce(), expires: time.Now().Add(introDraftTTL)}
	}
	for _, blank := range pages[page] {
		value := strings.TrimSpace(values[blank.Name])
		if value == "" {
			_ = respondEphemeral(s, i, "Answer every question.")
			return
		}
		if !blank.Multiline && strings.ContainsAny(value, "\r\n") {
			_ = respondEphemeral(s, i, "Keep that answer on one line.")
			return
		}
		if len([]rune(value)) > domain.MaxIntroductionAnswer {
			_ = respondEphemeral(s, i, "Each answer must be 1 to 1500 characters.")
			return
		}
		draft.answers[blank.Name] = value
	}
	if page+1 < len(pages) {
		draft.page = page + 1
		draft.nonce = newIntroNonce()
		draft.expires = time.Now().Add(introDraftTTL)
		setIntroDraft(i.GuildID, userID, draft)
		if err := b.respondIntroContinue(s, i, draft.nonce); err != nil {
			b.log.Error("introduction continue", "guild", i.GuildID, "user", userID, "err", err)
		}
		return
	}
	clearIntroDraft(i.GuildID, userID)
	if err := b.publishIntroduction(ctx, s, cfg, userID, draft.answers); err != nil {
		b.log.Error("post introduction", "guild", cfg.GuildID, "user", userID, "channel", cfg.ChannelID, "err", err)
		_ = respondEphemeral(s, i, err.Error())
		return
	}
	_ = respondEphemeral(s, i, "Your introduction is posted.")
}

func (b *Bot) publishIntroduction(ctx context.Context, s *discordgo.Session, cfg store.IntroductionConfig, userID string, answers map[string]string) error {
	if !domain.ValidSnowflake(userID) {
		return errors.New("Could not read your username.")
	}
	bio, err := domain.RenderIntroduction(cfg.Template, "<@"+userID+">", answers)
	if err != nil {
		return err
	}
	guard := introGuard(cfg.GuildID)
	guard.Lock()
	defer guard.Unlock()
	guildID := cfg.GuildID
	cfg, err = b.store.GetIntroductionConfig(ctx, guildID)
	if err != nil {
		return b.introPostError(store.IntroductionConfig{GuildID: guildID}, err)
	}
	if !cfg.Enabled || cfg.ChannelID == "" {
		return errors.New("Introductions are closed.")
	}
	bioMessage, err := postChannelMessage(s, cfg.ChannelID, channelMessageBody{
		Content: bio, AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse: []discordgo.AllowedMentionType{}, Users: []string{userID},
		},
	})
	if err != nil {
		return b.introPostError(cfg, err)
	}
	button, err := b.sendIntroButton(s, cfg.ChannelID)
	if err != nil {
		b.deleteOwn(s, cfg.ChannelID, bioMessage.ID)
		return b.introPostError(cfg, err)
	}
	previousButton := cfg.ButtonMessageID
	cfg.ButtonMessageID = button.ID
	if err := b.store.SaveIntroductionConfig(ctx, cfg); err != nil {
		b.deleteOwn(s, cfg.ChannelID, bioMessage.ID)
		b.deleteOwn(s, cfg.ChannelID, button.ID)
		return b.introPostError(cfg, err)
	}
	if previousButton != "" && previousButton != button.ID {
		b.deleteOwn(s, cfg.ChannelID, previousButton)
	}
	if current, ok, err := b.store.GetIntroduction(ctx, cfg.GuildID, userID); err == nil && ok && current.MessageID != "" && current.MessageID != bioMessage.ID {
		b.deleteOwn(s, cfg.ChannelID, current.MessageID)
	}
	if err := b.store.SaveIntroduction(ctx, store.Introduction{GuildID: cfg.GuildID, UserID: userID, MessageID: bioMessage.ID}); err != nil {
		b.log.Error("save introduction", "guild", cfg.GuildID, "user", userID, "channel", cfg.ChannelID, "err", err)
	}
	return nil
}

// SaveIntroductions creates or updates the channel and button, then stores the setting.
// A non-empty next.ChannelID uses that existing channel as it is.
// An empty one keeps SquirrelBot's own channel or creates it.
func (b *Bot) SaveIntroductions(ctx context.Context, next store.IntroductionConfig) (store.IntroductionConfig, error) {
	name, err := domain.IntroductionChannelName(next.ChannelName)
	if err != nil {
		return store.IntroductionConfig{}, err
	}
	if _, err := domain.IntroductionBlanks(next.Template); err != nil {
		return store.IntroductionConfig{}, err
	}
	if next.ChannelID != "" && !domain.ValidSnowflake(next.ChannelID) {
		return store.IntroductionConfig{}, errors.New("Pick a text channel in this server.")
	}
	guard := introGuard(next.GuildID)
	guard.Lock()
	defer guard.Unlock()
	current, err := b.store.GetIntroductionConfig(ctx, next.GuildID)
	if err != nil {
		return store.IntroductionConfig{}, domain.Internal("Could not save introductions.")
	}
	current.ChannelName = name
	current.Template = next.Template
	var staleChannelID, staleButtonID string
	if next.ChannelID != "" && next.ChannelID != current.ChannelID {
		if err := b.checkIntroChannel(next.GuildID, next.ChannelID); err != nil {
			return store.IntroductionConfig{}, err
		}
		staleChannelID, staleButtonID = current.ChannelID, current.ButtonMessageID
		current.ChannelID = next.ChannelID
		current.ChannelPicked = true
		current.ButtonMessageID = ""
	}
	if !next.Enabled {
		if current.ButtonMessageID != "" && current.ChannelID != "" {
			b.deleteOwn(b.session, current.ChannelID, current.ButtonMessageID)
		}
		current.Enabled = false
		current.ButtonMessageID = ""
		if err := b.store.SaveIntroductionConfig(ctx, current); err != nil {
			return store.IntroductionConfig{}, domain.Internal("Could not save introductions.")
		}
		b.deleteOwn(b.session, staleChannelID, staleButtonID)
		return current, nil
	}
	created := false
	if next.ChannelID == "" && (current.ChannelID == "" || current.ChannelPicked || b.introChannelMissing(current.ChannelID)) {
		if _, taken := b.introNameTaken(next.GuildID, name, ""); taken {
			return store.IntroductionConfig{}, errors.New("That channel name is already in use.")
		}
		channel, err := b.createIntroChannel(next.GuildID, name)
		if err != nil {
			return store.IntroductionConfig{}, err
		}
		staleChannelID, staleButtonID = current.ChannelID, current.ButtonMessageID
		current.ChannelID = channel.ID
		current.ChannelPicked = false
		current.ButtonMessageID = ""
		created = true
	}
	if !current.ChannelPicked {
		if err := b.syncIntroChannel(current.ChannelID, next.GuildID, name); err != nil {
			return store.IntroductionConfig{}, err
		}
	}
	if current.ButtonMessageID == "" || b.introMessageMissing(current.ChannelID, current.ButtonMessageID) {
		button, err := b.sendIntroButton(b.session, current.ChannelID)
		if err != nil {
			button, err = b.sendIntroButton(b.session, current.ChannelID)
		}
		if err != nil {
			if created {
				_, _ = b.session.ChannelDelete(current.ChannelID)
				current.ChannelID = ""
			}
			return store.IntroductionConfig{}, domain.Upstream("Could not post the introduction button.")
		}
		current.ButtonMessageID = button.ID
	}
	current.Enabled = true
	if err := b.store.SaveIntroductionConfig(ctx, current); err != nil {
		return store.IntroductionConfig{}, domain.Internal("Could not save introductions.")
	}
	b.deleteOwn(b.session, staleChannelID, staleButtonID)
	return current, nil
}

func (b *Bot) checkIntroChannel(guildID, channelID string) error {
	channel, err := b.session.Channel(channelID)
	if err != nil || channel.GuildID != guildID ||
		(channel.Type != discordgo.ChannelTypeGuildText && channel.Type != discordgo.ChannelTypeGuildNews) {
		return errors.New("Pick a text channel in this server.")
	}
	return nil
}

// IntroductionChannelMissing reports that Discord no longer has the channel.
func (b *Bot) IntroductionChannelMissing(channelID string) bool {
	if channelID == "" {
		return false
	}
	return b.introChannelMissing(channelID)
}

func (b *Bot) RestoreIntroButtons(ctx context.Context) {
	items, err := b.store.ListEnabledIntroductions(ctx)
	if err != nil {
		b.log.Error("list introductions", "err", err)
		return
	}
	for _, cfg := range items {
		if err := b.repostIntroButton(ctx, cfg); err != nil {
			b.log.Error("restore introduction button", "guild", cfg.GuildID, "channel", cfg.ChannelID, "err", err)
		}
	}
}

func (b *Bot) restoreIntroButton(channelID, messageID string) bool {
	ctx, cancel := contextTimeout()
	defer cancel()
	cfg, ok, err := b.store.IntroductionByButton(ctx, messageID)
	if err != nil || !ok {
		return false
	}
	if !cfg.Enabled || cfg.ChannelID != channelID {
		return true
	}
	if err := b.repostIntroButton(ctx, cfg); err != nil {
		b.log.Error("restore introduction button", "guild", cfg.GuildID, "channel", channelID, "err", err)
	}
	return true
}

func (b *Bot) repostIntroButton(ctx context.Context, cfg store.IntroductionConfig) error {
	guard := introGuard(cfg.GuildID)
	guard.Lock()
	defer guard.Unlock()
	current, err := b.store.GetIntroductionConfig(ctx, cfg.GuildID)
	if err != nil || !current.Enabled || current.ChannelID == "" {
		return err
	}
	if current.ButtonMessageID != "" {
		err := b.rewriteIntroButton(b.session, current.ChannelID, current.ButtonMessageID)
		if err == nil {
			return nil
		}
		// Unknown Channel means the guild is not ready yet. Leave the saved button.
		if !introButtonGone(err) {
			return err
		}
	}
	button, err := b.sendIntroButton(b.session, current.ChannelID)
	if err != nil {
		return err
	}
	previous := current.ButtonMessageID
	current.ButtonMessageID = button.ID
	if err := b.store.SaveIntroductionConfig(ctx, current); err != nil {
		b.deleteOwn(b.session, current.ChannelID, button.ID)
		return err
	}
	if previous != "" && previous != button.ID {
		b.deleteOwn(b.session, current.ChannelID, previous)
	}
	return nil
}

func (b *Bot) introReady(ctx context.Context, guildID string) (store.IntroductionConfig, []domain.IntroductionQuestion, error) {
	cfg, err := b.store.GetIntroductionConfig(ctx, guildID)
	if err != nil {
		return store.IntroductionConfig{}, nil, errors.New("Could not open introductions.")
	}
	if !cfg.Enabled {
		return store.IntroductionConfig{}, nil, errors.New("Introductions are closed.")
	}
	blanks, err := domain.IntroductionBlanks(cfg.Template)
	if err != nil {
		return store.IntroductionConfig{}, nil, errors.New("Introductions are closed.")
	}
	return cfg, blanks, nil
}

func (b *Bot) createIntroChannel(guildID, name string) (*discordgo.Channel, error) {
	overwrites, err := b.introOverwrites(guildID)
	if err != nil {
		return nil, err
	}
	channel, err := b.session.GuildChannelCreateComplex(guildID, discordgo.GuildChannelCreateData{
		Name:                 name,
		Type:                 discordgo.ChannelTypeGuildText,
		Topic:                "Introductions. Use the button. Only the bot can post.",
		PermissionOverwrites: overwrites,
	})
	if err != nil {
		if statusOf(err) == 403 {
			return nil, domain.Upstream("I need Manage Channels to create that channel.")
		}
		return nil, domain.Upstream("Discord refused that channel.")
	}
	b.syncMuteChannel(guildID, channel.ID)
	return channel, nil
}

func (b *Bot) syncIntroChannel(channelID, guildID, name string) error {
	overwrites, err := b.introOverwrites(guildID)
	if err != nil {
		return err
	}
	_, err = b.session.ChannelEditComplex(channelID, &discordgo.ChannelEdit{
		Name: name, PermissionOverwrites: overwrites,
	})
	if err != nil {
		return domain.Upstream("Discord refused that channel.")
	}
	b.syncMuteChannel(guildID, channelID)
	return nil
}

func (b *Bot) introOverwrites(guildID string) ([]*discordgo.PermissionOverwrite, error) {
	botRoleID, err := b.ownRoleID(guildID)
	if err != nil {
		return nil, err
	}
	view := int64(discordgo.PermissionViewChannel)
	history := int64(discordgo.PermissionReadMessageHistory)
	memberDeny := int64(discordgo.PermissionSendMessages) |
		int64(discordgo.PermissionSendMessagesInThreads) |
		int64(discordgo.PermissionCreatePublicThreads) |
		int64(discordgo.PermissionCreatePrivateThreads)
	return []*discordgo.PermissionOverwrite{
		{ID: guildID, Type: discordgo.PermissionOverwriteTypeRole, Allow: view | history, Deny: memberDeny},
		{ID: botRoleID, Type: discordgo.PermissionOverwriteTypeRole, Allow: view | history | int64(discordgo.PermissionSendMessages)},
	}, nil
}

func (b *Bot) introNameTaken(guildID, name, exceptID string) (string, bool) {
	channels, err := b.session.GuildChannels(guildID)
	if err != nil {
		return "", false
	}
	for _, channel := range channels {
		if channel.ID == exceptID {
			continue
		}
		if channel.Type != discordgo.ChannelTypeGuildText && channel.Type != discordgo.ChannelTypeGuildNews {
			continue
		}
		if strings.EqualFold(channel.Name, name) {
			return channel.ID, true
		}
	}
	return "", false
}

func introButtonBody() channelMessageBody {
	return channelMessageBody{
		Content: "Introduce yourself.",
		Components: []discordgo.MessageComponent{
			discordgo.ActionsRow{Components: []discordgo.MessageComponent{
				discordgo.Button{
					Label: "Introduce yourself", Style: discordgo.PrimaryButton,
					CustomID: domain.IntroCustomID("open", ""),
				},
			}},
		},
		AllowedMentions: noMentions,
	}
}

func (b *Bot) sendIntroButton(s *discordgo.Session, channelID string) (*discordgo.Message, error) {
	return postChannelMessage(s, channelID, introButtonBody())
}

// rewriteIntroButton puts the same button back on the saved message.
// The response body is not decoded. discordgo.Message rejects a permissions
// number and a component type it does not know, which is what Discord returns.
func (b *Bot) rewriteIntroButton(s *discordgo.Session, channelID, messageID string) error {
	if s == nil || channelID == "" || messageID == "" {
		return errors.New("Discord is not connected.")
	}
	endpoint := discordgo.EndpointChannelMessage(channelID, messageID)
	_, err := s.RequestWithBucketID("PATCH", endpoint, introButtonBody(), endpoint)
	return err
}

// channelMessageBody is the create-message payload. Empty slices stay out of the JSON.
// discordgo.MessageSend sends embeds, components, and sticker ids as null.
type channelMessageBody struct {
	Content         string                            `json:"content,omitempty"`
	Components      []discordgo.MessageComponent      `json:"components,omitempty"`
	AllowedMentions *discordgo.MessageAllowedMentions `json:"allowed_mentions,omitempty"`
}

// postChannelMessage keeps the message id when Discord has already stored the post.
// discordgo.Message fails to decode some current message bodies, including a member
// permissions number and a component type it does not know. That error used to be
// reported after the introduction was already visible.
func postChannelMessage(s *discordgo.Session, channelID string, body channelMessageBody) (*discordgo.Message, error) {
	if s == nil {
		return nil, errors.New("Discord is not connected.")
	}
	endpoint := discordgo.EndpointChannelMessages(channelID)
	response, err := s.RequestWithBucketID("POST", endpoint, body, endpoint)
	if err != nil {
		return nil, err
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response, &created); err != nil || created.ID == "" {
		return nil, errors.New("Discord did not return the message.")
	}
	return &discordgo.Message{ID: created.ID, ChannelID: channelID, Content: body.Content}, nil
}

func (b *Bot) introPostError(cfg store.IntroductionConfig, err error) error {
	b.log.Error("introduction post failed", "guild", cfg.GuildID, "channel", cfg.ChannelID, "err", err)
	return errors.New("Could not post that introduction.")
}

func (b *Bot) respondIntroContinue(s *discordgo.Session, i *discordgo.InteractionCreate, nonce string) error {
	return s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: "Continue to finish your introduction.",
			Flags:   discordgo.MessageFlagsEphemeral,
			Components: []discordgo.MessageComponent{
				discordgo.ActionsRow{Components: []discordgo.MessageComponent{
					discordgo.Button{
						Label: "Continue", Style: discordgo.PrimaryButton,
						CustomID: domain.IntroCustomID("continue", nonce),
					},
				}},
			},
			AllowedMentions: noMentions,
		},
	})
}

func introModal(page, total int, blanks []domain.IntroductionQuestion) *discordgo.InteractionResponse {
	fields := make([]discordgo.MessageComponent, 0, len(blanks))
	for _, blank := range blanks {
		style := discordgo.TextInputShort
		if blank.Multiline {
			style = discordgo.TextInputParagraph
		}
		fields = append(fields, modalLabel{Label: domain.IntroductionPrompt(blank), Component: modalText{
			CustomID: blank.Name, Style: style, Required: true,
			MinLength: 1, MaxLength: domain.MaxIntroductionAnswer,
		}})
	}
	title := "Introduce Yourself " + strconv.Itoa(page+1) + "/" + strconv.Itoa(total)
	return &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseModal,
		Data: &discordgo.InteractionResponseData{
			CustomID:   domain.IntroCustomID("form", strconv.Itoa(page)),
			Title:      title,
			Components: fields,
		},
	}
}

func (b *Bot) introChannelMissing(channelID string) bool {
	_, err := b.session.Channel(channelID)
	return err != nil && statusOf(err) == 404
}

func (b *Bot) introMessageMissing(channelID, messageID string) bool {
	if messageID == "" || b.session == nil {
		return true
	}
	endpoint := discordgo.EndpointChannelMessage(channelID, messageID)
	_, err := b.session.RequestWithBucketID("GET", endpoint, nil, endpoint)
	if err == nil {
		return false
	}
	return introButtonGone(err)
}

// introButtonGone reports a missing message. Unknown Channel is not that.
// A 404 before the guild is ready must not replace the saved button.
func introButtonGone(err error) bool {
	if statusOf(err) != 404 {
		return false
	}
	var rest *discordgo.RESTError
	if errors.As(err, &rest) && rest.Message != nil && rest.Message.Code != 0 && rest.Message.Code != 10008 {
		return false
	}
	return true
}

func introButtonFromEvent(raw []byte) (*discordgo.Interaction, bool) {
	var payload struct {
		ID        string                    `json:"id"`
		AppID     string                    `json:"application_id"`
		Type      discordgo.InteractionType `json:"type"`
		GuildID   string                    `json:"guild_id"`
		ChannelID string                    `json:"channel_id"`
		Token     string                    `json:"token"`
		Member    *struct {
			User  *discordgo.User `json:"user"`
			Nick  string          `json:"nick"`
			Roles []string        `json:"roles"`
		} `json:"member"`
		User *discordgo.User `json:"user"`
		Data struct {
			CustomID string `json:"custom_id"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return nil, false
	}
	if payload.Type != discordgo.InteractionMessageComponent {
		return nil, false
	}
	if _, _, ok := domain.ParseIntroID(payload.Data.CustomID); !ok {
		return nil, false
	}
	interaction := &discordgo.Interaction{
		ID: payload.ID, AppID: payload.AppID, Type: payload.Type,
		GuildID: payload.GuildID, ChannelID: payload.ChannelID, Token: payload.Token,
		User: payload.User,
		Data: discordgo.MessageComponentInteractionData{
			CustomID: payload.Data.CustomID, ComponentType: discordgo.ButtonComponent,
		},
	}
	if payload.Member != nil {
		interaction.Member = &discordgo.Member{User: payload.Member.User, Nick: payload.Member.Nick, Roles: payload.Member.Roles}
	}
	return interaction, true
}

func discordgoParsedComponent(raw []byte) bool {
	var created discordgo.InteractionCreate
	if json.Unmarshal(raw, &created) != nil || created.Interaction == nil || created.Data == nil {
		return false
	}
	return created.Type == discordgo.InteractionMessageComponent
}

func (b *Bot) deleteOwn(s *discordgo.Session, channelID, messageID string) {
	if channelID == "" || messageID == "" {
		return
	}
	b.muted.mark(messageID)
	if err := s.ChannelMessageDelete(channelID, messageID); err != nil && statusOf(err) != 404 {
		b.log.Error("delete introduction message", "channel", channelID, "err", err)
	}
}

func introFormFromEvent(raw []byte) (*discordgo.Interaction, string, map[string]string, bool) {
	return labeledFormFromEvent(raw, "sb:intro:")
}

func setIntroDraft(guildID, userID string, draft introDraft) {
	introDrafts.Lock()
	defer introDrafts.Unlock()
	if draft.answers == nil {
		draft.answers = map[string]string{}
	}
	introDrafts.items[guildID+":"+userID] = draft
}

func getIntroDraft(guildID, userID string) (introDraft, bool) {
	introDrafts.Lock()
	defer introDrafts.Unlock()
	draft, ok := introDrafts.items[guildID+":"+userID]
	if !ok {
		return introDraft{}, false
	}
	if time.Now().After(draft.expires) {
		delete(introDrafts.items, guildID+":"+userID)
		return introDraft{}, false
	}
	copied := introDraft{answers: map[string]string{}, page: draft.page, nonce: draft.nonce, expires: draft.expires}
	for key, value := range draft.answers {
		copied.answers[key] = value
	}
	return copied, true
}

func clearIntroDraft(guildID, userID string) {
	introDrafts.Lock()
	defer introDrafts.Unlock()
	delete(introDrafts.items, guildID+":"+userID)
}

func newIntroNonce() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(buf[:])
}

func interactionUserID(i *discordgo.InteractionCreate) string {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User.ID
	}
	if i.User != nil {
		return i.User.ID
	}
	return ""
}
