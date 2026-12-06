package mail

import (
	"context"
	"net/smtp"
	"strings"
	"testing"
)

func TestSMTPSend(t *testing.T) {
	s, err := NewSMTP("smtp.example.com:587", "u", "p", "TORZEN <no-reply@example.com>")
	if err != nil {
		t.Fatal(err)
	}
	var gotFrom string
	var gotTo []string
	var gotMsg string
	s.send = func(addr string, a smtp.Auth, from string, to []string, msg []byte) error {
		gotFrom, gotTo, gotMsg = from, to, string(msg)
		return nil
	}
	if err := s.Send(context.Background(), "a@x.com", "Hi", "line1\nline2"); err != nil {
		t.Fatal(err)
	}
	if gotFrom != "no-reply@example.com" || gotTo[0] != "a@x.com" || !strings.Contains(gotMsg, "line1\r\nline2") {
		t.Fatalf("%q %v %q", gotFrom, gotTo, gotMsg)
	}
}

func TestSMTPRejectsHeaderInjection(t *testing.T) {
	s, _ := NewSMTP("h:25", "", "", "a@x.com")
	s.send = func(string, smtp.Auth, string, []string, []byte) error { t.Fatal("sent"); return nil }
	for _, c := range [][2]string{{"a@x.com\r\nBcc: z@z.com", "s"}, {"a@x.com", "s\r\nBcc: z@z.com"}, {"not an address", "s"}} {
		if err := s.Send(context.Background(), c[0], c[1], "b"); err == nil {
			t.Errorf("accepted %q", c)
		}
	}
	if _, err := NewSMTP("h:25", "", "", "bad\r\n"); err == nil {
		t.Fatal("accepted bad from")
	}
}
