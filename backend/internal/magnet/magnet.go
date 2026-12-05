// Package magnet parses BitTorrent magnet URIs (BEP 9 and BEP 52).
package magnet

import (
	"encoding/base32"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"

	"torzen/backend/internal/netguard"
)

const (
	maxLength   = 16 * 1024
	maxTrackers = 50
)

// Info is the validated content of a magnet link. Web seeds and peer
// addresses (ws, xs, as, x.pe) are deliberately ignored.
type Info struct {
	InfoHashV1       string   `json:"infoHashV1,omitempty"`
	InfoHashV2       string   `json:"infoHashV2,omitempty"`
	Name             string   `json:"name,omitempty"`
	Trackers         []string `json:"trackers"`
	RejectedTrackers int      `json:"rejectedTrackers"`
}

// ErrInvalid is returned for any unusable magnet URI.
var ErrInvalid = errors.New("invalid magnet link")

// Parse validates raw and extracts its info hashes, name and trackers.
func Parse(raw string) (Info, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > maxLength || !strings.HasPrefix(strings.ToLower(raw), "magnet:?") {
		return Info{}, ErrInvalid
	}
	q, err := url.ParseQuery(raw[len("magnet:?"):])
	if err != nil {
		return Info{}, ErrInvalid
	}
	var info Info
	for _, xt := range q["xt"] {
		low := strings.ToLower(xt)
		switch {
		case strings.HasPrefix(low, "urn:btih:"):
			h, ok := v1Hash(low[len("urn:btih:"):])
			if !ok || (info.InfoHashV1 != "" && info.InfoHashV1 != h) {
				return Info{}, ErrInvalid
			}
			info.InfoHashV1 = h
		case strings.HasPrefix(low, "urn:btmh:"):
			// multihash: 0x12 (sha2-256), 0x20 (32 bytes)
			h := low[len("urn:btmh:"):]
			b, err := hex.DecodeString(h)
			if err != nil || len(b) != 34 || b[0] != 0x12 || b[1] != 0x20 || (info.InfoHashV2 != "" && info.InfoHashV2 != h[4:]) {
				return Info{}, ErrInvalid
			}
			info.InfoHashV2 = h[4:]
		}
	}
	if info.InfoHashV1 == "" && info.InfoHashV2 == "" {
		return Info{}, ErrInvalid
	}
	info.Name = strings.ToValidUTF8(q.Get("dn"), "�")
	info.Trackers, info.RejectedTrackers = netguard.FilterTrackers(q["tr"], maxTrackers)
	return info, nil
}

func v1Hash(s string) (string, bool) {
	switch len(s) {
	case 40:
		if _, err := hex.DecodeString(s); err == nil {
			return s, true
		}
	case 32:
		b, err := base32.StdEncoding.DecodeString(strings.ToUpper(s))
		if err == nil && len(b) == 20 {
			return hex.EncodeToString(b), true
		}
	}
	return "", false
}
