package client

import "bufio"

func flac(r *bufio.Reader, left int64) bool {
	h, err := r.Peek(42)
	if err != nil || be.Uint32(h[4:])&0x7fffffff != 34 {
		return false
	}
	info := be.Uint64(h[18:])
	total := info & 0xfffffffff
	bits := int(info>>36&31) + 1
	if info>>44 == 0 || !skip(r, 4) {
		return false
	}
	left -= 4
	for left > 0 {
		meta, err := r.Peek(4)
		if err != nil || meta[0]&127 == 127 {
			return false
		}
		last := meta[0]&128 != 0
		n := 4 + int(be.Uint32(meta)&0xffffff)
		if !skip(r, n) {
			return false
		}
		left -= int64(n)
		if last {
			break
		}
	}
	var samples uint64
	for left > 0 {
		f := flacFrame{r: r}
		n := f.read(bits)
		if n == 0 || f.bad || f.crc != 0 {
			return false
		}
		samples += uint64(n)
		left -= f.size
	}
	return left == 0 && samples > 0 && (total == 0 || samples == total)
}

// Walk subframes to locate the exact footer. Searching for sync bytes alone
// would confuse encoded samples with headers and miss trailing zero bytes.
type flacFrame struct {
	r             *bufio.Reader
	size          int64
	crc           uint16
	header, octet byte
	remaining     int
	bad           bool
}

func (f *flacFrame) take(n int) int {
	v := 0
	for n > 0 && !f.bad {
		if f.remaining == 0 {
			b, err := f.r.ReadByte()
			if err != nil {
				f.bad = true
				return 0
			}
			f.size++
			f.octet = b
			f.remaining = 8
			f.crc ^= uint16(b) << 8
			if f.size <= 16 {
				f.header ^= b
			}
			for range 8 {
				if f.crc&0x8000 != 0 {
					f.crc = f.crc<<1 ^ 0x8005
				} else {
					f.crc <<= 1
				}
				if f.size <= 16 {
					if f.header&128 != 0 {
						f.header = f.header<<1 ^ 7
					} else {
						f.header <<= 1
					}
				}
			}
		}
		k := min(n, f.remaining)
		f.remaining -= k
		v = v<<k | int(f.octet>>f.remaining)&((1<<k)-1)
		n -= k
	}
	return v
}

func (f *flacFrame) read(bits int) int {
	if f.take(15) != 0x7ffc {
		return 0
	}
	f.take(1)
	block, rate, channels := f.take(4), f.take(4), f.take(4)
	if block == 0 || rate == 15 || channels > 10 || f.take(3) == 3 || f.take(1) != 0 {
		return 0
	}
	// UTF-8 encoded frame or sample number.
	b := f.take(8)
	if b >= 128 {
		if b < 192 || b == 255 {
			return 0
		}
		for mask := 64; b&mask != 0; mask >>= 1 {
			if f.take(8)&192 != 128 {
				return 0
			}
		}
	}
	count := 192
	switch {
	case block == 6:
		count = f.take(8) + 1
	case block == 7:
		count = f.take(16) + 1
	case block >= 8:
		count = 256 << (block - 8)
	case block >= 2:
		count = 576 << (block - 2)
	}
	if rate == 12 {
		f.take(8)
	} else if rate > 12 {
		f.take(16)
	}
	f.take(8)
	if f.header != 0 {
		return 0
	}
	num := channels + 1
	if channels >= 8 {
		num = 2
	}
	for i := range num {
		width := bits
		if channels == 9 && i == 0 || (channels == 8 || channels == 10) && i == 1 {
			width++
		}
		if !f.subframe(count, width) {
			return 0
		}
	}
	if f.take(f.remaining) != 0 {
		return 0
	}
	f.take(16)
	return count
}

func (f *flacFrame) subframe(count, width int) bool {
	kind := f.take(7)
	if f.take(1) != 0 {
		width--
		for width > 0 && f.take(1) == 0 {
			width--
		}
	}
	if width <= 0 || kind >= 64 {
		return false
	}
	switch kind {
	case 0:
		f.take(width)
		return !f.bad
	case 1:
		f.take(count * width)
		return !f.bad
	}
	order := kind - 8
	if kind >= 32 {
		order = kind - 31
	} else if order < 0 || order > 4 {
		return false
	}
	if order > count {
		return false
	}
	f.take(width * order)
	if kind >= 32 {
		precision := f.take(4) + 1
		if precision == 16 {
			return false
		}
		f.take(5 + precision*order)
	}
	param, parts := 4+f.take(2), 1<<f.take(4)
	if param > 5 || count%parts != 0 || count/parts < order {
		return false
	}
	for i := 0; i < parts && !f.bad; i++ {
		n := count / parts
		if i == 0 {
			n -= order
		}
		k := f.take(param)
		if k == (1<<param)-1 {
			f.take(n * f.take(5))
			continue
		}
		for j := 0; j < n && !f.bad; j++ {
			for !f.bad && f.take(1) == 0 {
			}
			f.take(k)
		}
	}
	return !f.bad
}
