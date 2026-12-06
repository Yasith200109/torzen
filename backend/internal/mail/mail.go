// Package mail sends transactional email.
package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

// SMTP sends through an SMTP server, using STARTTLS when the server offers it.
// net/smtp refuses to send credentials over an unencrypted non-local connection.
type SMTP struct {
	Addr, Username, Password, From string
	send                           func(addr string, a smtp.Auth, from string, to []string, msg []byte) error
}

// NewSMTP validates the sender address.
func NewSMTP(addr, user, pass, from string) (*SMTP, error) {
	if _, err := mail.ParseAddress(from); err != nil || strings.ContainsAny(from, "\r\n") {
		return nil, errors.New("invalid SMTP from address")
	}
	return &SMTP{Addr: addr, Username: user, Password: pass, From: from, send: smtp.SendMail}, nil
}

// Send delivers one plain-text message. Subject must not contain line breaks.
func (s *SMTP) Send(_ context.Context, to, subject, body string) error {
	if strings.ContainsAny(to+subject, "\r\n") {
		return errors.New("line break in header value")
	}
	if _, err := mail.ParseAddress(to); err != nil {
		return err
	}
	host := s.Addr[:strings.LastIndexByte(s.Addr, ':')]
	var a smtp.Auth
	if s.Username != "" {
		a = smtp.PlainAuth("", s.Username, s.Password, host)
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
		s.From, to, subject, time.Now().UTC().Format(time.RFC1123Z), strings.ReplaceAll(body, "\n", "\r\n"))
	fromAddr, _ := mail.ParseAddress(s.From)
	return s.send(s.Addr, a, fromAddr.Address, []string{to}, []byte(msg))
}

// Log prints messages, tokens included, so it is for development only.
type Log struct{ Log *slog.Logger }

func (l Log) Send(_ context.Context, to, subject, body string) error {
	l.Log.Warn("DEV MAIL (not delivered)", "to", to, "subject", subject, "body", body)
	return nil
}

// Disabled drops messages without logging their content.
type Disabled struct{ Log *slog.Logger }

func (d Disabled) Send(_ context.Context, to, subject, _ string) error {
	d.Log.Warn("email is not configured; message dropped", "subject", subject)
	return nil
}
