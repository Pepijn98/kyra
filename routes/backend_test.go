package routes

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pepijn98/kyra/config"
	"github.com/Pepijn98/kyra/database"
	"github.com/Pepijn98/kyra/models"
	"github.com/Pepijn98/kyra/utils"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func picture(t *testing.T, w, h int, jpg bool) []byte {
	var out bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	if jpg {
		check(t, jpeg.Encode(&out, src, nil))
	} else {
		check(t, png.Encode(&out, src))
	}
	return out.Bytes()
}

func dimensions(t *testing.T, data []byte, w, h int) {
	t.Helper()
	im, err := jpeg.Decode(bytes.NewReader(data))
	check(t, err)
	if im.Bounds() != image.Rect(0, 0, w, h) {
		t.Fatal(im.Bounds())
	}
}

func TestProcessing(t *testing.T) {
	for _, c := range []struct{ w, h, tw, th, pw, ph int }{
		{64, 64, 360, 360, 0, 0}, {2000, 1000, 360, 180, 0, 0}, {2400, 1200, 360, 180, 2000, 1000}, {1200, 2400, 180, 360, 1000, 2000},
	} {
		src := picture(t, c.w, c.h, c.w != 64)
		_, files, err := utils.Process(src)
		check(t, err)
		if !bytes.Equal(src, files["original"]) {
			t.Fatal("original changed")
		}
		dimensions(t, files["thumbnail"], c.tw, c.th)
		if c.pw > 0 {
			dimensions(t, files["preview"], c.pw, c.ph)
		} else if files["preview"] != nil {
			t.Fatal("unexpected preview")
		}
	}
	for _, bad := range [][]byte{picture(t, 16385, 1, false), picture(t, 64, 64, false)[:40], []byte("not an image")} {
		if _, _, err := utils.Process(bad); err == nil {
			t.Fatal("accepted invalid image")
		}
	}
}

func TestPrivateFlow(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	const email = "owner@example.test"
	const password = "synthetic test password"
	check(t, database.Initialize(dir, email, password))
	if database.Initialize(dir, email, "another test password") == nil {
		t.Fatal("replaced existing store")
	}
	var host *testHost
	var current *server
	start := func() func() {
		s, err := openServer(dir)
		check(t, err)
		host = serve(t, s)
		current = s
		return func() { host.Close(); check(t, s.db.Close()) }
	}
	stop := start()
	defer func() { stop() }()
	req := func(method, path, token, content string, body []byte, status int) []byte {
		t.Helper()
		r, err := http.NewRequest(method, host.URL+path, bytes.NewReader(body))
		check(t, err)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		r.Header.Set("Content-Type", content)
		res, err := host.Client().Do(r)
		check(t, err)
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		check(t, err)
		if res.StatusCode != status || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s got %d want %d", method, path, res.StatusCode, status)
		}
		return data
	}
	login := func(pass string, status int) string {
		b, _ := json.Marshal(map[string]string{"email": email, "password": pass})
		var response struct{ Token string }
		check(t, json.Unmarshal(req("POST", "/api/v2/auth/login", "", "application/json", b, status), &response))
		if (status == 200) != (response.Token != "") {
			t.Fatal("unexpected token state")
		}
		return response.Token
	}
	login("wrong", 401)
	token := login(password, 200)
	current.auth.Add(token, models.Session{UserID: 1, Expires: time.Now().Add(-time.Second)})
	req("GET", "/api/v2/auth/me", token, "", nil, 401)
	token = login(password, 200)
	const path = "/api/v2/images"
	me := req("GET", "/api/v2/auth/me", token, "", nil, 200)
	if string(bytes.TrimSpace(me)) != "{\"email\":\"owner@example.test\"}" {
		t.Fatal("unexpected profile fields")
	}
	req("POST", path, "", "", nil, 401)
	req("GET", path, "invalid", "", nil, 401)
	upload := func(data []byte, status int) []byte {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		p, err := w.CreateFormFile("image", "../../fake.jpg")
		check(t, err)
		_, err = p.Write(data)
		check(t, err)
		check(t, w.Close())
		return req("POST", path, token, w.FormDataContentType(), buf.Bytes(), status)
	}
	upload([]byte("invalid"), 415)
	upload(make([]byte, 16<<20+1), 413)
	src := picture(t, 64, 64, false)
	var i models.Image
	check(t, json.Unmarshal(upload(src, 201), &i))
	if i.ID == "" || i.SHA256 != fmt.Sprintf("%x", sha256.Sum256(src)) || i.Size != len(src) || i.MIME != "image/png" || i.Preview != i.Original {
		t.Fatal(i)
	}
	verify := func() {
		var list struct{ Images []models.Image }
		check(t, json.Unmarshal(req("GET", path, token, "", nil, 200), &list))
		if len(list.Images) != 1 || list.Images[0] != i {
			t.Fatal("metadata mismatch")
		}
		for _, url := range []string{i.Original, i.Thumbnail, "/images/" + i.ID, "/thumbnails/" + i.ID, path} {
			req("GET", url, "", "", nil, 401)
		}
		if !bytes.Equal(req("GET", i.Original, token, "", nil, 200), src) {
			t.Fatal("original mismatch")
		}
		dimensions(t, req("GET", i.Thumbnail, token, "", nil, 200), 360, 360)
	}
	verify()
	stop()
	stop = func() {}
	stop = start()
	req("GET", i.Original, token, "", nil, 401)
	token = login(password, 200)
	verify()
	var large models.Image
	check(t, json.Unmarshal(upload(picture(t, 2400, 1200, true), 201), &large))
	if large.Preview != path+"/"+large.ID+"/preview" {
		t.Fatal("expected a separate preview URL")
	}
	req("GET", large.Preview, "", "", nil, 401)
	dimensions(t, req("GET", large.Preview, token, "", nil, 200), 2000, 1000)
	req("GET", path+"/"+large.ID+"/unknown", token, "", nil, 404)
	req("GET", path+"/missing/original", token, "", nil, 404)
	req("POST", "/api/v2/auth/logout", token, "", nil, 204)
	req("GET", i.Thumbnail, token, "", nil, 401)
	req("GET", large.Preview, token, "", nil, 401)
}

func TestFailedInsertCleansFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	check(t, database.Initialize(dir, "a@example.test", "test only password"))
	s, err := openServer(dir)
	check(t, err)
	defer s.db.Close()
	_, err = s.db.Exec("DROP TABLE images")
	check(t, err)
	if s.save(1, models.Image{ID: "test"}, map[string][]byte{"original": {1}, "thumbnail": {2}}, nil, nil) == nil {
		t.Fatal("expected failure")
	}
	if _, err = os.Stat(filepath.Join(dir, "test")); !os.IsNotExist(err) {
		t.Fatal("orphan directory")
	}
}

type testHost struct {
	URL   string
	Close func()
}

func (h *testHost) Client() *http.Client { return http.DefaultClient }

func openServer(dir string) (*server, error) {
	db, err := database.Open(dir, config.DefaultInviteTTL)
	if err != nil {
		return nil, err
	}
	return newServer(db, config.Config{DataDir: dir, InviteTTL: config.DefaultInviteTTL}), nil
}

func serve(t *testing.T, s *server) *testHost {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	check(t, err)
	app := s.routes()
	done := make(chan error, 1)
	go func() { done <- app.Listener(ln) }()
	return &testHost{URL: "http://" + ln.Addr().String(), Close: func() { check(t, app.Shutdown()); check(t, <-done) }}
}
