package client

import (
	"bytes"
	"compress/lzw"
	"errors"
	"io"
	"strings"
)

// Budgets of one image. gifsicle and the checks both hold whole frames in memory.
const (
	maxBytes  = 256 << 20
	maxCanvas = 50_000_000
	maxPixels = 500_000_000
)

var errGIF = errors.New("the GIF is damaged or incomplete")

type rgb [3]byte

type frame struct {
	left, top, width, height int
	interlaced               bool
	table                    []rgb // The local color table, or nil.
	transparent              int   // The transparent index, or -1.
	delay, disposal          int
	name                     string
	bits                     int
	data                     []byte
}

// picture is one parsed GIF. gifsicle repairs damaged files with exit 0, so this parser refuses them first.
type picture struct {
	width, height        int
	background           int
	table                []rgb
	loop                 int // -1 without a loop, and 0 for an endless one.
	comments, extensions int
	loose                int      // The names after the last frame, which gifsicle keeps and --no-names removes.
	texts                []string // The comments.
	frames               []frame
}

type cursor struct {
	raw []byte
	at  int
	bad bool
}

func (c *cursor) take(n int) []byte {
	if c.bad || n > len(c.raw)-c.at {
		c.bad = true
		return make([]byte, n)
	}
	part := c.raw[c.at : c.at+n]
	c.at += n
	return part
}

func (c *cursor) byte() int { return int(c.take(1)[0]) }

func (c *cursor) word() int {
	b := c.take(2)
	return int(b[0]) | int(b[1])<<8
}

// blocks joins the data blocks up to the empty one.
func (c *cursor) blocks() []byte {
	var data []byte
	for {
		n := c.byte()
		if n == 0 || c.bad {
			return data
		}
		data = append(data, c.take(n)...)
	}
}

func (c *cursor) colors(flags int) []rgb {
	if flags&0x80 == 0 {
		return nil
	}
	table := make([]rgb, 2<<(flags&7))
	for i := range table {
		copy(table[i][:], c.take(3))
	}
	return table
}

const (
	labelName    = 0xce
	labelControl = 0xf9
	labelComment = 0xfe
	labelApp     = 0xff
)

func parse(raw []byte) (*picture, error) {
	c := &cursor{raw: raw}
	if head := string(c.take(6)); head != "GIF87a" && head != "GIF89a" {
		return nil, errGIF
	}
	p := &picture{loop: -1, width: c.word(), height: c.word()}
	flags := c.byte()
	p.background = c.byte()
	c.take(1)
	p.table = c.colors(flags)
	next := frame{transparent: -1}
	for !c.bad {
		switch c.byte() {
		case 0x3b:
			// A GIF can end with padding. Other bytes can be a second GIF, which gifsicle drops.
			if len(p.frames) == 0 || c.bad || len(bytes.Trim(raw[c.at:], "\x00")) > 0 {
				return nil, errGIF
			}
			return p, nil
		case 0x21:
			p.extension(c, &next)
		case 0x2c:
			next.left, next.top, next.width, next.height = c.word(), c.word(), c.word(), c.word()
			flags := c.byte()
			next.interlaced = flags&0x40 != 0
			next.table = c.colors(flags)
			next.bits = c.byte()
			next.data = c.blocks()
			if next.width == 0 || next.height == 0 || next.bits < 2 || next.bits > 8 || next.table == nil && p.table == nil {
				return nil, errGIF
			}
			p.frames = append(p.frames, next)
			next, p.loose = frame{transparent: -1}, 0
		default:
			return nil, errGIF
		}
	}
	return nil, errGIF
}

func (p *picture) extension(c *cursor, next *frame) {
	label := c.byte()
	switch label {
	case labelControl:
		b := c.blocks()
		if len(b) != 4 {
			c.bad = true
			return
		}
		next.disposal, next.delay = int(b[0]>>2&7), int(b[1])|int(b[2])<<8
		if b[0]&1 != 0 {
			next.transparent = int(b[3])
		}
	case labelComment:
		// gifsicle drops an empty comment.
		if text := c.blocks(); len(text) > 0 {
			p.comments++
			p.texts = append(p.texts, strings.ToValidUTF8(string(text), "\uFFFD"))
		}
	case labelName:
		// gifsicle drops a block without data, so an earlier name stays.
		if name := c.blocks(); len(name) > 0 {
			next.name = string(name)
			p.loose++
		}
	case labelApp:
		id := string(c.take(c.byte()))
		data := c.blocks()
		// gifsicle keeps the loop of these two, and drops their other blocks.
		if id == "NETSCAPE2.0" || id == "ANIMEXTS1.0" {
			if len(data) == 3 && data[0] == 1 {
				p.loop = int(data[1]) | int(data[2])<<8
			}
			return
		}
		// gifsicle drops a block without an application name, and one without data.
		if id != "" && len(data) > 0 {
			p.extensions++
		}
	default:
		if len(c.blocks()) > 0 {
			p.extensions++
		}
	}
}

// canvas is the shown area. As in gifsicle, it grows to fit the first frame, or every frame of an empty screen.
func (p *picture) canvas() (int, int) {
	w, h := p.width, p.height
	for i, f := range p.frames {
		if i == 0 || p.width == 0 || p.height == 0 {
			w, h = max(w, f.left+f.width), max(h, f.top+f.height)
		}
	}
	return w, h
}

// fits reports whether count frames of one size stay in the budget.
func fits(w, h, count int) bool {
	return w > 0 && h > 0 && w*h <= maxCanvas && w*h*count <= maxPixels
}

func (p *picture) fits() bool {
	w, h := p.canvas()
	total := 0
	for _, f := range p.frames {
		total += f.width * f.height
	}
	return fits(w, h, len(p.frames)) && total <= maxPixels
}

// pixels decodes the color indexes of a frame, row by row from the top.
func (f *frame) pixels() ([]byte, error) {
	r := lzw.NewReader(bytes.NewReader(f.data), lzw.LSB, f.bits)
	defer func() { _ = r.Close() }()
	data := make([]byte, f.width*f.height)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, errGIF
	}
	// More pixels than the frame holds are a mark of damage, and gifsicle only warns about them.
	if n, _ := r.Read(make([]byte, 1)); n > 0 {
		return nil, errGIF
	}
	if !f.interlaced {
		return data, nil
	}
	rows, from := make([]byte, len(data)), 0
	for _, pass := range [][2]int{{0, 8}, {4, 8}, {2, 4}, {1, 2}} {
		for y := pass[0]; y < f.height; y += pass[1] {
			copy(rows[y*f.width:(y+1)*f.width], data[from:])
			from += f.width
		}
	}
	return rows, nil
}

// whole reports whether each frame shows a full picture without the frames before it.
func (p *picture) whole() bool {
	w, h := p.canvas()
	for _, f := range p.frames {
		if f.left != 0 || f.top != 0 || f.width != w || f.height != h || f.transparent >= 0 {
			return false
		}
	}
	return true
}
