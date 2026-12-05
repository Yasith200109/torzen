// Package bencode is a strict, bounded decoder for untrusted bencoded data.
package bencode

import (
	"errors"
	"fmt"
	"strconv"
)

const (
	maxDepth = 64
	maxItems = 500_000
)

// ErrSyntax is wrapped by every decoding error.
var ErrSyntax = errors.New("invalid bencode")

// Value is a decoded node. Data is int64, []byte, []Value or map[string]Value.
// Raw is the exact input slice of the node, needed to compute info hashes.
type Value struct {
	Data any
	Raw  []byte
}

type decoder struct {
	buf   []byte
	pos   int
	items int
}

// Decode parses exactly one value spanning the whole input.
func Decode(b []byte) (Value, error) {
	d := &decoder{buf: b}
	v, err := d.value(0)
	if err != nil {
		return Value{}, err
	}
	if d.pos != len(b) {
		return Value{}, d.fail("trailing data")
	}
	return v, nil
}

func (d *decoder) fail(msg string) error {
	return fmt.Errorf("%w: %s at offset %d", ErrSyntax, msg, d.pos)
}

func (d *decoder) value(depth int) (Value, error) {
	if depth > maxDepth {
		return Value{}, d.fail("nesting too deep")
	}
	if d.items++; d.items > maxItems {
		return Value{}, d.fail("too many items")
	}
	if d.pos >= len(d.buf) {
		return Value{}, d.fail("unexpected end")
	}
	start := d.pos
	var data any
	switch c := d.buf[d.pos]; {
	case c == 'i':
		d.pos++
		n, err := d.integer('e')
		if err != nil {
			return Value{}, err
		}
		data = n
	case c == 'l':
		d.pos++
		list := []Value{}
		for !d.end() {
			v, err := d.value(depth + 1)
			if err != nil {
				return Value{}, err
			}
			list = append(list, v)
		}
		if err := d.close(); err != nil {
			return Value{}, err
		}
		data = list
	case c == 'd':
		d.pos++
		dict := map[string]Value{}
		for !d.end() {
			k, err := d.str()
			if err != nil {
				return Value{}, err
			}
			if _, dup := dict[string(k)]; dup {
				return Value{}, d.fail("duplicate key")
			}
			v, err := d.value(depth + 1)
			if err != nil {
				return Value{}, err
			}
			dict[string(k)] = v
		}
		if err := d.close(); err != nil {
			return Value{}, err
		}
		data = dict
	default:
		s, err := d.str()
		if err != nil {
			return Value{}, err
		}
		data = s
	}
	return Value{Data: data, Raw: d.buf[start:d.pos]}, nil
}

func (d *decoder) end() bool { return d.pos >= len(d.buf) || d.buf[d.pos] == 'e' }

func (d *decoder) close() error {
	if d.pos >= len(d.buf) {
		return d.fail("unterminated container")
	}
	d.pos++
	return nil
}

func (d *decoder) integer(term byte) (int64, error) {
	start := d.pos
	for d.pos < len(d.buf) && d.buf[d.pos] != term {
		if d.pos-start > 20 {
			return 0, d.fail("integer too long")
		}
		d.pos++
	}
	if d.pos >= len(d.buf) {
		return 0, d.fail("unterminated integer")
	}
	s := string(d.buf[start:d.pos])
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || s != strconv.FormatInt(n, 10) {
		return 0, d.fail("malformed integer")
	}
	d.pos++
	return n, nil
}

func (d *decoder) str() ([]byte, error) {
	if d.pos >= len(d.buf) || d.buf[d.pos] < '0' || d.buf[d.pos] > '9' {
		return nil, d.fail("expected string")
	}
	n, err := d.integer(':')
	if err != nil {
		return nil, err
	}
	if n < 0 || n > int64(len(d.buf)-d.pos) {
		return nil, d.fail("string length out of range")
	}
	s := d.buf[d.pos : d.pos+int(n)]
	d.pos += int(n)
	return s, nil
}
