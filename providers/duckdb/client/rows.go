package client

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
)

// plain turns the bare words NaN, Infinity and -Infinity of duckdb into JSON text. No JSON reader accepts them as numbers.
type plain struct {
	r               *bufio.Reader
	pending         []byte
	quoted, escaped bool
	// found reports that at least one bare word appeared.
	found bool
}

func newPlain(r io.Reader) *plain { return &plain{r: bufio.NewReader(r)} }

func (p *plain) Read(out []byte) (int, error) {
	n := copy(out, p.pending)
	p.pending = p.pending[n:]
	for n < len(out) {
		b, err := p.r.ReadByte()
		if err != nil {
			if n > 0 {
				return n, nil
			}
			return 0, err
		}
		if word := p.word(b); word != nil {
			k := copy(out[n:], word)
			p.pending, n = word[k:], n+k
			continue
		}
		out[n] = b
		n++
	}
	return n, nil
}

// word gives the quoted form of a bare word that starts with b, and follows the strings of the JSON text.
func (p *plain) word(b byte) []byte {
	if p.quoted {
		p.quoted = p.escaped || b != '"'
		p.escaped = !p.escaped && b == '\\'
		return nil
	}
	p.quoted = b == '"'
	for _, word := range []string{"NaN", "Infinity", "-Infinity"} {
		if b != word[0] {
			continue
		}
		if next, _ := p.r.Peek(len(word) - 1); string(next) == word[1:] {
			_, _ = p.r.Discard(len(next))
			p.found = true
			return []byte(`"` + word + `"`)
		}
	}
	return nil
}

// decode reads one JSON array of rows, and counts them. A second array means a second statement.
func decode(r io.Reader, each func(columns []string, row map[string]any)) (int, error) {
	d, count := json.NewDecoder(r), 0
	d.UseNumber()
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return 0, invalid("sql", "the statement gives no plain result set")
	}
	for d.More() {
		columns, row, err := decodeRow(d)
		if err != nil {
			return 0, err
		}
		each(columns, row)
		count++
	}
	if _, err := d.Token(); err != nil {
		return 0, errors.Join(errShape, err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return 0, invalid("sql", "the text holds more than one statement")
	}
	return count, nil
}

func decodeRow(d *json.Decoder) ([]string, map[string]any, error) {
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, errors.Join(errShape, err)
	}
	var columns []string
	row := map[string]any{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok {
			return nil, nil, errors.Join(errShape, err)
		}
		if _, twice := row[name]; twice {
			return nil, nil, invalid("columns", "two columns have the name %q", name)
		}
		var value any
		if err := d.Decode(&value); err != nil {
			return nil, nil, errors.Join(errShape, err)
		}
		columns, row[name] = append(columns, name), value
	}
	if _, err := d.Token(); err != nil {
		return nil, nil, errors.Join(errShape, err)
	}
	return columns, row, nil
}
