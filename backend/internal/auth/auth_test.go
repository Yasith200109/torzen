package auth_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"torzen/backend/internal/auth"
	"torzen/backend/internal/auth/authtest"
)

func setup(t *testing.T) (*auth.Service, *authtest.Store, *authtest.Mailer) {
	t.Helper()
	st, ml := authtest.NewStore(), &authtest.Mailer{}
	svc, err := auth.NewService(st, authtest.Hasher{}, ml, "https://torzen.test/", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return svc, st, ml
}

var ctx = context.Background()

func TestNormalizeEmail(t *testing.T) {
	if e, err := auth.NormalizeEmail("  Me@Example.COM "); err != nil || e != "me@example.com" {
		t.Fatalf("%q %v", e, err)
	}
	for _, bad := range []string{"", "a", "a@b", "a b@c.com", "\"a\"@c.com", "Bob <a@c.com>", "a@c.com\r\nBcc: x@y.z", "a@@c.com", strings.Repeat("a", 250) + "@c.com"} {
		if _, err := auth.NormalizeEmail(bad); !errors.Is(err, auth.ErrInvalidEmail) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestRegisterVerifyLoginLogout(t *testing.T) {
	svc, st, ml := setup(t)
	if err := svc.Register(ctx, "a@x.com", "short"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Fatalf("weak password: %v", err)
	}
	if err := svc.Register(ctx, "a@x.com", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ml.Last().Body, "https://torzen.test/verify?token=") {
		t.Fatalf("mail: %q", ml.Last().Body)
	}
	if err := svc.VerifyEmail(ctx, ml.Token()); err != nil {
		t.Fatal(err)
	}
	if err := svc.VerifyEmail(ctx, ml.Token()); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("token reuse: %v", err)
	}
	if _, _, err := svc.Login(ctx, "a@x.com", "wrong password!", "ua"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, _, err := svc.Login(ctx, "nobody@x.com", "correct horse battery", "ua"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("unknown user: %v", err)
	}
	tok, u, err := svc.Login(ctx, "A@X.com", "correct horse battery", "ua")
	if err != nil || !u.EmailVerified || u.Role != auth.RoleUser {
		t.Fatalf("%+v %v", u, err)
	}
	if got, err := svc.Authenticate(ctx, tok); err != nil || got.ID != u.ID {
		t.Fatalf("%+v %v", got, err)
	}
	if err := svc.Logout(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("after logout: %v", err)
	}
	_ = st
}

func TestRegisterExistingEmailIsIndistinguishable(t *testing.T) {
	svc, _, ml := setup(t)
	_ = svc.Register(ctx, "a@x.com", "correct horse battery")
	if err := svc.Register(ctx, "a@x.com", "another long password"); err != nil {
		t.Fatalf("duplicate must look like success: %v", err)
	}
	if !strings.Contains(ml.Last().Body, "already exists") {
		t.Fatalf("owner should be told: %q", ml.Last().Body)
	}
}

func TestSuspendedAccount(t *testing.T) {
	svc, st, _ := setup(t)
	_ = svc.Register(ctx, "a@x.com", "correct horse battery")
	tok, _, _ := svc.Login(ctx, "a@x.com", "correct horse battery", "")
	st.Suspend("a@x.com")
	if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("suspended session still valid: %v", err)
	}
	if _, _, err := svc.Login(ctx, "a@x.com", "correct horse battery", ""); !errors.Is(err, auth.ErrSuspended) {
		t.Fatalf("login: %v", err)
	}
	if _, _, err := svc.Login(ctx, "a@x.com", "wrong password!!", ""); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("suspension must not leak without the password: %v", err)
	}
}

func TestPasswordReset(t *testing.T) {
	svc, st, ml := setup(t)
	_ = svc.Register(ctx, "a@x.com", "correct horse battery")
	tok, _, _ := svc.Login(ctx, "a@x.com", "correct horse battery", "")
	n := len(ml.Sent)
	if err := svc.RequestReset(ctx, "nobody@x.com"); err != nil || len(ml.Sent) != n {
		t.Fatal("unknown address must be silent")
	}
	if err := svc.RequestReset(ctx, "a@x.com"); err != nil {
		t.Fatal(err)
	}
	reset := ml.Token()
	if err := svc.VerifyEmail(ctx, reset); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("reset token accepted as verify token: %v", err)
	}
	if err := svc.ResetPassword(ctx, reset, "short"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Fatal(err)
	}
	if err := svc.ResetPassword(ctx, reset, "a brand new passphrase"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResetPassword(ctx, reset, "yet another passphrase"); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("reuse: %v", err)
	}
	if _, err := svc.Authenticate(ctx, tok); err == nil {
		t.Fatal("old session survived password reset")
	}
	if _, _, err := svc.Login(ctx, "a@x.com", "a brand new passphrase", ""); err != nil {
		t.Fatal(err)
	}
	_ = st
}

func TestCSRF(t *testing.T) {
	a, b := auth.CSRFToken("session-a"), auth.CSRFToken("session-b")
	if a == b || !auth.CSRFValid("session-a", a) || auth.CSRFValid("session-a", b) || auth.CSRFValid("session-a", "") {
		t.Fatal("csrf derivation broken")
	}
}

func TestSessionExpiry(t *testing.T) {
	st := authtest.NewStore()
	u, _ := st.CreateUser(ctx, auth.NewUser{Email: "a@x.com", Role: "user"})
	_ = st.CreateSession(ctx, u.ID, []byte("h"), "", time.Now().Add(-time.Second))
	if _, err := st.UserBySession(ctx, []byte("h"), time.Now()); !errors.Is(err, auth.ErrNotFound) {
		t.Fatal("expired session returned")
	}
}
