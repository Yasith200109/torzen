package magnet

import (
	"strings"
	"testing"
)

const hexHash = "0123456789abcdef0123456789abcdef01234567"

func TestParse(t *testing.T) {
	got, err := Parse("magnet:?xt=urn:btih:" + strings.ToUpper(hexHash) + "&dn=My+File&tr=udp%3A%2F%2Ft.example.com%3A80&tr=http%3A%2F%2F127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if got.InfoHashV1 != hexHash || got.Name != "My File" || len(got.Trackers) != 1 || got.RejectedTrackers != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestParseBase32AndV2(t *testing.T) {
	got, err := Parse("magnet:?xt=urn:btih:AERUKZ4JVPG66AJDIVTYTK6N54ASGRLH")
	if err != nil || got.InfoHashV1 != hexHash {
		t.Fatalf("%+v %v", got, err)
	}
	v2 := strings.Repeat("ab", 32)
	got, err = Parse("magnet:?xt=urn:btmh:1220" + v2)
	if err != nil || got.InfoHashV2 != v2 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestParseRejects(t *testing.T) {
	for _, in := range []string{
		"", "http://example.com", "magnet:?dn=x", "magnet:?xt=urn:btih:zz",
		"magnet:?xt=urn:btih:" + strings.Repeat("g", 40),
		"magnet:?xt=urn:btih:" + hexHash + "&xt=urn:btih:" + strings.Repeat("a", 40),
		"magnet:?xt=urn:btih:" + hexHash + "&dn=" + strings.Repeat("a", maxLength),
	} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%.60q) succeeded", in)
		}
	}
}
