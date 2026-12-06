// Package auth implements accounts, sessions and one-time tokens.
// It depends only on the Store, Hasher and Mailer interfaces.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

// Errors returned by the package.
var (
	ErrNotFound           = errors.New("not found")
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidEmail       = errors.New("invalid email address")
	ErrWeakPassword       = errors.New("password must be 10 to 128 characters")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrSuspended          = errors.New("account suspended")
	ErrUnauthenticated    = errors.New("not signed in")
	ErrInvalidToken       = errors.New("invalid or expired token")
)

const (
	SessionTTL    = 30 * 24 * time.Hour
	verifyTTL     = 24 * time.Hour
	resetTTL      = time.Hour
	PurposeVerify = "verify_email"
	PurposeReset  = "reset_password"
	RoleUser      = "user"
	RoleAdmin     = "admin"
	StatusActive  = "active"
)

// User is an account.
type User struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	DisplayName   string `json:"displayName"`
	Role          string `json:"role"`
	Status        string `json:"-"`
	EmailVerified bool   `json:"emailVerified"`
	PasswordHash  string `json:"-"`
}

// NewUser describes an account to create.
type NewUser struct {
	Email, PasswordHash, Role string
	Verified                  bool
}

// Store persists accounts. Implementations must treat deleted users as absent.
type Store interface {
	CreateUser(ctx context.Context, u NewUser) (User, error) // ErrEmailTaken
	UserByEmail(ctx context.Context, email string) (User, error)
	CreateSession(ctx context.Context, userID string, tokenHash []byte, userAgent string, expires time.Time) error
	UserBySession(ctx context.Context, tokenHash []byte, now time.Time) (User, error) // unexpired only
	DeleteSession(ctx context.Context, tokenHash []byte) error
	DeleteUserSessions(ctx context.Context, userID string) error
	CreateToken(ctx context.Context, userID, purpose string, tokenHash []byte, expires time.Time) error
	ConsumeToken(ctx context.Context, purpose string, tokenHash []byte, now time.Time) (userID string, err error) // single use
	MarkEmailVerified(ctx context.Context, userID string) error
	SetPassword(ctx context.Context, userID, passwordHash string) error
	Audit(ctx context.Context, userID, action string, detail map[string]any)
}

// Hasher hashes passwords. Verify must not error on a merely wrong password.
type Hasher interface {
	Hash(password string) (string, error)
	Verify(password, hash string) (bool, error)
}

// Mailer delivers email.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// Service is the account API used by the HTTP layer.
type Service struct {
	store     Store
	hasher    Hasher
	mailer    Mailer
	publicURL string
	log       *slog.Logger
	now       func() time.Time
	dummy     string
}

// NewService builds a Service. publicURL is used for links in emails.
func NewService(store Store, hasher Hasher, mailer Mailer, publicURL string, log *slog.Logger) (*Service, error) {
	dummy, err := hasher.Hash("torzen timing equalizer")
	if err != nil {
		return nil, err
	}
	return &Service{store, hasher, mailer, strings.TrimRight(publicURL, "/"), log, time.Now, dummy}, nil
}

// NormalizeEmail validates and lower-cases an address.
func NormalizeEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) < 3 || len(s) > 254 || strings.ContainsAny(s, " \t\r\n\"(),:;<>[]\\") {
		return "", ErrInvalidEmail
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || !strings.Contains(s[strings.LastIndexByte(s, '@')+1:], ".") {
		return "", ErrInvalidEmail
	}
	return strings.ToLower(s), nil
}

func checkPassword(p string) error {
	if n := utf8.RuneCountInString(p); n < 10 || n > 128 || len(p) > 512 {
		return ErrWeakPassword
	}
	return nil
}

func newToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // the OS random source is unavailable; nothing safe can continue
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

// CSRFToken derives the CSRF token for a session token. Nothing extra is stored.
func CSRFToken(sessionToken string) string {
	m := hmac.New(sha256.New, []byte(sessionToken))
	m.Write([]byte("torzen-csrf"))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// CSRFValid compares a presented token in constant time.
func CSRFValid(sessionToken, presented string) bool {
	return hmac.Equal([]byte(CSRFToken(sessionToken)), []byte(presented))
}

// Register creates an account and sends a verification email. It returns nil
// when the address is already registered, so callers cannot probe for accounts.
func (s *Service) Register(ctx context.Context, email, password string) error {
	return s.register(ctx, email, password, RoleUser, false)
}

// CreateAdmin creates a verified administrator (used by the CLI only).
func (s *Service) CreateAdmin(ctx context.Context, email, password string) error {
	return s.register(ctx, email, password, RoleAdmin, true)
}

func (s *Service) register(ctx context.Context, email, password, role string, verified bool) error {
	e, err := NormalizeEmail(email)
	if err != nil {
		return err
	}
	if err := checkPassword(password); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(password) // always hashed, so timing does not reveal existing accounts
	if err != nil {
		return err
	}
	u, err := s.store.CreateUser(ctx, NewUser{Email: e, PasswordHash: hash, Role: role, Verified: verified})
	if errors.Is(err, ErrEmailTaken) {
		s.mail(ctx, e, "Your TORZEN account", "Someone tried to register this address, but an account already exists.\nIf it was you, sign in or reset your password at "+s.publicURL+".")
		return nil
	}
	if err != nil {
		return err
	}
	s.store.Audit(ctx, u.ID, "register", nil)
	if !verified {
		if tok, err := s.issue(ctx, u.ID, PurposeVerify, verifyTTL); err == nil {
			s.mail(ctx, e, "Verify your TORZEN email", fmt.Sprintf("Confirm your address (valid 24 hours):\n%s/verify?token=%s", s.publicURL, tok))
		} else {
			s.log.Error("verify token", "error", err)
		}
	}
	return nil
}

func (s *Service) issue(ctx context.Context, userID, purpose string, ttl time.Duration) (string, error) {
	tok := newToken()
	return tok, s.store.CreateToken(ctx, userID, purpose, hashToken(tok), s.now().Add(ttl))
}

func (s *Service) mail(ctx context.Context, to, subject, body string) {
	if err := s.mailer.Send(ctx, to, subject, body); err != nil {
		s.log.Error("send mail", "subject", subject, "error", err)
	}
}

// Login checks credentials and returns a new session token.
func (s *Service) Login(ctx context.Context, email, password, userAgent string) (string, User, error) {
	e, err := NormalizeEmail(email)
	if err != nil {
		_, _ = s.hasher.Verify(password, s.dummy)
		return "", User{}, ErrInvalidCredentials
	}
	u, err := s.store.UserByEmail(ctx, e)
	if errors.Is(err, ErrNotFound) {
		_, _ = s.hasher.Verify(password, s.dummy)
		return "", User{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", User{}, err
	}
	if ok, err := s.hasher.Verify(password, u.PasswordHash); err != nil || !ok {
		s.store.Audit(ctx, u.ID, "login_failed", nil)
		return "", User{}, ErrInvalidCredentials
	}
	if u.Status != StatusActive {
		return "", User{}, ErrSuspended
	}
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	tok := newToken()
	if err := s.store.CreateSession(ctx, u.ID, hashToken(tok), strings.ToValidUTF8(userAgent, ""), s.now().Add(SessionTTL)); err != nil {
		return "", User{}, err
	}
	s.store.Audit(ctx, u.ID, "login", nil)
	return tok, u, nil
}

// Authenticate resolves a session token to an active user.
func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	if token == "" || len(token) > 128 {
		return User{}, ErrUnauthenticated
	}
	u, err := s.store.UserBySession(ctx, hashToken(token), s.now())
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, err
	}
	if u.Status != StatusActive {
		return User{}, ErrUnauthenticated
	}
	return u, nil
}

// Logout ends one session.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.DeleteSession(ctx, hashToken(token))
}

// VerifyEmail consumes a verification token.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	id, err := s.store.ConsumeToken(ctx, PurposeVerify, hashToken(token), s.now())
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	s.store.Audit(ctx, id, "email_verified", nil)
	return s.store.MarkEmailVerified(ctx, id)
}

// RequestReset emails a reset link if the account exists. It always returns nil
// for unknown addresses.
func (s *Service) RequestReset(ctx context.Context, email string) error {
	e, err := NormalizeEmail(email)
	if err != nil {
		return nil
	}
	u, err := s.store.UserByEmail(ctx, e)
	if errors.Is(err, ErrNotFound) || (err == nil && u.Status != StatusActive) {
		return nil
	}
	if err != nil {
		return err
	}
	tok, err := s.issue(ctx, u.ID, PurposeReset, resetTTL)
	if err != nil {
		return err
	}
	s.store.Audit(ctx, u.ID, "reset_requested", nil)
	s.mail(ctx, e, "Reset your TORZEN password", fmt.Sprintf("Choose a new password (valid 1 hour):\n%s/reset?token=%s\nIf you did not ask for this, ignore this email.", s.publicURL, tok))
	return nil
}

// ResetPassword sets a new password and signs out every session.
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	if err := checkPassword(newPassword); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(newPassword)
	if err != nil {
		return err
	}
	id, err := s.store.ConsumeToken(ctx, PurposeReset, hashToken(token), s.now())
	if errors.Is(err, ErrNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}
	if err := s.store.SetPassword(ctx, id, hash); err != nil {
		return err
	}
	s.store.Audit(ctx, id, "password_reset", nil)
	return s.store.DeleteUserSessions(ctx, id)
}
