// Package pgstore implements auth.Store on PostgreSQL.
package pgstore

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver

	"torzen/backend/internal/auth"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Store is a PostgreSQL-backed auth.Store.
type Store struct{ db *sql.DB }

// Open connects, bounds the pool and verifies the connection.
func Open(ctx context.Context, url string) (*Store, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("database unreachable: %w", err)
	}
	return &Store{db}, nil
}

// Close releases the pool.
func (s *Store) Close() error { return s.db.Close() }

// Migrate applies unapplied migrations in filename order, one transaction each,
// serialized across instances with an advisory lock.
func (s *Store) Migrate(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock(7265001)`); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(7265001)`)
	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		var done bool
		if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		sqlText, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(sqlText)); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// PurgeExpired deletes expired sessions and tokens.
func (s *Store) PurgeExpired(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, now); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM one_time_tokens WHERE expires_at <= $1 OR used_at IS NOT NULL`, now)
	return err
}

const userCols = `id::text, email::text, password_hash, display_name, role, status, email_verified_at IS NOT NULL`

func scanUser(row interface{ Scan(...any) error }) (auth.User, error) {
	var u auth.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.Role, &u.Status, &u.EmailVerified)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, auth.ErrNotFound
	}
	return u, err
}

func (s *Store) CreateUser(ctx context.Context, n auth.NewUser) (auth.User, error) {
	row := s.db.QueryRowContext(ctx,
		`INSERT INTO users (email, password_hash, role, email_verified_at)
		 VALUES ($1, $2, $3, CASE WHEN $4 THEN now() END) RETURNING `+userCols,
		n.Email, n.PasswordHash, n.Role, n.Verified)
	u, err := scanUser(row)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return auth.User{}, auth.ErrEmailTaken
	}
	return u, err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (auth.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE email = $1 AND deleted_at IS NULL`, email))
}

func (s *Store) CreateSession(ctx context.Context, userID string, tokenHash []byte, userAgent string, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (user_id, token_hash, user_agent, expires_at) VALUES ($1::uuid, $2, $3, $4)`,
		userID, tokenHash, userAgent, expires)
	return err
}

func (s *Store) UserBySession(ctx context.Context, tokenHash []byte, now time.Time) (auth.User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`SELECT u.id::text, u.email::text, u.password_hash, u.display_name, u.role, u.status, u.email_verified_at IS NOT NULL
		 FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > $2 AND u.deleted_at IS NULL`, tokenHash, now))
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *Store) DeleteUserSessions(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1::uuid`, userID)
	return err
}

func (s *Store) CreateToken(ctx context.Context, userID, purpose string, tokenHash []byte, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO one_time_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1::uuid, $2, $3, $4)`,
		userID, purpose, tokenHash, expires)
	return err
}

func (s *Store) ConsumeToken(ctx context.Context, purpose string, tokenHash []byte, now time.Time) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx,
		`UPDATE one_time_tokens SET used_at = $3
		 WHERE purpose = $1 AND token_hash = $2 AND used_at IS NULL AND expires_at > $3
		 RETURNING user_id::text`, purpose, tokenHash, now).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", auth.ErrNotFound
	}
	return id, err
}

func (s *Store) MarkEmailVerified(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()) WHERE id = $1::uuid`, userID)
	return err
}

func (s *Store) SetPassword(ctx context.Context, userID, passwordHash string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1::uuid`, userID, passwordHash)
	return err
}

// Audit is best effort: a failed audit write must not block the user's request.
func (s *Store) Audit(ctx context.Context, userID, action string, detail map[string]any) {
	if detail == nil {
		detail = map[string]any{}
	}
	b, _ := json.Marshal(detail)
	_, _ = s.db.ExecContext(ctx, `INSERT INTO audit_log (user_id, action, detail) VALUES (NULLIF($1, '')::uuid, $2, $3::jsonb)`, userID, action, string(b))
}
