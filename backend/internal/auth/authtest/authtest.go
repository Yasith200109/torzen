// Package authtest provides in-memory fakes for tests.
package authtest

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"torzen/backend/internal/auth"
)

// Hasher is a fast, insecure hasher for tests only.
type Hasher struct{}

func (Hasher) Hash(p string) (string, error)    { return "test$" + p, nil }
func (Hasher) Verify(p, h string) (bool, error) { return h == "test$"+p, nil }

// Mailer records messages.
type Mailer struct {
	mu   sync.Mutex
	Sent []Message
}

// Message is one recorded email.
type Message struct{ To, Subject, Body string }

func (m *Mailer) Send(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Sent = append(m.Sent, Message{to, subject, body})
	return nil
}

// Last returns the most recent message.
func (m *Mailer) Last() Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Sent) == 0 {
		return Message{}
	}
	return m.Sent[len(m.Sent)-1]
}

// Token extracts the token query value from the last message.
func (m *Mailer) Token() string {
	b := m.Last().Body
	i := strings.Index(b, "token=")
	if i < 0 {
		return ""
	}
	t := b[i+6:]
	if j := strings.IndexAny(t, " \n"); j >= 0 {
		t = t[:j]
	}
	return t
}

type session struct {
	userID  string
	expires time.Time
}

type token struct {
	userID, purpose string
	expires         time.Time
	used            bool
}

// Store is an in-memory auth.Store.
type Store struct {
	mu       sync.Mutex
	users    map[string]*auth.User
	sessions map[string]session
	tokens   map[string]*token
	Audits   []string
}

// NewStore returns an empty Store.
func NewStore() *Store {
	return &Store{users: map[string]*auth.User{}, sessions: map[string]session{}, tokens: map[string]*token{}}
}

// Suspend marks a user suspended.
func (s *Store) Suspend(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == email {
			u.Status = "suspended"
		}
	}
}

// SessionCount returns the number of stored sessions.
func (s *Store) SessionCount() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.sessions) }

func (s *Store) CreateUser(_ context.Context, n auth.NewUser) (auth.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == n.Email {
			return auth.User{}, auth.ErrEmailTaken
		}
	}
	id := "u" + strconv.Itoa(len(s.users)+1)
	u := &auth.User{ID: id, Email: n.Email, PasswordHash: n.PasswordHash, Role: n.Role, Status: "active", EmailVerified: n.Verified}
	s.users[id] = u
	return *u, nil
}

func (s *Store) UserByEmail(_ context.Context, email string) (auth.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.users {
		if u.Email == email {
			return *u, nil
		}
	}
	return auth.User{}, auth.ErrNotFound
}

func (s *Store) CreateSession(_ context.Context, userID string, h []byte, _ string, exp time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[string(h)] = session{userID, exp}
	return nil
}

func (s *Store) UserBySession(_ context.Context, h []byte, now time.Time) (auth.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.sessions[string(h)]
	if !ok || !ss.expires.After(now) {
		return auth.User{}, auth.ErrNotFound
	}
	return *s.users[ss.userID], nil
}

func (s *Store) DeleteSession(_ context.Context, h []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, string(h))
	return nil
}

func (s *Store) DeleteUserSessions(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.sessions {
		if v.userID == userID {
			delete(s.sessions, k)
		}
	}
	return nil
}

func (s *Store) CreateToken(_ context.Context, userID, purpose string, h []byte, exp time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[string(h)] = &token{userID: userID, purpose: purpose, expires: exp}
	return nil
}

func (s *Store) ConsumeToken(_ context.Context, purpose string, h []byte, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tokens[string(h)]
	if !ok || t.used || t.purpose != purpose || !t.expires.After(now) {
		return "", auth.ErrNotFound
	}
	t.used = true
	return t.userID, nil
}

func (s *Store) MarkEmailVerified(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[id].EmailVerified = true
	return nil
}

func (s *Store) SetPassword(_ context.Context, id, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[id].PasswordHash = hash
	return nil
}

func (s *Store) Audit(_ context.Context, _ string, action string, _ map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Audits = append(s.Audits, action)
}
