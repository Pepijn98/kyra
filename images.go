package main

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type item struct {
	ID        string `json:"id"`
	MIME      string `json:"mime"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Size      int    `json:"size"`
	SHA256    string `json:"sha256"`
	Created   string `json:"created_at"`
	Original  string `json:"original_url"`
	Thumbnail string `json:"thumbnail_url"`
	Preview   string `json:"preview_url"`
}

func (i *item) links() {
	base := "/api/v2/images/" + i.ID + "/"
	i.Original = base + "original"
	i.Thumbnail = base + "thumbnail"
	i.Preview = i.Original
	if max(i.Width, i.Height) > 2000 {
		i.Preview = base + "preview"
	}
}

func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	s.handleUpload(w, r, nil)
}

func (s *server) handleUpload(w http.ResponseWriter, r *http.Request, deviceKey []byte) {
	select {
	case s.uploads <- struct{}{}:
		defer func() { <-s.uploads }()
	default:
		fail(w, 429)
		return
	}
	const limit = 16 << 20
	r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, 400)
		return
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "image" {
		fail(w, 400)
		return
	}
	data, err := io.ReadAll(io.LimitReader(part, limit+1))
	if len(data) > limit {
		fail(w, 413)
		return
	}
	if err != nil {
		fail(w, 400)
		return
	}
	if _, err = mr.NextPart(); err != io.EOF {
		fail(w, 400)
		return
	}
	i, files, err := process(data)
	if err != nil {
		fail(w, 415)
		return
	}
	i.ID = rand.Text()
	i.Created = time.Now().UTC().Format(time.RFC3339Nano)
	i.links()
	var link *share
	if r.URL.Path == "/api/v2/images/shared" {
		link = newShare(r, i.ID)
	}
	if err = s.save(i, files, link, deviceKey); err != nil {
		if errors.Is(err, errRevoked) {
			fail(w, 401)
			return
		}
		log.Print(err)
		fail(w, 500)
		return
	}
	if link != nil {
		respond(w, 201, link)
		return
	}
	respond(w, 201, i)
}

func (s *server) save(i item, files map[string][]byte, link *share, deviceKey []byte) (err error) {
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
	if _, err = tx.Exec("INSERT INTO images(id,mime,width,height,size,sha256,created_at) VALUES(?,?,?,?,?,?,?)", i.ID, i.MIME, i.Width, i.Height, i.Size, i.SHA256, i.Created); err != nil {
		return err
	}
	// Recheck after the upload, under the write lock, in case the device was revoked.
	if deviceKey != nil && !deviceExists(tx, deviceKey) {
		return errRevoked
	}
	if link != nil {
		if err = link.insert(tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), "SELECT id,mime,width,height,size,sha256,created_at FROM images ORDER BY rowid DESC LIMIT 100")
	if err != nil {
		fail(w, 500)
		return
	}
	defer rows.Close()
	items := []item{}
	for rows.Next() {
		var i item
		if err = rows.Scan(&i.ID, &i.MIME, &i.Width, &i.Height, &i.Size, &i.SHA256, &i.Created); err != nil {
			fail(w, 500)
			return
		}
		i.links()
		items = append(items, i)
	}
	if rows.Err() != nil {
		fail(w, 500)
		return
	}
	respond(w, 200, map[string][]item{"images": items})
}

func (s *server) retrieve(w http.ResponseWriter, r *http.Request) {
	id, kind := r.PathValue("id"), r.PathValue("kind")
	if kind != "original" && kind != "thumbnail" && kind != "preview" {
		fail(w, 404)
		return
	}
	var mime string
	err := s.db.QueryRowContext(r.Context(), "SELECT mime FROM images WHERE id=?", id).Scan(&mime)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404)
		return
	}
	if err != nil {
		fail(w, 500)
		return
	}
	if kind != "original" {
		mime = "image/jpeg"
	}
	w.Header().Set("Content-Type", mime)
	http.ServeFile(w, r, filepath.Join(s.dir, id, kind))
}
