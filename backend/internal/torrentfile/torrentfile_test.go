package torrentfile

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

func s(v string) string { return fmt.Sprintf("%d:%s", len(v), v) }

var pieces = s(strings.Repeat("x", 20))

func single(name string, length int64) (string, string) {
	info := fmt.Sprintf("d6:lengthi%de4:name%s12:piece lengthi16384e6:pieces%se", length, s(name), pieces)
	return "d8:announce" + s("udp://t.example.com:80") + "4:info" + info + "e", info
}

func multi(path ...string) string {
	var p strings.Builder
	for _, x := range path {
		p.WriteString(s(x))
	}
	f := "d6:lengthi5e4:pathl" + p.String() + "ee"
	return "d4:infod5:filesl" + f + "e4:name3:dir12:piece lengthi16384e6:pieces" + pieces + "ee"
}

func TestParseSingle(t *testing.T) {
	data, info := single("movie.mp4", 100)
	got, err := Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha1.Sum([]byte(info))
	if got.InfoHashV1 != hex.EncodeToString(sum[:]) || got.TotalSize != 100 || got.Files[0].Path != "movie.mp4" || len(got.Trackers) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestParseMulti(t *testing.T) {
	got, err := Parse([]byte(multi("sub", "a.srt")))
	if err != nil || got.Files[0].Path != "dir/sub/a.srt" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestParseRejects(t *testing.T) {
	traversal, _ := single("..", 100)
	slash, _ := single("/etc/passwd", 100)
	negative, _ := single("a", -1)
	mismatch, _ := single("a", 1<<40)
	huge, _ := single("a", 1<<63-1)
	for name, in := range map[string]string{
		"garbage": "nope", "no info": "de", "traversal": traversal, "absolute": slash,
		"negative": negative, "piece mismatch": mismatch, "huge": huge,
		"dotdot path": multi("..", "x"), "backslash": multi(`a\b`), "empty segment": multi(""),
		"bidi": multi("a‮gpj.exe"), "nul": multi("a\x00"),
	} {
		if _, err := Parse([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func FuzzParse(f *testing.F) {
	data, _ := single("a", 1)
	f.Add([]byte(data))
	f.Add([]byte(multi("b")))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = Parse(b) })
}
