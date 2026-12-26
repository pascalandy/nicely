package client

import (
	"bufio"
	"encoding/base64"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	intro      = "age-encryption.org/v1\n"
	armorStart = "-----BEGIN AGE ENCRYPTED FILE-----"
	armorEnd   = "-----END AGE ENCRYPTED FILE-----"
	nonceSize  = 16
	tagSize    = 16
	chunkSize  = 64*1024 + tagSize
	lineLimit  = 1 << 20
)

// Sealed is what an age file shows without a key.
type Sealed struct {
	Armor bool
	// Types names the key type of each recipient, in file order.
	Types []string
	// WorkFactor is the scrypt work factor of a passphrase, or 0.
	WorkFactor int
	// Content is the size of the decrypted content.
	Content int64
}

// resistant holds the key types that age counts as post-quantum.
var resistant = []string{"mlkem768x25519", "mlkem768p256tag", "scrypt"}

// PostQuantum reports whether each recipient has a key type that is known to resist quantum computers.
func (s Sealed) PostQuantum() bool {
	return len(s.Types) > 0 && !slices.ContainsFunc(s.Types, func(t string) bool { return !slices.Contains(resistant, t) })
}

var errFormat = errors.New("this is not the shape of an age file")

// readSealed reads a whole age file to its last byte. It checks sizes only, because age itself checks the content.
func readSealed(r io.Reader) (Sealed, error) {
	var s Sealed
	outer := bufio.NewReaderSize(r, lineLimit)
	if err := skipSpace(outer); err != nil {
		return s, errFormat
	}
	inner := outer
	if head, _ := outer.Peek(len(armorStart)); string(head) == armorStart {
		s.Armor = true
		inner = bufio.NewReaderSize(base64.NewDecoder(base64.StdEncoding, &armorBody{lines: outer}), lineLimit)
	}
	if err := s.readHeader(inner); err != nil {
		return s, err
	}
	body, err := io.Copy(io.Discard, inner)
	if err != nil {
		return s, err
	}
	if body -= nonceSize; body < tagSize {
		return s, errFormat
	}
	chunks := (body + chunkSize - 1) / chunkSize
	last := body - (chunks-1)*chunkSize
	if last < tagSize || (last == tagSize && chunks > 1) {
		return s, errFormat
	}
	s.Content = body - chunks*tagSize
	// Only white space can follow the armor.
	switch err := skipSpace(outer); {
	case err == nil:
		return s, errFormat
	case !errors.Is(err, io.EOF):
		return s, err
	}
	return s, nil
}

// skipSpace stops before the first character that is no white space. It gives io.EOF when there is none.
func skipSpace(r *bufio.Reader) error {
	for {
		c, _, err := r.ReadRune()
		if err != nil {
			return err
		}
		if !unicode.IsSpace(c) {
			return r.UnreadRune()
		}
	}
}

func (s *Sealed) readHeader(r *bufio.Reader) error {
	for first := true; ; first = false {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return errFormat
		}
		text := string(line)
		switch {
		case first && text != intro:
			return errFormat
		case strings.HasPrefix(text, "--- "):
			return nil
		case strings.HasPrefix(text, "-> "):
			words := strings.Fields(text)
			if len(words) < 2 {
				return errFormat
			}
			// Another program can add a filler that belongs to no recipient.
			if !strings.HasSuffix(words[1], "-grease") {
				s.Types = append(s.Types, words[1])
			}
			if words[1] == "scrypt" && len(words) == 4 {
				if s.WorkFactor, err = strconv.Atoi(words[3]); err != nil {
					return errFormat
				}
			}
		}
	}
}

// armorBody gives the lines between the two marks of the armor.
type armorBody struct {
	lines   *bufio.Reader
	pending []byte
	inside  bool
}

func (a *armorBody) Read(p []byte) (int, error) {
	for len(a.pending) == 0 {
		line, err := a.lines.ReadSlice('\n')
		if err != nil && err != io.EOF {
			return 0, err
		}
		text := strings.TrimSpace(string(line))
		switch {
		case text == armorEnd:
			return 0, io.EOF
		case err == io.EOF:
			return 0, errFormat
		case !a.inside && text != armorStart:
			return 0, errFormat
		case !a.inside:
			a.inside = true
		default:
			a.pending = []byte(text)
		}
	}
	n := copy(p, a.pending)
	a.pending = a.pending[n:]
	return n, nil
}
