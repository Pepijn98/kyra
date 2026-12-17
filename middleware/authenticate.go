package middleware

import (
	"crypto/sha256"
	"database/sql"
	"strings"
	"sync"
	"time"

	"github.com/Pepijn98/kyra/models"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type Auth struct {
	DB       *sql.DB
	mu       sync.Mutex
	sessions map[string]models.Session
}

func New(db *sql.DB) *Auth { return &Auth{DB: db, sessions: make(map[string]models.Session)} }

func (a *Auth) Add(token string, session models.Session) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, v := range a.sessions {
		if !v.Expires.After(now) {
			delete(a.sessions, k)
		}
	}
	a.sessions[token] = session
}

func (a *Auth) Logout(c fiber.Ctx) error {
	a.mu.Lock()
	delete(a.sessions, strings.TrimPrefix(c.Get("Authorization"), "Bearer "))
	a.mu.Unlock()
	return c.SendStatus(204)
}

func UserID(c fiber.Ctx) uuid.UUID { return c.Locals("userID").(uuid.UUID) }

func Digest(secret string) []byte { sum := sha256.Sum256([]byte(secret)); return sum[:] }

func (a *Auth) Upload(c fiber.Ctx) error {
	token, ok := strings.CutPrefix(c.Get("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(token, "ku_") {
		return a.Session(c)
	}
	key := Digest(token)
	var id uuid.UUID
	if a.DB.QueryRow("SELECT id FROM users WHERE token_hash=?", key).Scan(&id) != nil {
		return fiber.ErrUnauthorized
	}
	c.Locals("userID", id)
	c.Locals("uploadKey", key)
	return c.Next()
}

func (a *Auth) Session(c fiber.Ctx) error {
	token, ok := strings.CutPrefix(c.Get("Authorization"), "Bearer ")
	a.mu.Lock()
	session := a.sessions[token]
	a.mu.Unlock()
	if !ok || !time.Now().Before(session.Expires) {
		return fiber.ErrUnauthorized
	}
	c.Locals("userID", session.UserID)
	c.Locals("isOwner", session.IsOwner)
	return c.Next()
}

func Owner(c fiber.Ctx) error {
	if c.Locals("isOwner") != true {
		return fiber.ErrForbidden
	}
	return c.Next()
}
