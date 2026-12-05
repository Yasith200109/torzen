package netguard

import "testing"

func TestAllowedTracker(t *testing.T) {
	for _, u := range []string{"udp://tracker.example.org:6969/announce", "https://tracker.example.com/a", "http://93.184.216.34/a"} {
		if !AllowedTracker(u) {
			t.Errorf("%s should be allowed", u)
		}
	}
	for _, u := range []string{
		"file:///etc/passwd", "ftp://example.com/", "http://localhost/", "http://redis:6379/",
		"http://127.0.0.1/", "http://127.1/", "http://2130706433/", "http://0x7f.0.0.1/",
		"http://10.0.0.5/", "http://192.168.1.1/", "http://169.254.169.254/latest",
		"http://100.64.0.1/", "http://[::1]/", "http://[::ffff:127.0.0.1]/", "http://[fd00::1]/",
		"http://metadata.google.internal/", "http://user:pw@example.com/", "http://example.com:0/", "http:///x",
	} {
		if AllowedTracker(u) {
			t.Errorf("%s should be rejected", u)
		}
	}
}

func TestFilterTrackers(t *testing.T) {
	kept, rejected := FilterTrackers([]string{"udp://a.example.com:1", "udp://a.example.com:1", "http://localhost", "udp://b.example.com:1"}, 1)
	if len(kept) != 1 || rejected != 2 {
		t.Fatalf("kept=%v rejected=%d", kept, rejected)
	}
}
