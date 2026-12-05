package bencode

import (
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	v, err := Decode([]byte("d3:fooli1ei-2ee3:bar3:baze"))
	if err != nil {
		t.Fatal(err)
	}
	d := v.Data.(map[string]Value)
	if string(d["bar"].Data.([]byte)) != "baz" || string(d["foo"].Raw) != "li1ei-2ee" {
		t.Fatalf("unexpected result: %#v", d)
	}
}

func TestDecodeRejects(t *testing.T) {
	for _, in := range []string{
		"", "i1", "ie", "i01e", "i-0e", "5:ab", "-1:a", "l", "d1:a", "di1e1:ae",
		"d1:ai1e1:ai2ee", "i1ei2e", "99999999999999999999:a",
		strings.Repeat("l", 100) + strings.Repeat("e", 100),
	} {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("Decode(%q) succeeded, want error", in)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte("d4:infod6:lengthi1eee"))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = Decode(b) })
}
