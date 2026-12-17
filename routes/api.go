package routes

import (
	"database/sql"
	"errors"
	"time"

	"github.com/Pepijn98/kyra/middleware"
	"github.com/gofiber/fiber/v3"
)

type server struct {
	db              *sql.DB
	dir             string
	auth            *middleware.Auth
	uploads, logins chan struct{}
}

func newServer(db *sql.DB, dir string) *server {
	return &server{
		db:      db,
		dir:     dir,
		auth:    middleware.New(db),
		uploads: make(chan struct{}, 1),
		logins:  make(chan struct{}, 1),
	}
}

func CreateApp(db *sql.DB, dir string) *fiber.App { return newServer(db, dir).routes() }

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
	app.Get("/s/:secret", s.publicImage)
	api := app.Group("/api/v2")
	api.Post("/auth/login", s.login)
	api.Post("/auth/register", s.register)
	api.Post("/images", s.auth.Upload, s.upload)
	api.Post("/images/shared", s.auth.Upload, s.uploadShared)

	// Only account sessions may manage files, invitations, links and devices.
	app.Use(s.auth.Session)
	api.Get("/auth/me", s.me)
	api.Post("/auth/logout", s.auth.Logout)
	api.Post("/invites", middleware.Owner, s.invite)
	api.Get("/images", s.list)
	api.Get("/images/:id/:kind", s.retrieve)
	api.Post("/images/:id/shares", s.createShare)
	api.Post("/devices/sharex.sxcu", s.exportDevice)
	api.Get("/devices", s.listDevices)
	api.Delete("/devices/:id", s.revokeDevice)
	api.Get("/shares", s.listShares)
	api.Delete("/shares/:id", s.revokeShare)
	return app
}
