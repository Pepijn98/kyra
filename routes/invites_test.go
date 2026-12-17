package routes

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pepijn98/kyra/database"
	"github.com/Pepijn98/kyra/middleware"
	"github.com/Pepijn98/kyra/models"
	"github.com/gofiber/fiber/v3"
)

func TestInvitedUploader(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	const pass = "test only password"
	check(t, database.Initialize(dir, "owner@example.test", pass))
	s, err := openServer(dir)
	check(t, err)
	defer s.db.Close()
	host := serve(t, s)
	defer host.Close()
	call := inviteRequests(t, host)
	owner := call("POST", "/auth/login", "", credentials{Email: "owner@example.test", Password: pass}, 200)["token"].(string)
	call("POST", "/invites", "", nil, 401)
	invite := call("POST", "/invites", owner, nil, 201)["invite"].(string)
	member := credentials{Email: "member@example.test", Password: pass}
	call("POST", "/auth/register", "", member, 403)
	member.Invite = invite
	call("POST", "/auth/register", "", credentials{Email: "@", Password: pass, Invite: invite}, 400)
	call("POST", "/auth/register", "", credentials{Email: "Member <member@example.test>", Password: pass, Invite: invite}, 400)
	call("POST", "/auth/register", "", credentials{Email: "owner@example.test", Password: pass, Invite: invite}, 409)
	call("POST", "/auth/register", "", member, 201)
	call("POST", "/auth/register", "", credentials{Email: "other@example.test", Password: pass, Invite: invite}, 403)
	member.Invite = ""
	token := call("POST", "/auth/login", "", member, 200)["token"].(string)
	call("POST", "/invites", token, nil, 403)
	export := call("POST", "/devices/sharex.sxcu", token, map[string]string{"name": "Member PC"}, 201)
	auth := export["Headers"].(map[string]any)["Authorization"].(string)
	pending := call("POST", "/invites", owner, nil, 201)
	path := "/invites/" + pending["id"].(string)
	for who, status := range map[string]int{"": 401, token: 403, strings.TrimPrefix(auth, "Bearer "): 401} {
		call("GET", "/invites", who, nil, status)
		call("POST", "/invites", who, nil, status)
		call("DELETE", path, who, nil, status)
	}
	call("DELETE", path, owner, nil, 204)
	devices := call("GET", "/devices", token, nil, 200)["devices"].([]any)
	deviceID := devices[0].(map[string]any)["id"].(string)
	call("DELETE", "/devices/"+deviceID, owner, nil, 404)
	src := picture(t, 30, 20, false)
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("image", "pic.png")
	check(t, err)
	_, err = part.Write(src)
	check(t, err)
	check(t, writer.Close())
	req, err := http.NewRequest("POST", host.URL+"/api/v2/images/shared", &buf)
	check(t, err)
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := host.Client().Do(req)
	check(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatal(resp.Status)
	}
	var link share
	check(t, json.NewDecoder(resp.Body).Decode(&link))
	for _, name := range []string{"devices", "images", "shares"} {
		for account, want := range map[string]int{owner: 0, token: 1} {
			list := call("GET", "/"+name, account, nil, 200)[name].([]any)
			if len(list) != want {
				t.Fatalf("%s list has %d items, expected %d", name, len(list), want)
			}
		}
	}
	call("DELETE", "/devices/"+deviceID, token, nil, 204)
	call("GET", "/images/"+link.ImageID+"/original", owner, nil, 404)
	call("POST", "/images/"+link.ImageID+"/shares", owner, nil, 404)
	call("DELETE", "/shares/"+link.ID, owner, nil, 404)
	download, err := host.Client().Get(link.URL)
	check(t, err)
	defer download.Body.Close()
	data, err := io.ReadAll(download.Body)
	check(t, err)
	if download.StatusCode != 200 || !bytes.Equal(src, data) {
		t.Fatal("anonymous download failed")
	}
	call("DELETE", "/shares/"+link.ID, token, nil, 204)
	revoked, err := host.Client().Get(link.URL)
	check(t, err)
	defer revoked.Body.Close()
	if revoked.StatusCode != 404 {
		t.Fatal("revoked member link is still active")
	}
}

func inviteRequests(t *testing.T, host *testHost) func(string, string, string, any, int) map[string]any {
	return func(method, path, token string, body any, status int) map[string]any {
		t.Helper()
		data, err := json.Marshal(body)
		check(t, err)
		req, err := http.NewRequest(method, host.URL+"/api/v2"+path, bytes.NewReader(data))
		check(t, err)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := host.Client().Do(req)
		check(t, err)
		defer resp.Body.Close()
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable credential response")
		}
		if resp.StatusCode != status {
			t.Fatalf("%s %s got %d want %d", method, path, resp.StatusCode, status)
		}
		var out map[string]any
		if status == 200 || status == 201 {
			check(t, json.NewDecoder(resp.Body).Decode(&out))
		}
		return out
	}
}

func TestInviteLifecycle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	const pass = "test only password"
	check(t, database.Initialize(dir, "owner@example.test", pass))
	start := time.Date(2026, 12, 17, 12, 0, 0, 123, time.UTC)
	var clock atomic.Int64
	clock.Store(start.UnixNano())
	var s *server
	var host *testHost
	launch := func() {
		var err error
		s, err = openServer(dir)
		check(t, err)
		s.now = func() time.Time { return time.Unix(0, clock.Load()) }
		s.auth.Add("owner", models.Session{UserID: 1, Expires: time.Now().Add(time.Hour)})
		host = serve(t, s)
	}
	stop := func() { host.Close(); check(t, s.db.Close()) }
	launch()
	defer stop()
	call := inviteRequests(t, host)
	issue := func() map[string]any { return call("POST", "/invites", "owner", nil, 201) }
	list := func() []any { return call("GET", "/invites", "owner", nil, 200)["invites"].([]any) }
	expiry := start.Add(7 * 24 * time.Hour)
	first := issue()
	code, id := first["invite"].(string), first["id"].(string)
	if code == id || id == "" || code == "" || first["created_at"] != start.Format(time.RFC3339Nano) || first["expires_at"] != expiry.Format(time.RFC3339Nano) {
		t.Fatal("invalid invitation metadata")
	}
	var hash []byte
	check(t, s.db.QueryRow("SELECT digest FROM invites WHERE id=?", id).Scan(&hash))
	if !bytes.Equal(hash, middleware.Digest(code)) {
		t.Fatal("wrong stored digest")
	}
	row := list()[0].(map[string]any)
	if len(row) != 4 || row["id"] != id || row["created_at"] != first["created_at"] || row["expires_at"] != first["expires_at"] || row["expired"] != false {
		t.Fatal("unsafe or incomplete listing")
	}
	candidate := credentials{Email: "new@example.test", Password: pass, Invite: id}
	call("POST", "/auth/register", "", candidate, 403)
	candidate.Invite = code
	call("DELETE", "/invites/"+id, "owner", nil, 204)
	// A signup that already completed the initial digest check must still fail
	// if the owner revoked the code during password hashing.
	if err := s.redeemInvite(hash, candidate.Email, []byte("fixture")); err != fiber.ErrForbidden {
		t.Fatal("in-flight signup accepted a revoked invitation")
	}
	call("DELETE", "/invites/"+id, "owner", nil, 404)
	live, stale := issue(), issue()
	stop()
	launch()
	call = inviteRequests(t, host)
	call("POST", "/auth/register", "", candidate, 403)
	if len(list()) != 2 {
		t.Fatal("restart changed pending codes")
	}
	clock.Store(expiry.UnixNano() - 1)
	candidate.Invite = live["invite"].(string)
	call("POST", "/auth/register", "", candidate, 201)
	call("DELETE", "/invites/"+live["id"].(string), "owner", nil, 404)
	candidate.Email = "late@example.test"
	candidate.Invite = stale["invite"].(string)
	for _, offset := range []int64{0, 1} {
		clock.Store(expiry.UnixNano() + offset)
		call("POST", "/auth/register", "", candidate, 403)
	}
	rows := list()
	if len(rows) != 1 || rows[0].(map[string]any)["expired"] != true {
		t.Fatal("expired invite missing")
	}
	call("DELETE", "/invites/"+stale["id"].(string), "owner", nil, 204)
	if len(list()) != 0 {
		t.Fatal("unexpected invitations")
	}
}

func TestExpiryDuringRegistration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	check(t, database.Initialize(dir, "owner@example.test", "test only password"))
	s, err := openServer(dir)
	check(t, err)
	defer s.db.Close()
	now := time.Now()
	var calls atomic.Int32
	s.now = func() time.Time {
		if calls.Add(1) == 1 {
			return now
		}
		return now.Add(time.Second)
	}
	_, err = s.db.Exec("INSERT INTO invites VALUES('pending',?,?,?)", middleware.Digest("fixture"), now.UnixNano(), now.Add(time.Second).UnixNano())
	check(t, err)
	host := serve(t, s)
	defer host.Close()
	inviteRequests(t, host)("POST", "/auth/register", "", credentials{Email: "late@example.test", Password: "test only password", Invite: "fixture"}, 403)
	var count int
	check(t, s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count))
	if calls.Load() != 2 || count != 1 {
		t.Fatal("expiry was not checked at consumption")
	}
}

func TestConcurrentRedemption(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	check(t, database.Initialize(dir, "owner@example.test", "test only password"))
	s, err := openServer(dir)
	check(t, err)
	defer s.db.Close()
	// Allow both requests past the normal single-hash limiter to exercise SQLite.
	s.logins = make(chan struct{}, 2)
	now := time.Now()
	_, err = s.db.Exec("INSERT INTO invites VALUES('pending',?,?,?)", middleware.Digest("fixture"), now.UnixNano(), now.Add(time.Hour).UnixNano())
	check(t, err)
	host := serve(t, s)
	defer host.Close()
	ready := make(chan struct{})
	result := make(chan int, 2)
	for _, email := range []string{"a@example.test", "b@example.test"} {
		body, err := json.Marshal(credentials{Email: email, Password: "test only password", Invite: "fixture"})
		check(t, err)
		go func() {
			<-ready
			resp, err := host.Client().Post(host.URL+"/api/v2/auth/register", "application/json", bytes.NewReader(body))
			if err != nil {
				result <- 0
				return
			}
			resp.Body.Close()
			result <- resp.StatusCode
		}()
	}
	close(ready)
	one, two := <-result, <-result
	if min(one, two) != 201 || max(one, two) != 403 {
		t.Fatalf("unexpected statuses %d %d", one, two)
	}
	var users, invites int
	check(t, s.db.QueryRow("SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM invites)").Scan(&users, &invites))
	if users != 2 || invites != 0 {
		t.Fatal("expected exactly one new account and no remaining code")
	}
}
