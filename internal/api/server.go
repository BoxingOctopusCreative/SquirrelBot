package api

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/BoxingOctopusCreative/SquirrelBot/internal/commandai"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/config"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/discord"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/secretbox"
	"github.com/BoxingOctopusCreative/SquirrelBot/internal/store"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/filesystem"
	recoverer "github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/valyala/fasthttp"
)

const (
	sessionCookie = "sb_session"
	stateCookie   = "sb_oauth_state"
)

type Server struct {
	app    *fiber.App
	cfg    config.Config
	store  *store.Store
	bot    *discord.Bot
	key    []byte
	log    *slog.Logger
	client *http.Client
	access *accessCache
	roles  *memberRoleCache
	meta   *metaCache
	csp    string
	// assistant writes command scripts; nil when no key is set.
	assistant *commandai.Client
	limits    *requestLimiter
	// The MCP server runs an agent's tools through handler, the same routes the dashboard uses.
	handler      fasthttp.RequestHandler
	mcp          http.Handler
	agentClients *clientDocuments
	agentCalls   *requestLimiter
}

func New(cfg config.Config, st *store.Store, bot *discord.Bot, log *slog.Logger) *Server {
	s := &Server{
		cfg:   cfg,
		store: st,
		bot:   bot,
		key:   secretbox.Key(cfg.SessionSecret),
		log:   log,
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
		access: newAccessCache(),
		roles:  newMemberRoleCache(),
		meta:   newMetaCache(),
		limits: newRequestLimiter(assistantRequests, assistantWindow),

		agentClients: newClientDocuments(),
		agentCalls:   newRequestLimiter(agentCallLimit, agentCallWindow),
	}
	if cfg.CommandAI.Enabled() {
		s.assistant = commandai.New(cfg.CommandAI)
	}
	s.app = fiber.New(fiber.Config{
		BodyLimit: 2 << 20,
		// Without this, Fiber reuses the memory behind c.Params and the like once a request
		// ends, and a cache key made from one turns into some other request's text.
		Immutable:             true,
		DisableStartupMessage: true,
		ServerHeader:          "squirrelbot",
		ErrorHandler:          s.handleError,
	})
	s.csp = contentSecurityPolicy(cfg.WebDir)
	s.mcp = s.newMCPHandler()
	s.routes()
	s.handler = s.app.Handler()
	return s
}

func (s *Server) automodAIEnabled() bool {
	return s.bot != nil && s.bot.AutomodAIEnabled()
}

func (s *Server) Listen() error { return s.app.Listen(s.cfg.HTTPAddr) }

// Serve accepts connections on ln until Shutdown.
func (s *Server) Serve(ln net.Listener) error { return s.app.Listener(ln) }

// SetAgentClientHTTP replaces the client that fetches an AI agent's metadata document. The
// default one refuses private addresses, which tests need.
func (s *Server) SetAgentClientHTTP(client *http.Client) {
	if client != nil {
		s.agentClients.client = client
	}
}

// SetHTTPClient replaces the client used for Discord OAuth and the signed-in user's servers.
func (s *Server) SetHTTPClient(client *http.Client) {
	if client != nil {
		s.client = client
	}
}

func (s *Server) Shutdown() error {
	return s.app.ShutdownWithTimeout(10 * time.Second)
}

func (s *Server) handleError(c *fiber.Ctx, err error) error {
	code := fiber.StatusInternalServerError
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		code = fiberErr.Code
	}
	if code >= 500 {
		s.log.Error("request", "path", c.Path(), "err", err)
		return c.Status(code).JSON(fiber.Map{"error": "Something went wrong."})
	}
	return c.Status(code).JSON(fiber.Map{"error": err.Error()})
}

func (s *Server) routes() {
	// Fiber does not recover a panicking handler, and one would end the process, bot
	// included. This turns a panic into a logged 500 through handleError.
	s.app.Use(recoverer.New(recoverer.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c *fiber.Ctx, recovered any) {
			s.log.Error("request panic", "path", c.Path(), "recover", fmt.Sprint(recovered), "stack", string(debug.Stack()))
		},
	}))
	s.app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "no-referrer")
		c.Set("Content-Security-Policy", s.csp)
		return c.Next()
	})
	s.app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"ok": true})
	})
	s.app.Get("/readyz", s.ready)
	s.app.Get("/auth/discord", s.startLogin)
	s.app.Get("/auth/discord/invite", s.startInvite)
	s.app.Get("/auth/discord/callback", s.finishLogin)
	s.app.Post("/auth/logout", s.requireSameOrigin, s.logout)

	s.agentRoutes()

	api := s.app.Group("/api", s.requireSession, s.requireSameOrigin)
	api.Get("/me", s.me)
	api.Get("/guilds", s.guilds)
	api.Get("/agents", s.agents)
	api.Delete("/agents/:agentID", s.disconnectAgent)
	guild := api.Group("/guilds/:guildID", s.requireGuild)
	guild.Get("/", s.bundle)
	guild.Get("/profile", s.guildProfile)
	guild.Get("/checks/:feature", s.setupCheck)
	guild.Put("/profile", s.putGuildProfile)
	guild.Post("/profile", s.putGuildProfile)
	guild.Patch("/", s.patchSettings)
	guild.Get("/cases", s.cases)
	guild.Get("/announcements", s.announcements)
	guild.Put("/announcements/enabled", s.putAnnouncementsEnabled)
	guild.Post("/announcements", s.createAnnouncement)
	guild.Delete("/announcements/:announcementID", s.deleteAnnouncement)
	guild.Post("/announcements/:announcementID/send", s.sendAnnouncement)
	guild.Get("/announcement-templates", s.announcementTemplates)
	guild.Post("/announcement-templates", s.createAnnouncementTemplate)
	guild.Put("/announcement-templates/:templateID", s.updateAnnouncementTemplate)
	guild.Delete("/announcement-templates/:templateID", s.deleteAnnouncementTemplate)
	guild.Post("/announcement-templates/:templateID/render", s.renderAnnouncementTemplate)
	guild.Put("/escalation-roles", s.putEscalationRoles)
	guild.Put("/manager-roles", s.putManagerRoles)
	guild.Get("/escalations", s.escalations)
	guild.Post("/escalations", s.createEscalation)
	guild.Post("/escalations/:escalationID/revoke", s.revokeEscalation)
	guild.Put("/gate", s.putGate)
	guild.Get("/gate/members", s.gateMembers)
	guild.Get("/gate/members/:userID", s.gateApplication)
	guild.Post("/gate/members/:userID/review", s.reviewGateApplication)
	guild.Post("/gate/panel", s.gatePanel)
	guild.Put("/automod", s.putAutomod)
	guild.Put("/logging", s.putLogging)
	guild.Get("/purges", s.purges)
	guild.Get("/purges/preview", s.previewPurge)
	guild.Put("/purges/enabled", s.putPurgeEnabled)
	guild.Post("/purges", s.savePurge)
	guild.Delete("/purges/:channelID", s.deletePurge)
	guild.Post("/purges/lifetimes", s.saveExpiry)
	guild.Delete("/purges/lifetimes/:channelID", s.deleteExpiry)
	guild.Post("/purges/self-destruct", s.saveSelfDestruct)
	guild.Delete("/purges/self-destruct/:channelID", s.deleteSelfDestruct)
	guild.Get("/thread-cleanup", s.threadCleanups)
	guild.Put("/thread-cleanup/enabled", s.putThreadCleanupEnabled)
	guild.Post("/thread-cleanup", s.saveThreadCleanup)
	guild.Delete("/thread-cleanup/:channelID", s.deleteThreadCleanup)
	guild.Put("/starboard", s.putStarboard)
	guild.Get("/levels", s.levels)
	guild.Put("/levels", s.putLevels)
	guild.Post("/levels/reset", s.resetLevels)
	guild.Post("/levels/restore", s.restoreLevels)
	guild.Put("/confessions", s.putConfessions)
	guild.Post("/confessions/rooms", s.createConfessionRoom)
	guild.Put("/confessions/rooms/:roomID", s.updateConfessionRoom)
	guild.Delete("/confessions/rooms/:roomID", s.deleteConfessionRoom)
	guild.Get("/introductions", s.introductions)
	guild.Put("/introductions", s.putIntroductions)
	guild.Get("/tickets", s.listTickets)
	guild.Put("/tickets", s.putTickets)
	guild.Post("/tickets/panel", s.postTicketPanel)
	guild.Post("/channels", s.createSetupChannel)
	guild.Post("/roles", s.createRole)
	guild.Get("/reaction-roles", s.reactionSets)
	guild.Put("/reaction-roles/enabled", s.putReactionsEnabled)
	guild.Post("/reaction-roles/sets", s.createReactionSet)
	guild.Put("/reaction-roles/sets/:setID", s.updateReactionSet)
	guild.Delete("/reaction-roles/sets/:setID", s.deleteReactionSet)
	guild.Post("/reaction-roles/sets/:setID/roles", s.createReactionRole)
	guild.Delete("/reaction-roles/sets/:setID/roles/:reactionID", s.deleteReactionRole)
	guild.Get("/commands", s.commands)
	guild.Post("/commands", s.saveCommand)
	guild.Delete("/commands/:name", s.deleteCommand)
	guild.Delete("/commands/:name/timers", s.stopCommandTimers)
	guild.Get("/commands/assistant", s.assistantInfo)
	guild.Post("/commands/assistant/chat", s.assistantChat)
	guild.Post("/commands/assistant/compact", s.assistantCompact)
	guild.Post("/commands/assistant/diagnose", s.assistantDiagnose)
	guild.Get("/birthdays", s.birthdays)
	guild.Put("/birthdays", s.putBirthdays)
	guild.Delete("/birthdays/:userID", s.deleteBirthday)
	guild.Post("/birthdays/reset", s.resetBirthdays)
	guild.Put("/channel-locks", s.putChannelLocks)
	guild.Put("/mutes", s.putMutes)
	guild.Put("/release-notes", s.putReleaseNotes)
	guild.Get("/members", s.searchMembers)

	if info, err := os.Stat(s.cfg.WebDir); err == nil && info.IsDir() {
		pages, err := loadWebPages(s.cfg.WebDir, s.cfg.Origin())
		if err != nil && s.log != nil {
			s.log.Error("load dashboard pages", "err", err)
		}
		root := webFiles{http.Dir(s.cfg.WebDir)}
		handler := filesystem.New(filesystem.Config{
			Root:         root,
			Browse:       false,
			Index:        "200.html",
			NotFoundFile: "200.html",
			MaxAge:       3600,
		})
		s.app.Use(func(c *fiber.Ctx) error {
			path := c.Path()
			if strings.HasPrefix(path, "/api") || strings.HasPrefix(path, "/auth") || strings.HasPrefix(path, "/oauth/") || strings.HasPrefix(path, "/.well-known/") || path == "/healthz" || path == "/readyz" {
				return c.Next()
			}
			if c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead {
				return c.SendStatus(fiber.StatusNotFound)
			}
			if path == "/robots.txt" && pages.robots != nil {
				c.Type("txt", "utf-8")
				return c.Send(pages.robots)
			}
			if path == "/sitemap.xml" && pages.sitemap != nil {
				c.Type("xml", "utf-8")
				return c.Send(pages.sitemap)
			}
			page, own := pages.find(path)
			if page == nil || (!own && root.has(path)) {
				return handler(c)
			}
			c.Type("html", "utf-8")
			if pages.missing(path) {
				c.Set(fiber.HeaderCacheControl, "no-cache")
				return c.Status(fiber.StatusNotFound).Send(page)
			}
			if inDashboard(path) {
				// robots.txt does not block the dashboard, because some sites check it before
				// they build a link preview. This keeps it out of search results instead.
				c.Set("X-Robots-Tag", "noindex")
			}
			c.Set(fiber.HeaderCacheControl, "public, max-age=3600")
			return c.Send(page)
		})
	}
}

// webFiles serves the built dashboard. A folder below the root reads as missing, so its
// path gets the dashboard page. Otherwise a page that shares its name with an asset folder,
// such as /help, answers 403 when it is opened directly, reloaded, or returned to.
type webFiles struct{ root http.FileSystem }

func (w webFiles) Open(name string) (http.File, error) {
	file, err := w.root.Open(name)
	if err != nil || name == "/" {
		return file, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if info.IsDir() {
		_ = file.Close()
		return nil, fs.ErrNotExist
	}
	return file, nil
}

// has reports whether path is a file in the build, and not a page.
func (w webFiles) has(path string) bool {
	if path == "/" {
		return false
	}
	file, err := w.Open(path)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

func (s *Server) ready(c *fiber.Ctx) error {
	if s.store == nil || s.bot == nil || !s.bot.Ready() {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"ok": false})
	}
	if err := s.store.Ping(c.UserContext()); err != nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"ok": false})
	}
	return c.JSON(fiber.Map{"ok": true})
}

// serverError logs why a request failed, then answers with a 500 and message.
// The cause stays in the log; the person sees only the message.
func (s *Server) serverError(c *fiber.Ctx, err error, message string) error {
	if s.log != nil {
		s.log.Error("request failed", "method", c.Method(), "path", c.Path(), "err", err)
	}
	return fail(c, fiber.StatusInternalServerError, message)
}

func fail(c *fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{"error": message})
}

func contentSecurityPolicy(webDir string) string {
	policy := "default-src 'self'; img-src 'self' https://cdn.discordapp.com data: blob:; style-src 'self' 'unsafe-inline'; font-src 'self'; connect-src 'self'; script-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	body, err := os.ReadFile(filepath.Join(webDir, "200.html"))
	if err != nil {
		return policy
	}
	var hashes []string
	for _, script := range inlineScripts(body) {
		sum := sha256.Sum256(script)
		hashes = append(hashes, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	if len(hashes) == 0 {
		return policy
	}
	return strings.Replace(policy, "script-src 'self'", "script-src 'self' "+strings.Join(hashes, " "), 1)
}

func inlineScripts(html []byte) [][]byte {
	const open = "<script>"
	const close = "</script>"
	var scripts [][]byte
	rest := html
	for {
		start := strings.Index(string(rest), open)
		if start < 0 {
			return scripts
		}
		rest = rest[start+len(open):]
		end := strings.Index(string(rest), close)
		if end < 0 {
			return scripts
		}
		scripts = append(scripts, rest[:end])
		rest = rest[end+len(close):]
	}
}
