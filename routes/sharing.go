package routes

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Pepijn98/kyra/middleware"
	"github.com/Pepijn98/kyra/models"
	"github.com/gofiber/fiber/v3"
)

var errRevoked = errors.New("device revoked")

// Never trust the incoming Host header for ShareX credentials.
func origin(c fiber.Ctx) string {
	addr := c.RequestCtx().LocalAddr().(*net.TCPAddr)
	return "http://127.0.0.1:" + strconv.Itoa(addr.Port)
}

func (s *server) exportDevice(c fiber.Ctx) error {
	var body struct{ Name string }
	if len(c.BodyRaw()) > 1024 || json.Unmarshal(c.BodyRaw(), &body) != nil {
		return fiber.ErrBadRequest
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 80 {
		return fiber.ErrBadRequest
	}
	id, token := rand.Text(), "kd_"+rand.Text()
	_, err := s.db.Exec("INSERT INTO devices(id,name,digest,created_at,user_id) VALUES(?,?,?,?,?)", id, name, middleware.Digest(token), time.Now().UTC().Format(time.RFC3339Nano), middleware.UserID(c))
	if err != nil {
		return fiber.ErrInternalServerError
	}
	c.Set("Content-Disposition", `attachment; filename="kyra-share.sxcu"`)
	c.Set("X-Device-ID", id)
	return c.Status(201).JSON(map[string]any{
		"Version":         "17.0.0",
		"Name":            "Kyra - upload and share",
		"DestinationType": "ImageUploader",
		"RequestMethod":   "POST",
		"RequestURL":      origin(c) + "/api/v2/images/shared",
		"Headers":         map[string]string{"Authorization": "Bearer " + token},
		"Body":            "MultipartFormData",
		"FileFormName":    "image",
		"URL":             "{json:url}",
		"ErrorMessage":    "{json:error}",
	})
}

type queryer interface{ QueryRow(string, ...any) *sql.Row }

func deviceExists(db queryer, key []byte, uid int64) bool {
	var one int
	return db.QueryRow("SELECT 1 FROM devices WHERE digest=? AND user_id=?", key, uid).Scan(&one) == nil
}

func (s *server) listDevices(c fiber.Ctx) error {
	rows, err := s.db.Query("SELECT id,name,created_at FROM devices WHERE user_id=? ORDER BY rowid DESC", middleware.UserID(c))
	if err != nil {
		return fiber.ErrInternalServerError
	}
	defer rows.Close()
	devices := []models.Device{}
	for rows.Next() {
		var d models.Device
		if rows.Scan(&d.ID, &d.Name, &d.Created) != nil {
			return fiber.ErrInternalServerError
		}
		devices = append(devices, d)
	}
	if rows.Err() != nil {
		return fiber.ErrInternalServerError
	}
	return c.JSON(map[string][]models.Device{"devices": devices})
}

type share struct {
	ID      string `json:"id"`
	ImageID string `json:"image_id"`
	Created string `json:"created_at"`
	URL     string `json:"url,omitempty"`
	secret  string
}

func newShare(c fiber.Ctx, imageID string) *share {
	secret := rand.Text()
	return &share{
		ID: rand.Text(), ImageID: imageID, Created: time.Now().UTC().Format(time.RFC3339Nano),
		URL: origin(c) + "/s/" + secret, secret: secret,
	}
}

type executor interface {
	Exec(string, ...any) (sql.Result, error)
}

func (link *share) insert(db executor, uid int64) error {
	res, err := db.Exec("INSERT INTO shares(id,image_id,digest,created_at,user_id) SELECT ?,id,?,?,user_id FROM images WHERE id=? AND user_id=?", link.ID, middleware.Digest(link.secret), link.Created, link.ImageID, uid)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *server) createShare(c fiber.Ctx) error {
	link := newShare(c, c.Params("id"))
	err := link.insert(s.db, middleware.UserID(c))
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}
	if err != nil {
		return fiber.ErrInternalServerError
	}
	return c.Status(201).JSON(link)
}

func (s *server) listShares(c fiber.Ctx) error {
	rows, err := s.db.Query("SELECT id,image_id,created_at FROM shares WHERE user_id=? ORDER BY rowid DESC", middleware.UserID(c))
	if err != nil {
		return fiber.ErrInternalServerError
	}
	defer rows.Close()
	links := []share{}
	for rows.Next() {
		var link share
		if rows.Scan(&link.ID, &link.ImageID, &link.Created) != nil {
			return fiber.ErrInternalServerError
		}
		links = append(links, link)
	}
	if rows.Err() != nil {
		return fiber.ErrInternalServerError
	}
	return c.JSON(map[string][]share{"shares": links})
}

func (s *server) revokeDevice(c fiber.Ctx) error {
	return s.revoke(c, "DELETE FROM devices WHERE id=? AND user_id=?", c.Params("id"))
}

func (s *server) revokeShare(c fiber.Ctx) error {
	return s.revoke(c, "DELETE FROM shares WHERE id=? AND user_id=?", c.Params("id"))
}

func (s *server) revoke(c fiber.Ctx, stmt, id string) error {
	res, err := s.db.Exec(stmt, id, middleware.UserID(c))
	if err != nil {
		return fiber.ErrInternalServerError
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fiber.ErrInternalServerError
	}
	if n == 0 {
		return fiber.ErrNotFound
	}
	return c.SendStatus(204)
}

func (s *server) publicImage(c fiber.Ctx) error {
	var id, mime string
	err := s.db.QueryRow("SELECT images.id,images.mime FROM shares JOIN images ON images.id=shares.image_id AND images.user_id=shares.user_id WHERE shares.digest=?", middleware.Digest(c.Params("secret"))).Scan(&id, &mime)
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}
	if err != nil {
		return err
	}
	c.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	return s.sendImage(c, id, "original", mime)
}
