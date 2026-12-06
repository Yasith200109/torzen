package pgstore

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"torzen/backend/internal/auth"
)

// Runs only when TORZEN_TEST_DATABASE_URL points at a disposable PostgreSQL database.
func TestStore(t *testing.T) {
	url := os.Getenv("TORZEN_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TORZEN_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("migrate is not idempotent: %v", err)
	}

	email := "store-test-" + time.Now().Format("150405.000000") + "@example.com"
	u, err := s.CreateUser(ctx, auth.NewUser{Email: email, PasswordHash: "h", Role: "user"})
	if err != nil || u.ID == "" || u.EmailVerified {
		t.Fatalf("%+v %v", u, err)
	}
	if _, err := s.CreateUser(ctx, auth.NewUser{Email: strings.ToUpper(email), PasswordHash: "h", Role: "user"}); !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("duplicate (case-insensitive): %v", err)
	}
	if got, err := s.UserByEmail(ctx, email); err != nil || got.ID != u.ID {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.UserByEmail(ctx, "missing@example.com"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatal(err)
	}

	now := time.Now()
	if err := s.CreateSession(ctx, u.ID, []byte("0123456789abcdef0123456789abcdef"), "ua", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.UserBySession(ctx, []byte("0123456789abcdef0123456789abcdef"), now); err != nil || got.ID != u.ID {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.UserBySession(ctx, []byte("0123456789abcdef0123456789abcdef"), now.Add(2*time.Hour)); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("expired session: %v", err)
	}
	if err := s.DeleteUserSessions(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(ctx, []byte("0123456789abcdef0123456789abcdef"), now); !errors.Is(err, auth.ErrNotFound) {
		t.Fatal("session survived delete")
	}

	th := []byte("fedcba9876543210fedcba9876543210")
	if err := s.CreateToken(ctx, u.ID, auth.PurposeVerify, th, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConsumeToken(ctx, auth.PurposeReset, th, now); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("wrong purpose: %v", err)
	}
	if id, err := s.ConsumeToken(ctx, auth.PurposeVerify, th, now); err != nil || id != u.ID {
		t.Fatalf("%q %v", id, err)
	}
	if _, err := s.ConsumeToken(ctx, auth.PurposeVerify, th, now); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("token reuse: %v", err)
	}
	if err := s.MarkEmailVerified(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.UserByEmail(ctx, email); !got.EmailVerified {
		t.Fatal("not verified")
	}
	if err := s.SetPassword(ctx, u.ID, "new"); err != nil {
		t.Fatal(err)
	}
	s.Audit(ctx, u.ID, "test", map[string]any{"k": "v"})
	if err := s.PurgeExpired(ctx, now); err != nil {
		t.Fatal(err)
	}
}
