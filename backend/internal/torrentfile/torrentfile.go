// Package torrentfile inspects v1 .torrent files without contacting the network.
package torrentfile

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"torzen/backend/internal/bencode"
	"torzen/backend/internal/netguard"
)

const (
	maxFiles    = 10_000
	maxTrackers = 50
	maxDepth    = 32
	maxSegment  = 255
)

// File is one entry of a torrent. Path is relative and uses "/" separators.
type File struct {
	Index int    `json:"index"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
}

// Torrent is the validated metadata of a .torrent file.
type Torrent struct {
	InfoHashV1       string   `json:"infoHashV1"`
	Name             string   `json:"name"`
	TotalSize        int64    `json:"totalSize"`
	PieceLength      int64    `json:"pieceLength"`
	Private          bool     `json:"private"`
	Files            []File   `json:"files"`
	Trackers         []string `json:"trackers"`
	RejectedTrackers int      `json:"rejectedTrackers"`
}

var (
	// ErrInvalid is wrapped by every rejection.
	ErrInvalid = errors.New("invalid torrent file")
)

func invalid(msg string) error { return fmt.Errorf("%w: %s", ErrInvalid, msg) }

type dict = map[string]bencode.Value

// Parse validates data and returns the torrent's metadata.
func Parse(data []byte) (*Torrent, error) {
	root, err := bencode.Decode(data)
	if err != nil {
		return nil, invalid("not valid bencode")
	}
	top, ok := root.Data.(dict)
	if !ok {
		return nil, invalid("root is not a dictionary")
	}
	infoV, ok := top["info"]
	info, isDict := infoV.Data.(dict)
	if !ok || !isDict {
		return nil, invalid("missing info dictionary")
	}
	pieces, ok := info["pieces"].Data.([]byte)
	if !ok || len(pieces) == 0 || len(pieces)%sha1.Size != 0 {
		return nil, invalid("missing v1 piece hashes (v2-only torrents are not supported yet)")
	}
	pieceLen, ok := info["piece length"].Data.(int64)
	if !ok || pieceLen <= 0 || pieceLen > 1<<28 {
		return nil, invalid("bad piece length")
	}
	name, err := segment(info["name"])
	if err != nil {
		return nil, err
	}
	sum := sha1.Sum(infoV.Raw)
	t := &Torrent{InfoHashV1: hex.EncodeToString(sum[:]), Name: name, PieceLength: pieceLen}
	if p, ok := info["private"].Data.(int64); ok {
		t.Private = p == 1
	}

	if list, multi := info["files"]; multi {
		if _, both := info["length"]; both {
			return nil, invalid("both length and files present")
		}
		entries, ok := list.Data.([]bencode.Value)
		if !ok || len(entries) == 0 || len(entries) > maxFiles {
			return nil, invalid("bad file list")
		}
		seen := map[string]bool{}
		for _, e := range entries {
			f, ok := e.Data.(dict)
			if !ok {
				return nil, invalid("bad file entry")
			}
			parts, ok := f["path"].Data.([]bencode.Value)
			if !ok || len(parts) == 0 || len(parts) > maxDepth {
				return nil, invalid("bad file path")
			}
			segs := []string{name}
			for _, p := range parts {
				s, err := segment(p)
				if err != nil {
					return nil, err
				}
				segs = append(segs, s)
			}
			path := strings.Join(segs, "/")
			if seen[path] {
				return nil, invalid("duplicate file path")
			}
			seen[path] = true
			if err := t.add(path, f["length"]); err != nil {
				return nil, err
			}
		}
	} else if err := t.add(name, info["length"]); err != nil {
		return nil, err
	}

	// Ceiling division without overflow.
	want := t.TotalSize / pieceLen
	if t.TotalSize%pieceLen != 0 {
		want++
	}
	if want != int64(len(pieces)/sha1.Size) {
		return nil, invalid("piece count does not match total size")
	}
	t.Trackers, t.RejectedTrackers = netguard.FilterTrackers(trackers(top), maxTrackers)
	return t, nil
}

func (t *Torrent) add(path string, v bencode.Value) error {
	n, ok := v.Data.(int64)
	if !ok || n < 0 || n > math.MaxInt64-t.TotalSize {
		return invalid("bad file length")
	}
	t.TotalSize += n
	t.Files = append(t.Files, File{Index: len(t.Files), Path: path, Size: n})
	return nil
}

// segment validates a single path component, preventing traversal.
func segment(v bencode.Value) (string, error) {
	b, ok := v.Data.([]byte)
	if !ok || len(b) == 0 || len(b) > maxSegment || !utf8.Valid(b) {
		return "", invalid("bad name")
	}
	s := string(b)
	if s == "." || s == ".." || strings.ContainsAny(s, `/\`) || strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	}) {
		return "", invalid("unsafe name")
	}
	return s, nil
}

func trackers(top dict) []string {
	var out []string
	if a, ok := top["announce"].Data.([]byte); ok {
		out = append(out, string(a))
	}
	tiers, _ := top["announce-list"].Data.([]bencode.Value)
	for _, tier := range tiers {
		urls, _ := tier.Data.([]bencode.Value)
		for _, u := range urls {
			if b, ok := u.Data.([]byte); ok {
				out = append(out, string(b))
			}
		}
	}
	return out
}
