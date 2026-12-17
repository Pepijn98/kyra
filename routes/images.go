package routes

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"time"

	"github.com/Pepijn98/kyra/middleware"
	"github.com/Pepijn98/kyra/models"
	"github.com/Pepijn98/kyra/utils"
	"github.com/gofiber/fiber/v3"
)

func (s *server) upload(c fiber.Ctx) error { return s.handleUpload(c, false) }

func (s *server) uploadShared(c fiber.Ctx) error { return s.handleUpload(c, true) }

func (s *server) handleUpload(c fiber.Ctx, shared bool) error {
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		return fiber.ErrTooManyRequests
	}
	media, params, err := mime.ParseMediaType(c.Get("Content-Type"))
	if err != nil || media != "multipart/form-data" || params["boundary"] == "" {
		return fiber.ErrBadRequest
	}
	mr := multipart.NewReader(bytes.NewReader(c.BodyRaw()), params["boundary"])
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "image" {
		return fiber.ErrBadRequest
	}
	const limit = 16 << 20
	data, err := io.ReadAll(io.LimitReader(part, limit+1))
	if len(data) > limit {
		return fiber.ErrRequestEntityTooLarge
	}
	if err != nil {
		return fiber.ErrBadRequest
	}
	if _, err = mr.NextPart(); err != io.EOF {
		return fiber.ErrBadRequest
	}
	i, files, err := utils.Process(data)
	if err != nil {
		return fiber.ErrUnsupportedMediaType
	}
	i.ID = rand.Text()
	i.Created = time.Now().UTC().Format(time.RFC3339Nano)
	i.Links()
	var link *share
	if shared {
		link = newShare(c, i.ID)
	}
	key, _ := c.Locals("device").([]byte)
	if err = s.save(middleware.UserID(c), i, files, link, key); err != nil {
		if errors.Is(err, errRevoked) {
			return fiber.ErrUnauthorized
		}
		return err
	}
	if link != nil {
		return c.Status(201).JSON(link)
	}
	return c.Status(201).JSON(i)
}

func (s *server) save(uid int64, i models.Image, files map[string][]byte, link *share, deviceKey []byte) (err error) {
	dir := filepath.Join(s.dir, i.ID)
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	// Only this request owns the newly created directory.
	defer func() {
		if err != nil {
			if cleanup := os.RemoveAll(dir); cleanup != nil {
				log.Print(cleanup)
			}
		}
	}()
	for name, data := range files {
		if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return err
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("INSERT INTO images(id,mime,width,height,size,sha256,created_at,user_id) VALUES(?,?,?,?,?,?,?,?)", i.ID, i.MIME, i.Width, i.Height, i.Size, i.SHA256, i.Created, uid); err != nil {
		return err
	}
	// Recheck after the upload, under the write lock, in case the device was revoked.
	if deviceKey != nil && !deviceExists(tx, deviceKey, uid) {
		return errRevoked
	}
	if link != nil {
		if err = link.insert(tx, uid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *server) list(c fiber.Ctx) error {
	rows, err := s.db.Query("SELECT id,mime,width,height,size,sha256,created_at FROM images WHERE user_id=? ORDER BY rowid DESC LIMIT 100", middleware.UserID(c))
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []models.Image{}
	for rows.Next() {
		var i models.Image
		if err = rows.Scan(&i.ID, &i.MIME, &i.Width, &i.Height, &i.Size, &i.SHA256, &i.Created); err != nil {
			return err
		}
		i.Links()
		items = append(items, i)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"images": items})
}

func (s *server) retrieve(c fiber.Ctx) error {
	id, kind := c.Params("id"), c.Params("kind")
	if kind != "original" && kind != "thumbnail" && kind != "preview" {
		return fiber.ErrNotFound
	}
	var mime string
	err := s.db.QueryRow("SELECT mime FROM images WHERE id=? AND user_id=?", id, middleware.UserID(c)).Scan(&mime)
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}
	if err != nil {
		return err
	}
	if kind != "original" {
		mime = "image/jpeg"
	}
	return s.sendImage(c, id, kind, mime)
}

func (s *server) sendImage(c fiber.Ctx, id, kind, mime string) error {
	file, err := os.Open(filepath.Join(s.dir, id, kind))
	if err != nil {
		return fiber.ErrNotFound
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return err
	}
	c.Set("Content-Type", mime)
	return c.SendStream(file, int(info.Size()))
}
