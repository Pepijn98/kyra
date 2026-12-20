package routes

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Pepijn98/kyra/database"
)

func TestAccountUploads(t *testing.T) {
	t.Run("loopback", func(t *testing.T) { testAccountUploads(t, "") })
	t.Run("public origin", func(t *testing.T) { testAccountUploads(t, "https://kyra-staging.example.test") })
}

func testAccountUploads(t *testing.T, publicOrigin string) {
	dir := filepath.Join(t.TempDir(), "store")
	const pass = "test only password"
	check(t, database.Initialize(dir, "owner@example.test", pass))
	s, err := openServer(dir)
	check(t, err)
	defer s.db.Close()
	s.publicOrigin = publicOrigin
	host := serve(t, s)
	if publicOrigin == "" {
		publicOrigin = host.URL
	}
	defer host.Close()
	call := inviteRequests(t, host)
	login := func() map[string]any {
		return call("POST", "/auth/login", "", credentials{Email: "owner@example.test", Password: pass}, 200)
	}
	first := login()
	token := first["upload_token"].(string)
	session := first["token"].(string)
	if _, ok := login()["upload_token"]; ok {
		t.Fatal("login replaced the token")
	}
	call("GET", "/images", token, nil, 401)
	call("POST", "/auth/token", token, nil, 401)
	cfg := call("GET", "/sharex.sxcu", token, nil, 200)
	if cfg["RequestURL"] != publicOrigin+"/api/v2/images" || cfg["Headers"].(map[string]any)["Authorization"] != "Bearer "+token || cfg["URL"] != "{json:url}" {
		t.Fatal("incorrect ShareX export")
	}

	upload := func(field, name, key string, src []byte, want int) string {
		t.Helper()
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)
		part, err := writer.CreateFormFile(field, name)
		check(t, err)
		_, err = part.Write(src)
		check(t, err)
		check(t, writer.Close())
		req, err := http.NewRequest("POST", host.URL+"/api/v2/"+field+"s", &buf)
		check(t, err)
		req.Host = "untrusted.invalid"
		req.Header.Set("X-Forwarded-Host", "untrusted.invalid")
		req.Header.Set("X-Forwarded-Proto", "http")
		req.Header.Set("Content-Type", writer.FormDataContentType())
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := host.Client().Do(req)
		check(t, err)
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s got %d want %d", field, resp.StatusCode, want)
		}
		if want != 201 {
			return ""
		}
		var result struct{ URL string }
		check(t, json.NewDecoder(resp.Body).Decode(&result))
		return result.URL
	}
	png := picture(t, 32, 32, false)
	upload("image", "x.png", "", png, 401)
	upload("file", "x.txt", "", png, 401)
	img := upload("image", "../../original.jpg", token, png, 201)
	next := call("POST", "/auth/token", session, nil, 200)["upload_token"].(string)
	upload("image", "x.png", token, png, 401)
	call("GET", "/sharex.sxcu", token, nil, 401)
	file := upload("file", "../../hello.HTML", next, []byte("hello"), 201)
	user := testOwnerID(t, s).String()
	for _, tc := range []struct {
		url, kind, ext string
		data           []byte
	}{{img, "images", ".png", png}, {file, "files", ".html", []byte("hello")}} {
		prefix := publicOrigin + "/" + tc.kind + "/" + user + "/"
		if !strings.HasPrefix(tc.url, prefix) || !strings.HasSuffix(tc.url, tc.ext) {
			t.Fatal("incorrect UUID path", tc.url)
		}
		name := strings.TrimPrefix(tc.url, prefix)
		if !publicName.MatchString(name) {
			t.Fatal("not a random name")
		}
		path := filepath.Join(s.uploadsDir, tc.kind, user, name)
		raw, err := os.ReadFile(path)
		check(t, err)
		if !bytes.Equal(raw, tc.data) {
			t.Fatal("stored bytes changed")
		}
		resp, err := host.Client().Get(host.URL + strings.TrimPrefix(tc.url, publicOrigin))
		check(t, err)
		got, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		check(t, err)
		if resp.StatusCode != 200 || !bytes.Equal(got, tc.data) {
			t.Fatal("wrong content")
		}
		if tc.kind == "files" && (!strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") || resp.Header.Get("Content-Type") != "application/octet-stream") {
			t.Fatal("active file served inline")
		}
	}
	if len(call("GET", "/files", session, nil, 200)["files"].([]any)) != 1 {
		t.Fatal("file not listed")
	}
	for _, path := range []string{"/files/" + user + "/", "/files/" + user + "/kyra.sqlite", "/images/" + user + "/.env", "/s/retired"} {
		resp, err := host.Client().Get(host.URL + path)
		check(t, err)
		resp.Body.Close()
		if resp.StatusCode == 200 {
			t.Fatal("unexpected public path", path)
		}
	}
	_, err = s.db.Exec("DROP TABLE files")
	check(t, err)
	upload("file", "new.txt", next, png, 500)
	entries, err := os.ReadDir(filepath.Join(s.uploadsDir, "files", user))
	check(t, err)
	if len(entries) != 1 {
		t.Fatal("orphaned failed upload")
	}
}
