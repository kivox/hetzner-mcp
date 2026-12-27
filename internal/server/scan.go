package server

import (
	"bufio"
	"encoding/json"
	"io"
	"time"
)

const maxScanBytes = 64 << 20

// Only oversized writes use this shorter idle deadline. Closing the HTTP
// response body interrupts a blocked read without cancelling the caller.
type stallReader struct{ body io.ReadCloser }

func (r stallReader) Read(p []byte) (int, error) {
	timer := time.AfterFunc(time.Second, func() { _ = r.body.Close() })
	defer timer.Stop()
	return r.body.Read(p)
}

// Decoder.Token buffers entire strings. Walk containers ourselves so even
// a single multi-megabyte padding string can be discarded as it arrives.
type writeScan struct {
	*bufio.Reader
	budget int
}

func scanWrite(r io.Reader, limit int64) (any, bool) {
	input := &io.LimitedReader{R: r, N: limit}
	s := writeScan{bufio.NewReaderSize(input, 32<<10), maxCloudBody}
	kept, ok := s.value(0, 0, false)
	return kept, ok && input.N > 0
}

func (s *writeScan) next() byte {
	for {
		c, err := s.ReadByte()
		if err != nil {
			return 0
		}
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		}
		return c
	}
}

// Return partial containers on failure so a later stall cannot erase a
// completed field. Arrays do not increase the object depth used for ids.
func (s *writeScan) value(depth, objects int, keep bool) (any, bool) {
	if depth > 128 {
		return nil, false
	}
	c := s.next()
	if c != '{' && c != '[' {
		v, ok := s.scalar(c, keep)
		if str, ok := v.(string); ok {
			s.budget -= len(str)
		}
		return v, ok
	}
	var obj map[string]any
	var arr []any
	var result any
	end := byte(']')
	if c == '{' {
		end = '}'
		objects++
	}
	if first := s.next(); first == 0 {
		return nil, false
	} else if first == end {
		return nil, !keep
	}
	if s.UnreadByte() != nil {
		return nil, false
	}
	for {
		var key string
		selected := keep
		if c == '{' {
			if s.next() != '"' {
				return result, false
			}
			k, ok := s.scalar('"', true)
			if !ok || s.next() != ':' {
				return result, false
			}
			key = k.(string)
			selected = keep || isSecret(key) || (objects == 2 && key == "id")
		}
		// Reserve the path before descending so a partial result always fits.
		cost := len(key) + 8
		if cost > s.budget {
			return result, false
		}
		s.budget -= cost
		v, ok := s.value(depth+1, objects, selected)
		if v == nil {
			s.budget += cost
		} else {
			if c == '{' {
				if obj == nil {
					obj = make(map[string]any)
				}
				obj[key] = v
				result = obj
			} else {
				arr = append(arr, v)
				result = arr
			}
		}
		if !ok {
			return result, false
		}
		switch s.next() {
		case end:
			return result, true
		case ',':
			continue
		default:
			return result, false
		}
	}
}

func (s *writeScan) scalar(first byte, keep bool) (any, bool) {
	if first == 0 {
		return nil, false
	}
	var raw []byte
	if keep {
		raw = append(raw, first)
	}
	escaped := false
	for {
		c, err := s.ReadByte()
		if err != nil {
			return nil, false
		}
		if first != '"' {
			switch c {
			case ' ', '\n', '\r', '\t', ',', '}', ']':
				if s.UnreadByte() != nil {
					return nil, false
				}
				return decodeScalar(raw)
			case '"', ':', '{', '[':
				return nil, false
			}
		}
		if keep {
			if len(raw) >= s.budget {
				return nil, false
			}
			raw = append(raw, c)
		}
		if first == '"' {
			if !escaped && c == '"' {
				return decodeScalar(raw)
			}
			escaped = !escaped && c == '\\'
		}
	}
}

func decodeScalar(raw []byte) (any, bool) {
	if raw == nil {
		return nil, true
	}
	var v any
	err := json.Unmarshal(raw, &v)
	return v, err == nil
}
