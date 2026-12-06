// Package api exposes the TORZEN HTTP API.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"

	"torzen/backend/internal/auth"
	"torzen/backend/internal/magnet"
	"torzen/backend/internal/ratelimit"
	"torzen/backend/internal/torrentfile"
)

// Config holds the API's runtime limits.
type Config struct {
	Version        string
	MaxUploadBytes int64
	RatePerSecond  float64
	RateBurst      int
	// TrustProxy makes X-Real-IP authoritative. Enable only behind the bundled Nginx.
	TrustProxy bool
	// Auth enables /api/v1/auth/*. When nil those routes are not served.
	Auth         *auth.Service
	CookieSecure bool
}

// New builds the HTTP handler.
func New(cfg Config, log *slog.Logger) http.Handler {
	limiter := ratelimit.New(cfg.RatePerSecond, cfg.RateBurst, 50_000)
	// Bounds the memory used by concurrent torrent parsing.
	parsing := make(chan struct{}, 4)
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"version": cfg.Version})
	})

	limited := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !limiter.Allow(clientIP(r, cfg.TrustProxy)) {
				w.Header().Set("Retry-After", "1")
				writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again shortly.")
				return
			}
			h(w, r)
		}
	}

	mux.HandleFunc("POST /api/v1/inspect/magnet", limited(func(w http.ResponseWriter, r *http.Request) {
		// Requiring JSON forces a CORS preflight for cross-site callers.
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send application/json.")
			return
		}
		var body struct {
			URI string `json:"uri"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil || dec.Decode(&struct{}{}) != io.EOF {
			writeError(w, http.StatusBadRequest, "bad_request", "The request body is not valid.")
			return
		}
		info, err := magnet.Parse(body.URI)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_magnet", "That is not a valid magnet link.")
			return
		}
		writeJSON(w, http.StatusOK, info)
	}))

	mux.HandleFunc("POST /api/v1/inspect/torrent", limited(func(w http.ResponseWriter, r *http.Request) {
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/x-bittorrent" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send application/x-bittorrent.")
			return
		}
		select {
		case parsing <- struct{}{}:
			defer func() { <-parsing }()
		default:
			writeError(w, http.StatusServiceUnavailable, "busy", "The server is busy. Try again shortly.")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, cfg.MaxUploadBytes))
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeError(w, http.StatusRequestEntityTooLarge, "too_large", "The torrent file is too large.")
				return
			}
			writeError(w, http.StatusBadRequest, "bad_request", "The upload could not be read.")
			return
		}
		t, err := torrentfile.Parse(data)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, "invalid_torrent", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, t)
	}))

	if cfg.Auth != nil {
		a := &authAPI{svc: cfg.Auth, log: log, secure: cfg.CookieSecure, trustProxy: cfg.TrustProxy,
			ipLimiter:    ratelimit.New(0.5, 10, 50_000), // 10 burst, then one per 2 s
			emailLimiter: ratelimit.New(1.0/12, 5, 50_000)}
		a.register(mux)
	}

	return recoverer(log, securityHeaders(mux))
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
			return ip.String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func recoverer(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Error("panic", "path", r.URL.Path, "error", v)
				writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
