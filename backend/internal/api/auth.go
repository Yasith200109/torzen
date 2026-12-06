package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"torzen/backend/internal/auth"
	"torzen/backend/internal/ratelimit"
)

const cookieName = "torzen_session"

type authAPI struct {
	svc          *auth.Service
	log          *slog.Logger
	secure       bool
	trustProxy   bool
	ipLimiter    *ratelimit.Limiter
	emailLimiter *ratelimit.Limiter
}

func (a *authAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", a.limited(a.handleRegister))
	mux.HandleFunc("POST /api/v1/auth/login", a.limited(a.handleLogin))
	mux.HandleFunc("POST /api/v1/auth/logout", a.authed(true, a.handleLogout))
	mux.HandleFunc("GET /api/v1/auth/session", a.authed(false, a.handleSession))
	mux.HandleFunc("POST /api/v1/auth/verify-email", a.limited(a.handleVerify))
	mux.HandleFunc("POST /api/v1/auth/reset-request", a.limited(a.handleResetRequest))
	mux.HandleFunc("POST /api/v1/auth/reset", a.limited(a.handleReset))
}

func (a *authAPI) limited(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.ipLimiter.Allow(clientIP(r, a.trustProxy)) {
			w.Header().Set("Retry-After", "10")
			writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Try again shortly.")
			return
		}
		h(w, r)
	}
}

// authed requires a session; csrf also requires a valid X-CSRF-Token.
func (a *authAPI) authed(csrf bool, h func(http.ResponseWriter, *http.Request, auth.User, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		u, err := a.svc.Authenticate(r.Context(), c.Value)
		if err != nil {
			if !errors.Is(err, auth.ErrUnauthenticated) {
				a.log.Error("authenticate", "error", err)
				writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
				return
			}
			a.clearCookie(w)
			writeError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		if csrf && !auth.CSRFValid(c.Value, r.Header.Get("X-CSRF-Token")) {
			writeError(w, http.StatusForbidden, "csrf", "Missing or invalid CSRF token.")
			return
		}
		h(w, r, u, c.Value)
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send application/json.")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "bad_request", "The request body is not valid.")
		return false
	}
	return true
}

func (a *authAPI) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidEmail):
		writeError(w, http.StatusUnprocessableEntity, "invalid_email", "Enter a valid email address.")
	case errors.Is(err, auth.ErrWeakPassword):
		writeError(w, http.StatusUnprocessableEntity, "weak_password", "Use a password of 10 to 128 characters.")
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Wrong email or password.")
	case errors.Is(err, auth.ErrSuspended):
		writeError(w, http.StatusForbidden, "account_suspended", "This account is suspended.")
	case errors.Is(err, auth.ErrInvalidToken):
		writeError(w, http.StatusBadRequest, "invalid_token", "This link is invalid or has expired.")
	default:
		a.log.Error("auth", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
	}
}

func (a *authAPI) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode})
}

func (a *authAPI) clearCookie(w http.ResponseWriter) { a.setCookie(w, "", -1) }

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *authAPI) handleRegister(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !decodeJSON(w, r, &c) {
		return
	}
	if err := a.svc.Register(r.Context(), c.Email, c.Password); err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "check_email"})
}

func (a *authAPI) handleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !decodeJSON(w, r, &c) {
		return
	}
	if !a.emailLimiter.Allow(strings.ToLower(strings.TrimSpace(c.Email))) {
		w.Header().Set("Retry-After", "12")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts for this account. Try again shortly.")
		return
	}
	tok, u, err := a.svc.Login(r.Context(), c.Email, c.Password, r.UserAgent())
	if err != nil {
		a.fail(w, err)
		return
	}
	a.setCookie(w, tok, int(auth.SessionTTL.Seconds()))
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "csrfToken": auth.CSRFToken(tok)})
}

func (a *authAPI) handleSession(w http.ResponseWriter, _ *http.Request, u auth.User, tok string) {
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "csrfToken": auth.CSRFToken(tok)})
}

func (a *authAPI) handleLogout(w http.ResponseWriter, r *http.Request, _ auth.User, tok string) {
	if err := a.svc.Logout(r.Context(), tok); err != nil {
		a.fail(w, err)
		return
	}
	a.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *authAPI) handleVerify(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if err := a.svc.VerifyEmail(r.Context(), b.Token); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *authAPI) handleResetRequest(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Email string `json:"email"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if !a.emailLimiter.Allow("reset:" + strings.ToLower(strings.TrimSpace(b.Email))) {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "check_email"}) // do not reveal limiting per address
		return
	}
	if err := a.svc.RequestReset(r.Context(), b.Email); err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "check_email"})
}

func (a *authAPI) handleReset(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &b) {
		return
	}
	if err := a.svc.ResetPassword(r.Context(), b.Token, b.Password); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
