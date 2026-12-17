package routes

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Pepijn98/kyra/middleware"
	"github.com/Pepijn98/kyra/models"
	"github.com/gofiber/fiber/v3"
	"golang.org/x/crypto/bcrypt"
)

type credentials struct{ Email, Password, Invite string }

func readCredentials(c fiber.Ctx) (credentials, error) {
	var body credentials
	if len(c.BodyRaw()) > 4096 || json.Unmarshal(c.BodyRaw(), &body) != nil {
		return body, fiber.ErrBadRequest
	}
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	return body, nil
}

func (s *server) me(c fiber.Ctx) error {
	var email string
	if err := s.db.QueryRow("SELECT email FROM users WHERE id=?", middleware.UserID(c)).Scan(&email); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"email": email})
}

func (s *server) login(c fiber.Ctx) error {
	b, err := readCredentials(c)
	if err != nil {
		return err
	}
	select {
	case s.logins <- struct{}{}:
		defer func() { <-s.logins }()
	default:
		return fiber.ErrTooManyRequests
	}
	var id int64
	var hash []byte
	err = s.db.QueryRow("SELECT id,hash FROM users WHERE email=?", b.Email).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrUnauthorized
	}
	if err != nil {
		return err
	}
	if len(b.Password) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(b.Password)) != nil {
		return fiber.ErrUnauthorized
	}
	token := rand.Text()
	s.auth.Add(token, models.Session{UserID: id, Expires: time.Now().Add(12 * time.Hour)})
	return c.JSON(fiber.Map{"token": token})
}

func (s *server) register(c fiber.Ctx) error {
	b, err := readCredentials(c)
	if err != nil {
		return err
	}
	if b.Invite == "" {
		return fiber.ErrForbidden
	}
	if !models.ValidEmail(b.Email) || len(b.Password) < 12 || len(b.Password) > 72 {
		return fiber.ErrBadRequest
	}
	select {
	case s.logins <- struct{}{}:
		defer func() { <-s.logins }()
	default:
		return fiber.ErrTooManyRequests
	}
	// Avoid hashing for unknown codes. The conditional delete below is authoritative.
	key := middleware.Digest(b.Invite)
	var valid int
	if err = s.db.QueryRow("SELECT 1 FROM invites WHERE digest=? AND expires_ns>?", key, s.now().UnixNano()).Scan(&valid); errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrForbidden
	} else if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(b.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err = s.redeemInvite(key, b.Email, hash); err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"email": b.Email})
}

func (s *server) redeemInvite(key []byte, email string, hash []byte) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Consume the invite only if account creation also succeeds.
	res, err := tx.Exec("DELETE FROM invites WHERE digest=? AND expires_ns>?", key, s.now().UnixNano())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fiber.ErrForbidden
	}
	res, err = tx.Exec("INSERT INTO users(email,hash) VALUES(?,?) ON CONFLICT(email) DO NOTHING", email, hash)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fiber.ErrConflict
	}
	return tx.Commit()
}
