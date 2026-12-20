package routes

import (
	"database/sql"
	"errors"
	"time"

	"github.com/Pepijn98/kyra/config"
	"github.com/Pepijn98/kyra/middleware"
	"github.com/gofiber/fiber/v3"
)

type server struct {
	db              *sql.DB
	dir, uploadsDir string
	publicOrigin    string
	auth            *middleware.Auth
	uploads, logins chan struct{}
	inviteTTL       time.Duration
	now             func() time.Time
}

func newServer(db *sql.DB, cfg config.Config) *server {
	return &server{
		db:           db,
		dir:          cfg.DataDir,
		uploadsDir:   cfg.UploadDir,
		publicOrigin: cfg.PublicOrigin,
		inviteTTL:    cfg.InviteTTL,
		now:          time.Now,
		auth:         middleware.New(db),
		uploads:      make(chan struct{}, 1),
		logins:       make(chan struct{}, 1),
	}
}

func CreateApp(db *sql.DB, cfg config.Config) *fiber.App { return newServer(db, cfg).routes() }

func apiError(c fiber.Ctx, err error) error {
	var e *fiber.Error
	if !errors.As(err, &e) {
		e = fiber.ErrInternalServerError
	}
	if e.Code == 401 {
		c.Set("WWW-Authenticate", "Bearer")
	}
	return c.Status(e.Code).JSON(fiber.Map{"error": e.Message})
}

func (s *server) routes() *fiber.App {
	app := fiber.New(fiber.Config{
		CaseSensitive:                true,
		StrictRouting:                true,
		DisablePreParseMultipartForm: true,
		BodyLimit:                    (16 << 20) + (64 << 10),
		ReadTimeout:                  60 * time.Second,
		WriteTimeout:                 90 * time.Second,
		IdleTimeout:                  60 * time.Second,
		ErrorHandler:                 apiError,
	})
	app.Use(func(c fiber.Ctx) error {
		c.Set("Cache-Control", "no-store")
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Referrer-Policy", "no-referrer")
		return c.Next()
	})
	for _, kind := range []string{"images", "files", "thumbnails", "previews"} {
		app.Get("/"+kind+"/:uuid/:name", s.staticUpload(kind))
	}
	api := app.Group("/api/v2")
	api.Post("/auth/login", s.login)
	api.Post("/auth/register", s.register)
	api.Post("/images", s.auth.Upload, s.limitUploads, s.upload)
	api.Post("/files", s.auth.Upload, s.limitUploads, s.uploadFile)
	api.Get("/sharex.sxcu", s.auth.Upload, s.shareX)

	// Only account sessions may manage files, invitations and the upload token.
	app.Use(s.auth.Session)
	api.Get("/auth/me", s.me)
	api.Post("/auth/logout", s.auth.Logout)
	api.Post("/invites", middleware.Owner, s.invite)
	api.Get("/invites", middleware.Owner, s.listInvites)
	api.Delete("/invites/:id", middleware.Owner, s.revokeInvite)
	api.Get("/images", s.list)
	api.Get("/images/:id/:kind", s.retrieve)
	api.Get("/files", s.listFiles)
	api.Post("/auth/token", s.regenerateToken)
	return app
}

func (s *server) limitUploads(c fiber.Ctx) error {
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
		return c.Next()
	default:
		return fiber.ErrTooManyRequests
	}
}
