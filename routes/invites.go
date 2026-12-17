package routes

import (
	"crypto/rand"
	"time"

	"github.com/Pepijn98/kyra/middleware"
	"github.com/Pepijn98/kyra/models"
	"github.com/gofiber/fiber/v3"
)

func (s *server) invite(c fiber.Ctx) error {
	code := rand.Text()
	created := s.now().UTC()
	invite := models.Invite{ID: rand.Text(), Created: created, Expires: created.Add(s.inviteTTL)}
	_, err := s.db.Exec("INSERT INTO invites(id,digest,created_ns,expires_ns) VALUES(?,?,?,?)",
		invite.ID, middleware.Digest(code), invite.Created.UnixNano(), invite.Expires.UnixNano())
	if err != nil {
		return err
	}
	return c.Status(201).JSON(struct {
		models.Invite
		Code string `json:"invite"`
	}{invite, code})
}

func (s *server) listInvites(c fiber.Ctx) error {
	rows, err := s.db.Query("SELECT id,created_ns,expires_ns FROM invites ORDER BY created_ns DESC,id")
	if err != nil {
		return err
	}
	defer rows.Close()
	now := s.now().UnixNano()
	invites := []models.Invite{}
	for rows.Next() {
		var id string
		var created, expires int64
		if err := rows.Scan(&id, &created, &expires); err != nil {
			return err
		}
		invites = append(invites, models.Invite{
			ID:      id,
			Created: time.Unix(0, created).UTC(),
			Expires: time.Unix(0, expires).UTC(),
			Expired: now >= expires,
		})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"invites": invites})
}

func (s *server) revokeInvite(c fiber.Ctx) error {
	result, err := s.db.Exec("DELETE FROM invites WHERE id=?", c.Params("id"))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fiber.ErrNotFound
	}
	return c.SendStatus(204)
}
