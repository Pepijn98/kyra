package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int) {
	respond(w, status, map[string]string{"error": http.StatusText(status)})
}

func (s *server) routes() http.Handler {
	private := http.NewServeMux()
	private.HandleFunc("GET /api/v2/auth/me", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, map[string]string{"email": s.email}) })
	private.HandleFunc("POST /api/v2/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		delete(s.sessions, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		s.mu.Unlock()
		w.WriteHeader(204)
	})
	private.HandleFunc("GET /api/v2/images", s.list)
	private.HandleFunc("POST /api/v2/images", s.upload)
	private.HandleFunc("POST /api/v2/images/shared", s.upload)
	private.HandleFunc("POST /api/v2/devices/sharex.sxcu", s.exportDevice)
	private.HandleFunc("GET /api/v2/devices", s.listDevices)
	private.HandleFunc("DELETE /api/v2/devices/{id}", s.revokeDevice)
	private.HandleFunc("POST /api/v2/images/{id}/shares", s.createShare)
	private.HandleFunc("GET /api/v2/shares", s.listShares)
	private.HandleFunc("DELETE /api/v2/shares/{id}", s.revokeShare)
	private.HandleFunc("GET /api/v2/images/{id}/{kind}", s.retrieve)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if (r.Method == "GET" || r.Method == "HEAD") && strings.HasPrefix(r.URL.Path, "/s/") {
			s.publicImage(w, r)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/api/v2/auth/login" {
			s.login(w, r)
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		// Device credentials never pass through the owner mux.
		if ok && strings.HasPrefix(token, "kd_") && r.Method == "POST" && (r.URL.Path == "/api/v2/images" || r.URL.Path == "/api/v2/images/shared") {
			key := digest(token)
			if deviceExists(s.db, key) {
				s.handleUpload(w, r, key)
				return
			}
		}
		s.mu.Lock()
		expires := s.sessions[token]
		s.mu.Unlock()
		if !ok || !time.Now().Before(expires) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			fail(w, 401)
			return
		}
		private.ServeHTTP(w, r)
	})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var body struct{ Email, Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		fail(w, 400)
		return
	}
	select {
	case s.logins <- struct{}{}:
		defer func() { <-s.logins }()
	default:
		fail(w, 429)
		return
	}
	if len(body.Password) > 72 || bcrypt.CompareHashAndPassword(s.hash, []byte(body.Password)) != nil || !strings.EqualFold(body.Email, s.email) {
		fail(w, 401)
		return
	}
	token := rand.Text()
	now := time.Now()
	s.mu.Lock()
	for k, expiry := range s.sessions {
		if !expiry.After(now) {
			delete(s.sessions, k)
		}
	}
	s.sessions[token] = now.Add(12 * time.Hour)
	s.mu.Unlock()
	respond(w, 200, map[string]string{"token": token})
}
