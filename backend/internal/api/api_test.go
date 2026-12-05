package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func handler(burst int) http.Handler {
	return New(Config{Version: "test", MaxUploadBytes: 1024, RatePerSecond: 0.001, RateBurst: burst},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func do(h http.Handler, method, path, ctype, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestRoutes(t *testing.T) {
	h := handler(100)
	const bt, js = "application/x-bittorrent", "application/json"
	valid := "d4:infod6:lengthi1e4:name1:a12:piece lengthi16384e6:pieces20:" + strings.Repeat("x", 20) + "ee"
	cases := []struct {
		method, path, ctype, body string
		status                    int
	}{
		{"GET", "/healthz", "", "", 200},
		{"GET", "/api/v1/version", "", "", 200},
		{"POST", "/api/v1/inspect/magnet", js, `{"uri":"magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"}`, 200},
		{"POST", "/api/v1/inspect/magnet", js, `{"uri":"nope"}`, 422},
		{"POST", "/api/v1/inspect/magnet", js, `{`, 400},
		{"POST", "/api/v1/inspect/magnet", js, `{"uri":"x"}{}`, 400},
		{"POST", "/api/v1/inspect/magnet", "text/plain", `{}`, 415},
		{"POST", "/api/v1/inspect/torrent", bt, valid, 200},
		{"POST", "/api/v1/inspect/torrent", bt, "junk", 422},
		{"POST", "/api/v1/inspect/torrent", bt, strings.Repeat("x", 2048), 413},
		{"POST", "/api/v1/inspect/torrent", "text/plain", valid, 415},
		{"GET", "/api/v1/inspect/torrent", "", "", 405},
		{"GET", "/nope", "", "", 404},
	}
	for _, c := range cases {
		w := do(h, c.method, c.path, c.ctype, c.body)
		if w.Code != c.status {
			t.Errorf("%s %s %.30q: got %d want %d (%s)", c.method, c.path, c.body, w.Code, c.status, w.Body)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: missing security header", c.path)
		}
	}
}

func TestRateLimitIgnoresSpoofedHeader(t *testing.T) {
	h := handler(1)
	for i, want := range []int{415, 429} {
		r := httptest.NewRequest("POST", "/api/v1/inspect/magnet", nil)
		r.Header.Set("X-Real-IP", []string{"1.1.1.1", "2.2.2.2"}[i])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("request %d: got %d want %d", i, w.Code, want)
		}
	}
}
