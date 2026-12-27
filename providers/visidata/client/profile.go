package client

import (
	"encoding/binary"
	"math"
	"unicode/utf8"
)

// cProfile serializes a dictionary of function keys and statistics using
// Python marshal. Accept only the shapes emitted by dump_stats, never code.
type profileReader struct {
	data []byte
	refs []byte
}

func validProfile(data []byte) bool {
	p := profileReader{data: data}
	return p.value('d') && len(p.data) == 0
}

func (p *profileReader) take(n int) []byte {
	if n < 0 || n > len(p.data) {
		return nil
	}
	b := p.data[:n]
	p.data = p.data[n:]
	return b
}

func (p *profileReader) number() int {
	b := p.take(4)
	if b == nil {
		return -1
	}
	return int(binary.LittleEndian.Uint32(b))
}

func (p *profileReader) value(want byte) bool {
	tag := p.take(1)
	if tag == nil {
		return false
	}
	kind := tag[0] & 127
	if kind == 'r' {
		n := p.number()
		return n >= 0 && n < len(p.refs) && p.refs[n] == want
	}
	if tag[0]&128 != 0 {
		p.refs = append(p.refs, want)
	}
	switch want {
	case 'd', 'c':
		if kind != '{' {
			return false
		}
		entry := byte('v')
		if want == 'c' {
			entry = 'a'
		}
		count := 0
		for len(p.data) > 0 && p.data[0] != '0' {
			if !p.value('k') || !p.value(entry) {
				return false
			}
			count++
		}
		return p.take(1) != nil && (want == 'c' || count > 0)
	case 'k', 'v', 'a':
		shape := map[byte]string{'k': "sis", 'v': "iiffc", 'a': "iiff"}[want]
		size := p.take(1)
		if kind != ')' || size == nil || int(size[0]) != len(shape) {
			return false
		}
		for i := range len(shape) {
			if !p.value(shape[i]) {
				return false
			}
		}
		return true
	case 's':
		var n int
		switch kind {
		case 'z', 'Z':
			b := p.take(1)
			if b == nil {
				return false
			}
			n = int(b[0])
		case 'a', 'A', 'u', 't':
			n = p.number()
		default:
			return false
		}
		b := p.take(n)
		return b != nil && utf8.Valid(b)
	case 'i':
		return kind == 'i' && p.number() >= 0
	case 'f':
		b := p.take(8)
		if kind != 'g' || b == nil {
			return false
		}
		f := math.Float64frombits(binary.LittleEndian.Uint64(b))
		return f >= 0 && !math.IsInf(f, 0)
	}
	return false
}
