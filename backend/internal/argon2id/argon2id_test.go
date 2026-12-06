package argon2id

import (
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	h := New(2)
	enc, err := h.Hash("correct horse battery")
	if err != nil || !strings.HasPrefix(enc, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("%q %v", enc, err)
	}
	if ok, err := h.Verify("correct horse battery", enc); !ok || err != nil {
		t.Fatalf("right password: %v %v", ok, err)
	}
	if ok, err := h.Verify("wrong", enc); ok || err != nil {
		t.Fatalf("wrong password: %v %v", ok, err)
	}
	enc2, _ := h.Hash("correct horse battery")
	if enc == enc2 {
		t.Fatal("salt not random")
	}
}

func TestVerifyRejectsMalformed(t *testing.T) {
	h := New(1)
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$YQ$YQ",
		"$argon2id$v=19$m=999999999,t=1,p=1$c2FsdHNhbHQ$" + strings.Repeat("A", 22),
		"$argon2id$v=19$m=19456,t=99,p=1$c2FsdHNhbHQ$" + strings.Repeat("A", 22),
		"$argon2id$v=19$m=19456,t=2,p=1$!!$!!"} {
		if ok, err := h.Verify("x", bad); ok || err == nil {
			t.Errorf("%q: ok=%v err=%v", bad, ok, err)
		}
	}
}
