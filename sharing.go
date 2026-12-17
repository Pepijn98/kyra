package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var errRevoked = errors.New("device revoked")

// Never let an incoming Host header choose where ShareX sends credentials.
func origin(r *http.Request) string {
	addr := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	return "http://127.0.0.1:" + strconv.Itoa(addr.Port)
}

func digest(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

type device struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created string `json:"created_at"`
}

func (s *server) exportDevice(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil {
		fail(w, 400)
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 80 {
		fail(w, 400)
		return
	}
	id, token := rand.Text(), "kd_"+rand.Text()
	_, err := s.db.Exec("INSERT INTO devices(id,name,digest,created_at) VALUES(?,?,?,?)", id, name, digest(token), time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		fail(w, 500)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="kyra-share.sxcu"`)
	w.Header().Set("X-Device-ID", id)
	respond(w, 201, map[string]any{
		"Version":         "17.0.0",
		"Name":            "Kyra - upload and share",
		"DestinationType": "ImageUploader",
		"RequestMethod":   "POST",
		"RequestURL":      origin(r) + "/api/v2/images/shared",
		"Headers":         map[string]string{"Authorization": "Bearer " + token},
		"Body":            "MultipartFormData",
		"FileFormName":    "image",
		"URL":             "{json:url}",
		"ErrorMessage":    "{json:error}",
	})
}

type queryer interface{ QueryRow(string, ...any) *sql.Row }

func deviceExists(db queryer, key []byte) bool {
	var one int
	return db.QueryRow("SELECT 1 FROM devices WHERE digest=?", key).Scan(&one) == nil
}

func (s *server) listDevices(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query("SELECT id,name,created_at FROM devices ORDER BY rowid DESC")
	if err != nil {
		fail(w, 500)
		return
	}
	defer rows.Close()
	devices := []device{}
	for rows.Next() {
		var d device
		if rows.Scan(&d.ID, &d.Name, &d.Created) != nil {
			fail(w, 500)
			return
		}
		devices = append(devices, d)
	}
	if rows.Err() != nil {
		fail(w, 500)
		return
	}
	respond(w, 200, map[string][]device{"devices": devices})
}

type share struct {
	ID      string `json:"id"`
	ImageID string `json:"image_id"`
	Created string `json:"created_at"`
	URL     string `json:"url,omitempty"`
	secret  string
}

func newShare(r *http.Request, imageID string) *share {
	secret := rand.Text()
	return &share{
		ID: rand.Text(), ImageID: imageID, Created: time.Now().UTC().Format(time.RFC3339Nano),
		URL: origin(r) + "/s/" + secret, secret: secret,
	}
}

type executor interface {
	Exec(string, ...any) (sql.Result, error)
}

func (link *share) insert(db executor) error {
	res, err := db.Exec("INSERT INTO shares(id,image_id,digest,created_at) SELECT ?,id,?,? FROM images WHERE id=?", link.ID, digest(link.secret), link.Created, link.ImageID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return sql.ErrNoRows
	}
	return err
}

func (s *server) createShare(w http.ResponseWriter, r *http.Request) {
	link := newShare(r, r.PathValue("id"))
	err := link.insert(s.db)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404)
		return
	}
	if err != nil {
		fail(w, 500)
		return
	}
	respond(w, 201, link)
}

func (s *server) listShares(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query("SELECT id,image_id,created_at FROM shares ORDER BY rowid DESC")
	if err != nil {
		fail(w, 500)
		return
	}
	defer rows.Close()
	links := []share{}
	for rows.Next() {
		var link share
		if rows.Scan(&link.ID, &link.ImageID, &link.Created) != nil {
			fail(w, 500)
			return
		}
		links = append(links, link)
	}
	if rows.Err() != nil {
		fail(w, 500)
		return
	}
	respond(w, 200, map[string][]share{"shares": links})
}

func (s *server) revokeDevice(w http.ResponseWriter, r *http.Request) {
	s.revoke(w, "DELETE FROM devices WHERE id=?", r.PathValue("id"))
}

func (s *server) revokeShare(w http.ResponseWriter, r *http.Request) {
	s.revoke(w, "DELETE FROM shares WHERE id=?", r.PathValue("id"))
}

func (s *server) revoke(w http.ResponseWriter, stmt, id string) {
	res, err := s.db.Exec(stmt, id)
	if err != nil {
		fail(w, 500)
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		fail(w, 500)
		return
	}
	if n == 0 {
		fail(w, 404)
		return
	}
	w.WriteHeader(204)
}

// Check the capability before handling even conditional, HEAD or range requests.
func (s *server) publicImage(w http.ResponseWriter, r *http.Request) {
	var id, mime string
	secret := strings.TrimPrefix(r.URL.Path, "/s/")
	err := s.db.QueryRow("SELECT images.id,images.mime FROM shares JOIN images ON images.id=shares.image_id WHERE shares.digest=?", digest(secret)).Scan(&id, &mime)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404)
		return
	}
	if err != nil {
		fail(w, 500)
		return
	}
	f, err := os.Open(filepath.Join(s.dir, id, "original"))
	if err != nil {
		fail(w, 404)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(w, r, "original", time.Time{}, f)
}
