package routes

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Pepijn98/kyra/middleware"
	"github.com/Pepijn98/kyra/models"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// Use the listener address, never an untrusted request Host.
func (s *server) origin(c fiber.Ctx) string {
	if s.publicOrigin != "" {
		return s.publicOrigin
	}
	addr := c.RequestCtx().LocalAddr().(*net.TCPAddr)
	return "http://127.0.0.1:" + strconv.Itoa(addr.Port)
}

func readUpload(c fiber.Ctx, field string) ([]byte, string, error) {
	media, params, err := mime.ParseMediaType(c.Get("Content-Type"))
	if err != nil || media != "multipart/form-data" || params["boundary"] == "" {
		return nil, "", fiber.ErrBadRequest
	}
	mr := multipart.NewReader(bytes.NewReader(c.BodyRaw()), params["boundary"])
	part, err := mr.NextPart()
	if err != nil || part.FormName() != field {
		return nil, "", fiber.ErrBadRequest
	}
	const limit = 16 << 20
	data, err := io.ReadAll(io.LimitReader(part, limit+1))
	if len(data) > limit {
		return nil, "", fiber.ErrRequestEntityTooLarge
	}
	if err != nil {
		return nil, "", fiber.ErrBadRequest
	}
	if _, err = mr.NextPart(); err != io.EOF {
		return nil, "", fiber.ErrBadRequest
	}
	return data, part.FileName(), nil
}

var extension = regexp.MustCompile(`^\.[a-z0-9]{1,16}$`)

func (s *server) uploadFile(c fiber.Ctx) error {
	data, name, err := readUpload(c, "file")
	if err != nil {
		return err
	}
	user := middleware.UserID(c)
	ext := strings.ToLower(filepath.Ext(name))
	if !extension.MatchString(ext) {
		ext = ".bin"
	}
	f := models.File{ID: rand.Text(), Size: len(data), Created: s.now().UTC().Format(time.RFC3339Nano)}
	f.Name = f.ID + ext
	path := "/files/" + user.String() + "/" + f.Name
	f.URL = s.origin(c) + path
	err = s.save(c, map[string][]byte{path: data}, "INSERT INTO files(id,name,size,created_at,user_id) VALUES(?,?,?,?,?)", f.ID, f.Name, f.Size, f.Created, user)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(f)
}

func (s *server) listFiles(c fiber.Ctx) error {
	user := middleware.UserID(c)
	rows, err := s.db.Query("SELECT id,name,size,created_at FROM files WHERE user_id=? ORDER BY rowid DESC LIMIT 100", user)
	if err != nil {
		return err
	}
	defer rows.Close()
	files := []models.File{}
	for rows.Next() {
		var f models.File
		if err := rows.Scan(&f.ID, &f.Name, &f.Size, &f.Created); err != nil {
			return err
		}
		f.URL = s.origin(c) + "/files/" + user.String() + "/" + f.Name
		files = append(files, f)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return c.JSON(fiber.Map{"files": files})
}

// Write only server-generated paths and never overwrite an existing upload.
func (s *server) save(c fiber.Ctx, files map[string][]byte, statement string, args ...any) (err error) {
	root, err := os.OpenRoot(s.uploadsDir)
	if err != nil {
		return err
	}
	defer root.Close()
	var created []string
	defer func() {
		if err != nil {
			for _, name := range created {
				err = errors.Join(err, root.Remove(name))
			}
		}
	}()
	for url, data := range files {
		name := filepath.FromSlash(strings.TrimPrefix(url, "/"))
		if err = root.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return err
		}
		file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		created = append(created, name)
		_, writeErr := file.Write(data)
		if err = errors.Join(writeErr, file.Close()); err != nil {
			return err
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(statement, args...); err != nil {
		return err
	}
	// A token rotated during processing must not publish the upload.
	if key, ok := c.Locals("uploadKey").([]byte); ok {
		var valid int
		err = tx.QueryRow("SELECT 1 FROM users WHERE id=? AND token_hash=?", middleware.UserID(c), key).Scan(&valid)
		if errors.Is(err, sql.ErrNoRows) {
			return fiber.ErrUnauthorized
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Only generated filenames are public. No directory indexes or arbitrary paths.
var publicName = regexp.MustCompile(`^[A-Z2-7]{26,}\.[a-z0-9]{1,16}$`)

func (s *server) staticUpload(kind string) fiber.Handler {
	return func(c fiber.Ctx) error {
		user, name := c.Params("uuid"), c.Params("name")
		if len(user) != 36 || uuid.Validate(user) != nil || !publicName.MatchString(name) {
			return fiber.ErrNotFound
		}
		mime := "application/octet-stream"
		if kind == "files" {
			c.Set("Content-Disposition", "attachment; filename="+name)
		} else {
			switch filepath.Ext(name) {
			case ".png":
				mime = "image/png"
			case ".jpeg":
				mime = "image/jpeg"
			default:
				return fiber.ErrNotFound
			}
		}
		c.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		return sendFile(c, s.uploadsDir, kind+"/"+user+"/"+name, mime)
	}
}

func sendFile(c fiber.Ctx, dir, name, mime string) error {
	file, err := os.OpenInRoot(dir, filepath.FromSlash(name))
	if err != nil {
		return fiber.ErrNotFound
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return fiber.ErrNotFound
	}
	c.Set("Content-Type", mime)
	return c.SendStream(file, int(info.Size()))
}

func (s *server) shareX(c fiber.Ctx) error {
	if c.Locals("uploadKey") == nil {
		return fiber.ErrForbidden
	}
	c.Set("Content-Disposition", `attachment; filename="kyra.sxcu"`)
	return c.JSON(fiber.Map{
		"Version": "17.0.0", "Name": "Kyra", "DestinationType": "ImageUploader",
		"RequestMethod": "POST", "RequestURL": s.origin(c) + "/api/v2/images",
		"Headers": fiber.Map{"Authorization": c.Get("Authorization")},
		"Body":    "MultipartFormData", "FileFormName": "image", "URL": "{json:url}", "ErrorMessage": "{json:error}",
	})
}
