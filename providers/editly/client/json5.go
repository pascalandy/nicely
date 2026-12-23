package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// ParseJSON5 normalizes JSON5 syntax into strict JSON and decodes it.
func ParseJSON5(src []byte) (any, error) {
	normalized, err := normalizeJSON5(src)
	if err != nil {
		return nil, &InvalidSpecError{MsgKey: "spec_json5_syntax", Reason: err.Error()}
	}
	dec := json.NewDecoder(bytes.NewReader(normalized))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, &InvalidSpecError{MsgKey: "spec_json5_decode", OutsideErr: err, Reason: "invalid JSON5 spec: " + err.Error()}
	}
	var trailing any
	if err := dec.Decode(&trailing); err == nil {
		return nil, &InvalidSpecError{MsgKey: "spec_json5_trailing", Reason: "unexpected trailing tokens in JSON5 spec"}
	}
	return value, nil
}

const maxJSON5Depth = 256

type j5State struct {
	src   []byte
	pos   int
	depth int
	out   bytes.Buffer
}

func normalizeJSON5(src []byte) ([]byte, error) {
	if bytes.HasPrefix(src, []byte{0xEF, 0xBB, 0xBF}) {
		src = src[3:]
	}
	s := &j5State{src: src}
	if err := s.parseValue(); err != nil {
		return nil, err
	}
	if err := s.skipSpaceAndComments(); err != nil {
		return nil, err
	}
	if s.pos < len(s.src) {
		return nil, fmt.Errorf("unexpected character %q at offset %d", s.src[s.pos], s.pos)
	}
	return s.out.Bytes(), nil
}

func (s *j5State) skipSpaceAndComments() error {
	for s.pos < len(s.src) {
		r, size := utf8.DecodeRune(s.src[s.pos:])
		if unicode.IsSpace(r) || r == '\uFEFF' {
			s.pos += size
			continue
		}
		if s.pos+1 < len(s.src) && s.src[s.pos] == '/' {
			if s.src[s.pos+1] == '/' {
				s.pos += 2
				for s.pos < len(s.src) && s.src[s.pos] != '\n' && s.src[s.pos] != '\r' {
					s.pos++
				}
				continue
			}
			if s.src[s.pos+1] == '*' {
				s.pos += 2
				closed := false
				for s.pos+1 < len(s.src) {
					if s.src[s.pos] == '*' && s.src[s.pos+1] == '/' {
						s.pos += 2
						closed = true
						break
					}
					s.pos++
				}
				if !closed {
					return errors.New("unterminated block comment in JSON5")
				}
				continue
			}
		}
		break
	}
	return nil
}

func (s *j5State) parseValue() error {
	if err := s.skipSpaceAndComments(); err != nil {
		return err
	}
	if s.pos >= len(s.src) {
		return errors.New("unexpected end of JSON5 input")
	}
	switch s.src[s.pos] {
	case '{':
		return s.parseObject()
	case '[':
		return s.parseArray()
	case '"', '\'':
		return s.parseString()
	case '+', '-', '.', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return s.parseNumber()
	default:
		return s.parseLiteral()
	}
}

func (s *j5State) parseObject() error {
	s.depth++
	if s.depth > maxJSON5Depth {
		return errors.New("JSON5 nesting exceeds maximum depth")
	}
	defer func() { s.depth-- }()
	s.out.WriteByte('{')
	s.pos++
	first := true
	for s.pos < len(s.src) {
		if err := s.skipSpaceAndComments(); err != nil {
			return err
		}
		if s.pos >= len(s.src) {
			return errors.New("unterminated object in JSON5")
		}
		if s.src[s.pos] == '}' {
			s.pos++
			s.out.WriteByte('}')
			return nil
		}
		if !first {
			s.out.WriteByte(',')
		}
		first = false
		if s.src[s.pos] == '"' || s.src[s.pos] == '\'' {
			if err := s.parseString(); err != nil {
				return err
			}
		} else {
			if err := s.parseIdentifierKey(); err != nil {
				return err
			}
		}
		if err := s.skipSpaceAndComments(); err != nil {
			return err
		}
		if s.pos >= len(s.src) || s.src[s.pos] != ':' {
			return fmt.Errorf("expected ':' at offset %d", s.pos)
		}
		s.pos++
		s.out.WriteByte(':')
		if err := s.parseValue(); err != nil {
			return err
		}
		if err := s.skipSpaceAndComments(); err != nil {
			return err
		}
		if s.pos >= len(s.src) {
			return errors.New("unterminated object in JSON5")
		}
		if s.src[s.pos] == ',' {
			s.pos++
			continue
		}
		if s.src[s.pos] == '}' {
			s.pos++
			s.out.WriteByte('}')
			return nil
		}
		return fmt.Errorf("expected ',' or '}' at offset %d", s.pos)
	}
	return errors.New("unterminated object in JSON5")
}

func (s *j5State) parseArray() error {
	s.depth++
	if s.depth > maxJSON5Depth {
		return errors.New("JSON5 nesting exceeds maximum depth")
	}
	defer func() { s.depth-- }()
	s.out.WriteByte('[')
	s.pos++
	first := true
	for s.pos < len(s.src) {
		if err := s.skipSpaceAndComments(); err != nil {
			return err
		}
		if s.pos >= len(s.src) {
			return errors.New("unterminated array in JSON5")
		}
		if s.src[s.pos] == ']' {
			s.pos++
			s.out.WriteByte(']')
			return nil
		}
		if !first {
			s.out.WriteByte(',')
		}
		first = false
		if err := s.parseValue(); err != nil {
			return err
		}
		if err := s.skipSpaceAndComments(); err != nil {
			return err
		}
		if s.pos >= len(s.src) {
			return errors.New("unterminated array in JSON5")
		}
		if s.src[s.pos] == ',' {
			s.pos++
			continue
		}
		if s.src[s.pos] == ']' {
			s.pos++
			s.out.WriteByte(']')
			return nil
		}
		return fmt.Errorf("expected ',' or ']' at offset %d", s.pos)
	}
	return errors.New("unterminated array in JSON5")
}

func (s *j5State) parseIdentifierKey() error {
	start := s.pos
	r, size := utf8.DecodeRune(s.src[s.pos:])
	if r != '_' && r != '$' && !unicode.IsLetter(r) {
		return fmt.Errorf("invalid object key at offset %d", s.pos)
	}
	s.pos += size
	for s.pos < len(s.src) {
		r, size = utf8.DecodeRune(s.src[s.pos:])
		if r != '_' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			break
		}
		s.pos += size
	}
	encoded, err := json.Marshal(string(s.src[start:s.pos]))
	if err != nil {
		return err
	}
	s.out.Write(encoded)
	return nil
}

func (s *j5State) parseString() error {
	quote := s.src[s.pos]
	s.pos++
	var buf bytes.Buffer
	for s.pos < len(s.src) {
		ch := s.src[s.pos]
		if ch == quote {
			s.pos++
			encoded, err := json.Marshal(buf.String())
			if err != nil {
				return err
			}
			s.out.Write(encoded)
			return nil
		}
		if ch == '\n' || ch == '\r' {
			return errors.New("unescaped newline in JSON5 string")
		}
		if ch != '\\' {
			buf.WriteByte(ch)
			s.pos++
			continue
		}
		s.pos++
		if s.pos >= len(s.src) {
			return errors.New("unterminated escape sequence in JSON5 string")
		}
		if err := s.parseEscape(&buf); err != nil {
			return err
		}
	}
	return errors.New("unterminated string in JSON5")
}

func (s *j5State) parseEscape(buf *bytes.Buffer) error {
	esc := s.src[s.pos]
	s.pos++
	switch esc {
	case '\n':
		return nil
	case '\r':
		if s.pos < len(s.src) && s.src[s.pos] == '\n' {
			s.pos++
		}
		return nil
	case '\'', '"', '\\', '/':
		buf.WriteByte(esc)
	case 'b':
		buf.WriteByte('\b')
	case 'f':
		buf.WriteByte('\f')
	case 'n':
		buf.WriteByte('\n')
	case 'r':
		buf.WriteByte('\r')
	case 't':
		buf.WriteByte('\t')
	case 'v':
		buf.WriteByte('\v')
	case '0':
		buf.WriteByte(0)
	case 'x':
		return s.parseHexEscape(buf, 2)
	case 'u':
		return s.parseHexEscape(buf, 4)
	default:
		buf.WriteByte(esc)
	}
	return nil
}

func (s *j5State) parseHexEscape(buf *bytes.Buffer, width int) error {
	if s.pos+width > len(s.src) {
		return errors.New("short hex escape in JSON5 string")
	}
	v, err := strconv.ParseUint(string(s.src[s.pos:s.pos+width]), 16, 32)
	if err != nil {
		return errors.New("invalid hex escape in JSON5 string")
	}
	s.pos += width
	r := rune(v)
	if width == 4 && utf16.IsSurrogate(r) && s.pos+6 <= len(s.src) && s.src[s.pos] == '\\' && s.src[s.pos+1] == 'u' {
		if low, lowErr := strconv.ParseUint(string(s.src[s.pos+2:s.pos+6]), 16, 32); lowErr == nil {
			decoded := utf16.DecodeRune(r, rune(low))
			if decoded != unicode.ReplacementChar {
				s.pos += 6
				buf.WriteRune(decoded)
				return nil
			}
		}
	}
	buf.WriteRune(r)
	return nil
}

func (s *j5State) parseNumber() error {
	start := s.pos
	neg := false
	switch s.src[s.pos] {
	case '-':
		neg = true
		s.pos++
	case '+':
		s.pos++
	}
	if s.pos+1 < len(s.src) && s.src[s.pos] == '0' && (s.src[s.pos+1] == 'x' || s.src[s.pos+1] == 'X') {
		s.pos += 2
		hexStart := s.pos
		for s.pos < len(s.src) && isHex(s.src[s.pos]) {
			s.pos++
		}
		if s.pos == hexStart {
			return fmt.Errorf("invalid hex literal at offset %d", start)
		}
		val, err := strconv.ParseUint(string(s.src[hexStart:s.pos]), 16, 64)
		if err != nil {
			return fmt.Errorf("hex literal out of range at offset %d", start)
		}
		if neg {
			s.out.WriteByte('-')
		}
		s.out.WriteString(strconv.FormatUint(val, 10))
		return nil
	}
	numStart := s.pos
	for s.pos < len(s.src) && isNumberChar(s.src[s.pos]) {
		s.pos++
	}
	token := string(s.src[numStart:s.pos])
	if token == "" || token == "." {
		return fmt.Errorf("invalid number at offset %d", start)
	}
	if token[0] == '.' {
		token = "0" + token
	}
	if token[len(token)-1] == '.' {
		token += "0"
	} else {
		token = insertZeroBeforeExp(token)
	}
	if neg {
		token = "-" + token
	}
	if _, err := strconv.ParseFloat(token, 64); err != nil {
		return fmt.Errorf("invalid number at offset %d", start)
	}
	s.out.WriteString(token)
	return nil
}

func (s *j5State) parseLiteral() error {
	for _, lit := range []string{"true", "false", "null"} {
		if bytes.HasPrefix(s.src[s.pos:], []byte(lit)) {
			end := s.pos + len(lit)
			if end == len(s.src) || !isIdentContinue(s.src[end]) {
				s.out.WriteString(lit)
				s.pos = end
				return nil
			}
		}
	}
	return fmt.Errorf("unexpected token at offset %d", s.pos)
}

func isHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isNumberChar(b byte) bool {
	return (b >= '0' && b <= '9') || b == '.' || b == 'e' || b == 'E' || b == '+' || b == '-'
}

func isIdentContinue(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$'
}

func insertZeroBeforeExp(token string) string {
	for i := 0; i+1 < len(token); i++ {
		if token[i] == '.' && (token[i+1] == 'e' || token[i+1] == 'E') {
			return token[:i+1] + "0" + token[i+1:]
		}
	}
	return token
}
