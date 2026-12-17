package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Simulate the subset of ShareX's custom uploader format emitted by Kyra.
func TestShareX(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	check(t, initialize(dir, "owner@example.test", "test only password"))
	var s *server
	var host *httptest.Server
	start := func() {
		var err error
		s, err = openServer(dir)
		check(t, err)
		s.sessions["owner"] = time.Now().Add(time.Hour)
		host = httptest.NewServer(s.routes())
	}
	stop := func() { host.Close(); check(t, s.db.Close()) }
	start()
	defer stop()
	const owner = "Bearer owner"
	const api = "/api/v2"
	const images = api + "/images"
	const export = api + "/devices/sharex.sxcu"
	var deviceID string
	request := func(method, path, auth, ct string, data []byte, status int) []byte {
		t.Helper()
		req, err := http.NewRequest(method, host.URL+path, bytes.NewReader(data))
		check(t, err)
		req.Host = "untrusted.invalid"
		if status == 404 && strings.HasPrefix(path, "/s/") {
			req.Header.Set("If-None-Match", "*")
			req.Header.Set("Range", "bytes=0-5")
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		req.Header.Set("Content-Type", ct)
		res, err := host.Client().Do(req)
		check(t, err)
		defer res.Body.Close()
		if res.StatusCode != status || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("got %d, want %d with no-store", res.StatusCode, status)
		}
		if path == export && status == 201 {
			deviceID = res.Header.Get("X-Device-ID")
			if deviceID == "" || !strings.Contains(res.Header.Get("Content-Disposition"), ".sxcu") {
				t.Fatal("missing export headers")
			}
		}
		out, err := io.ReadAll(res.Body)
		check(t, err)
		return out
	}
	get := func(path, auth string, status int) []byte {
		t.Helper()
		return request("GET", path, auth, "", nil, status)
	}
	request("POST", export, owner, "application/json", []byte("{}"), 400)
	var cfg struct {
		RequestURL, RequestMethod, DestinationType, Body, FileFormName, URL string
		Headers                                                             map[string]string
	}
	check(t, json.Unmarshal(request("POST", export, owner, "application/json", []byte(`{"name":"test pc"}`), 201), &cfg))
	if cfg.RequestURL != host.URL+images+"/shared" || cfg.RequestMethod != "POST" || cfg.DestinationType != "ImageUploader" || cfg.Body != "MultipartFormData" || cfg.FileFormName != "image" || cfg.URL != "{json:url}" {
		t.Fatal("invalid uploader")
	}
	auth := cfg.Headers["Authorization"]
	if !strings.HasPrefix(auth, "Bearer kd_") {
		t.Fatal("wrong credential type")
	}
	src := picture(t, 64, 64, false)
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile(cfg.FileFormName, "test.png")
	check(t, err)
	_, err = part.Write(src)
	check(t, err)
	check(t, writer.Close())
	upload := func(path string, status int) []byte {
		t.Helper()
		return request(cfg.RequestMethod, path, auth, writer.FormDataContentType(), buf.Bytes(), status)
	}
	var private item
	check(t, json.Unmarshal(upload(images, 201), &private))
	if string(get(api+"/shares", owner, 200)) != "{\"shares\":[]}\n" {
		t.Fatal("ordinary upload created link")
	}
	if !bytes.Equal(get(private.Original, owner, 200), src) {
		t.Fatal("private bytes")
	}
	var a, b share
	shared := strings.TrimPrefix(cfg.RequestURL, host.URL)
	check(t, json.Unmarshal(upload(shared, 201), &a))
	if !strings.HasPrefix(a.URL, host.URL+"/s/") || a.ID == "" || a.ImageID == "" {
		t.Fatal("missing share")
	}
	path := strings.TrimPrefix(a.URL, host.URL)
	if !bytes.Equal(get(path, "", 200), src) {
		t.Fatal("public bytes")
	}
	get("/s/"+a.ID, "", 404)
	get("/s/"+a.ImageID, "", 404)
	for _, who := range []string{"", auth} {
		for _, url := range []string{images, private.Original, private.Thumbnail, api + "/auth/me", api + "/shares", api + "/devices", images + "/" + a.ImageID + "/original", images + "/" + a.ImageID + "/thumbnail"} {
			get(url, who, 401)
		}
		request("POST", export, who, "", nil, 401)
		request("POST", images+"/"+private.ID+"/shares", who, "", nil, 401)
		request("DELETE", api+"/devices/"+deviceID, who, "", nil, 401)
		request("DELETE", api+"/shares/"+a.ID, who, "", nil, 401)
	}
	request("POST", images+"/missing/shares", owner, "", nil, 404)
	check(t, json.Unmarshal(request("POST", images+"/"+a.ImageID+"/shares", owner, "", nil, 201), &b))
	if a.URL == b.URL || a.ID == b.ID {
		t.Fatal("reused link")
	}
	devices := string(get(api+"/devices", owner, 200))
	links := string(get(api+"/shares", owner, 200))
	if !strings.Contains(devices, deviceID) || strings.Contains(devices, "kd_") || strings.Contains(links, "/s/") || !strings.Contains(links, a.ID) {
		t.Fatal("unsafe or incomplete listing")
	}
	otherPath := strings.TrimPrefix(b.URL, host.URL)
	stop()
	start()
	get(path, "", 200)
	request("DELETE", api+"/shares/"+a.ID, owner, "", nil, 204)
	get(path, "", 404)
	request("HEAD", path, "", "", nil, 404)
	upload(shared, 201)
	request("DELETE", api+"/devices/"+deviceID, owner, "", nil, 204)
	upload(shared, 401)
	upload(images, 401)
	stop()
	start()
	upload(shared, 401)
	get(path, "", 404)
	if !bytes.Equal(get(otherPath, "", 200), src) {
		t.Fatal("device revoke affected independent link")
	}
	get(images+"/"+a.ImageID+"/original", owner, 200)
	// Simulate revocation during processing, after the initial permission check.
	err = s.save(item{ID: "inflight"}, map[string][]byte{"original": src}, nil, digest(strings.TrimPrefix(auth, "Bearer ")))
	if !errors.Is(err, errRevoked) {
		t.Fatal("late upload committed")
	}
	if _, err = os.Stat(filepath.Join(dir, "inflight")); !os.IsNotExist(err) {
		t.Fatal("late upload files remain")
	}
	var count int
	check(t, s.db.QueryRow("SELECT count(*) FROM images WHERE id='inflight'").Scan(&count))
	if count != 0 {
		t.Fatal("late upload metadata remains")
	}
}

func TestSharedUploadRollback(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	check(t, initialize(dir, "owner@example.test", "test only password"))
	s, err := openServer(dir)
	check(t, err)
	defer s.db.Close()

	// Fail link creation after the files and image metadata have been written.
	_, err = s.db.Exec("DROP TABLE shares")
	check(t, err)
	i, files, err := process(picture(t, 64, 64, false))
	check(t, err)
	i.ID = "rollback"
	link := &share{ID: "test", ImageID: i.ID, secret: "test"}
	if s.save(i, files, link, nil) == nil {
		t.Fatal("expected link creation to fail")
	}
	var count int
	check(t, s.db.QueryRow("SELECT count(*) FROM images").Scan(&count))
	if count != 0 {
		t.Fatal("failed share left image metadata")
	}
	if _, err := os.Stat(filepath.Join(dir, i.ID)); !os.IsNotExist(err) {
		t.Fatal("failed share left image files")
	}
}

func TestUpgradeSharing(t *testing.T) {
	dir := t.TempDir()
	db, err := database(dir)
	check(t, err)
	_, err = db.Exec(schema)
	check(t, err)
	_, err = db.Exec("INSERT INTO owner VALUES(1,'old@example.test',x'1234'); INSERT INTO images VALUES('old','image/png',1,1,1,'digest','then'); CREATE TABLE shares(dummy TEXT)")
	check(t, err)
	// A failure in the second CREATE must leave v1 intact and retryable.
	if upgradeSharing(db) == nil {
		t.Fatal("expected conflicting table")
	}
	var version, count int
	check(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	check(t, db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='devices'").Scan(&count))
	if version != 1 || count != 0 {
		t.Fatal("partial migration")
	}
	_, err = db.Exec("DROP TABLE shares")
	check(t, err)
	check(t, db.Close())
	for range 2 {
		s, err := openServer(dir)
		check(t, err)
		check(t, s.db.QueryRow("PRAGMA user_version").Scan(&version))
		check(t, s.db.QueryRow("SELECT count(*) FROM images WHERE id='old' AND sha256='digest'").Scan(&count))
		if s.email != "old@example.test" || !bytes.Equal(s.hash, []byte{0x12, 0x34}) || version != 2 || count != 1 {
			t.Fatal("migration lost data")
		}
		check(t, s.db.Close())
	}
}
