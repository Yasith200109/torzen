package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"torzen/backend/internal/auth"
	"torzen/backend/internal/auth/authtest"
)

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func (c *client) do(method, path, body string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	for _, ck := range w.Result().Cookies() {
		if ck.Name == cookieName {
			if ck.MaxAge < 0 {
				c.cookie = nil
			} else {
				c.cookie = ck
			}
		}
	}
	return w
}

func newClient(t *testing.T) (*client, *authtest.Mailer, *authtest.Store) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	st, ml := authtest.NewStore(), &authtest.Mailer{}
	svc, err := auth.NewService(st, authtest.Hasher{}, ml, "https://torzen.test", log)
	if err != nil {
		t.Fatal(err)
	}
	h := New(Config{Version: "t", MaxUploadBytes: 1024, RatePerSecond: 100, RateBurst: 100, Auth: svc, CookieSecure: true}, log)
	return &client{t: t, h: h}, ml, st
}

func status(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("status %d, want %d: %s", w.Code, want, w.Body)
	}
}

func TestAuthFlow(t *testing.T) {
	c, ml, _ := newClient(t)
	creds := `{"email":"a@x.com","password":"correct horse battery"}`

	status(t, c.do("POST", "/api/v1/auth/register", `{"email":"nope","password":"correct horse battery"}`), 422)
	status(t, c.do("POST", "/api/v1/auth/register", `{"email":"a@x.com","password":"short"}`), 422)
	status(t, c.do("POST", "/api/v1/auth/register", `{"email":"a@x.com","password":"correct horse battery","role":"admin"}`), 400)
	status(t, c.do("POST", "/api/v1/auth/register", creds), 202)
	status(t, c.do("POST", "/api/v1/auth/register", creds), 202) // duplicate looks identical
	status(t, c.do("POST", "/api/v1/auth/verify-email", `{"token":"bogus"}`), 400)
	status(t, c.do("POST", "/api/v1/auth/login", `{"email":"a@x.com","password":"wrong password!"}`), 401)

	// the verification mail was followed by an "already exists" mail; fetch the token from the first
	tok := ml.Sent[0].Body[strings.Index(ml.Sent[0].Body, "token=")+6:]
	status(t, c.do("POST", "/api/v1/auth/verify-email", `{"token":"`+tok+`"}`), 204)

	w := c.do("POST", "/api/v1/auth/login", creds)
	status(t, w, 200)
	ck := w.Result().Cookies()[0]
	if !ck.HttpOnly || !ck.Secure || ck.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie flags: %+v", ck)
	}
	var out struct {
		User      map[string]any `json:"user"`
		CSRFToken string         `json:"csrfToken"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if out.User["email"] != "a@x.com" || out.User["emailVerified"] != true || out.CSRFToken == "" {
		t.Fatalf("%+v", out)
	}
	if _, leaked := out.User["PasswordHash"]; leaked || strings.Contains(w.Body.String(), "test$") {
		t.Fatal("password hash leaked")
	}

	status(t, c.do("GET", "/api/v1/auth/session", ""), 200)
	status(t, c.do("POST", "/api/v1/auth/logout", ""), 403)                          // no CSRF token
	status(t, c.do("POST", "/api/v1/auth/logout", "", "X-CSRF-Token", "wrong"), 403) // wrong token
	status(t, c.do("POST", "/api/v1/auth/logout", "", "X-CSRF-Token", out.CSRFToken), 204)
	status(t, c.do("GET", "/api/v1/auth/session", ""), 401)
}

func TestSessionRoutesRejectAnonymous(t *testing.T) {
	c, _, _ := newClient(t)
	status(t, c.do("GET", "/api/v1/auth/session", ""), 401)
	c.cookie = &http.Cookie{Name: cookieName, Value: "forged"}
	w := c.do("GET", "/api/v1/auth/session", "")
	status(t, w, 401)
}

func TestPasswordResetOverHTTP(t *testing.T) {
	c, ml, st := newClient(t)
	status(t, c.do("POST", "/api/v1/auth/register", `{"email":"a@x.com","password":"correct horse battery"}`), 202)
	status(t, c.do("POST", "/api/v1/auth/login", `{"email":"a@x.com","password":"correct horse battery"}`), 200)
	n := len(ml.Sent)
	status(t, c.do("POST", "/api/v1/auth/reset-request", `{"email":"ghost@x.com"}`), 202)
	if len(ml.Sent) != n {
		t.Fatal("mail sent for unknown address")
	}
	status(t, c.do("POST", "/api/v1/auth/reset-request", `{"email":"a@x.com"}`), 202)
	tok := ml.Token()
	status(t, c.do("POST", "/api/v1/auth/reset", `{"token":"`+tok+`","password":"a brand new passphrase"}`), 204)
	if st.SessionCount() != 0 {
		t.Fatal("sessions survived reset")
	}
	status(t, c.do("POST", "/api/v1/auth/login", `{"email":"a@x.com","password":"a brand new passphrase"}`), 200)
}

func TestLoginRateLimitPerAccount(t *testing.T) {
	c, _, _ := newClient(t)
	got429 := false
	for i := 0; i < 8; i++ {
		if c.do("POST", "/api/v1/auth/login", `{"email":"a@x.com","password":"wrong password!"}`).Code == 429 {
			got429 = true
		}
	}
	if !got429 {
		t.Fatal("no per-account limit")
	}
}

func TestAuthRoutesAbsentWithoutService(t *testing.T) {
	w := do(handler(100), "POST", "/api/v1/auth/login", "application/json", `{}`)
	if w.Code != 404 {
		t.Fatalf("got %d", w.Code)
	}
}
