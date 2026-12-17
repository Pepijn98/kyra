package routes

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/Pepijn98/kyra/database"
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
	call := func(method, path, token string, body any, status int) map[string]any {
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
		if resp.StatusCode != status {
			t.Fatalf("%s %s got %d want %d", method, path, resp.StatusCode, status)
		}
		var out map[string]any
		if status == 200 || status == 201 {
			check(t, json.NewDecoder(resp.Body).Decode(&out))
		}
		return out
	}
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
