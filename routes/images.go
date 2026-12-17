package routes

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Pepijn98/kyra/middleware"
	"github.com/Pepijn98/kyra/models"
	"github.com/Pepijn98/kyra/utils"
	"github.com/gofiber/fiber/v3"
)

func (s *server) upload(c fiber.Ctx) error {
	data, _, err := readUpload(c, "image")
	if err != nil {
		return err
	}
	i, parts, err := utils.Process(data)
	if err != nil {
		return fiber.ErrUnsupportedMediaType
	}
	user, err := s.userUUID(c)
	if err != nil {
		return err
	}
	i.ID = rand.Text()
	i.Name = i.ID + "." + strings.TrimPrefix(i.MIME, "image/")
	i.Created = s.now().UTC().Format(time.RFC3339Nano)
	i.Links(origin(c), user)
	files := map[string][]byte{i.Original: parts["original"], i.Thumbnail: parts["thumbnail"]}
	if preview := parts["preview"]; preview != nil {
		files[i.Preview] = preview
	}
	err = s.save(c, files, `INSERT INTO images(id,mime,width,height,size,sha256,created_at,public_name,user_id)
 VALUES(?,?,?,?,?,?,?,?,?)`, i.ID, i.MIME, i.Width, i.Height, i.Size, i.SHA256, i.Created, i.Name, middleware.UserID(c))
	if err != nil {
		return err
	}
	return c.Status(201).JSON(i)
}

func (s *server) list(c fiber.Ctx) error {
	user, err := s.userUUID(c)
	if err != nil {
		return err
	}
	rows, err := s.db.Query(`SELECT id,mime,width,height,size,sha256,created_at,COALESCE(public_name,'')
 FROM images WHERE user_id=? ORDER BY rowid DESC LIMIT 100`, middleware.UserID(c))
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []models.Image{}
	for rows.Next() {
		var i models.Image
		if err := rows.Scan(&i.ID, &i.MIME, &i.Width, &i.Height, &i.Size, &i.SHA256, &i.Created, &i.Name); err != nil {
			return err
		}
		i.Links(origin(c), user)
		items = append(items, i)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"images": items})
}

// Only pre-migration images use the old authenticated storage layout.
func (s *server) retrieve(c fiber.Ctx) error {
	id, kind := c.Params("id"), c.Params("kind")
	if kind != "original" && kind != "thumbnail" && kind != "preview" {
		return fiber.ErrNotFound
	}
	var mime string
	err := s.db.QueryRow("SELECT mime FROM images WHERE id=? AND user_id=? AND public_name IS NULL", id, middleware.UserID(c)).Scan(&mime)
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}
	if err != nil {
		return err
	}
	if kind != "original" {
		mime = "image/jpeg"
	}
	return sendFile(c, s.dir, id+"/"+kind, mime)
}
