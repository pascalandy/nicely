package client

import (
	"encoding/binary"
	"hash/maphash"
	"slices"
)

// paint is one shown pixel. The zero value is transparent.
type paint uint32

func opaque(c rgb) paint { return 1<<24 | paint(c[0])<<16 | paint(c[1])<<8 | paint(c[2]) }

// view maps the pixels of a source to those of a result, such as a rotation.
type view struct {
	width, height int
	from          func(x, y int) (int, int)
	color         func(paint) paint
}

var seed = maphash.MakeSeed()

// measured holds one digest for each shown frame, and the visible colors of the frames.
type measured struct {
	shown  []uint64
	colors map[paint]bool
	clear  bool
}

func (v view) digest(canvas []paint, w, h int) uint64 {
	var d maphash.Hash
	d.SetSeed(seed)
	row := make([]byte, 4*v.width)
	for y := range v.height {
		for x := range v.width {
			sx, sy, p := x, y, paint(0)
			if v.from != nil {
				sx, sy = v.from(x, y)
			}
			if sx >= 0 && sy >= 0 && sx < w && sy < h {
				p = canvas[sy*w+sx]
			}
			if v.color != nil {
				p = v.color(p)
			}
			binary.LittleEndian.PutUint32(row[4*x:], uint32(p))
		}
		_, _ = d.Write(row)
	}
	return d.Sum64()
}

// measure plays the animation as a viewer does, and decodes every frame to its end.
func (p *picture) measure(v view) (measured, error) {
	w, h := p.canvas()
	if v.width == 0 {
		v.width, v.height = w, h
	}
	m := measured{colors: map[paint]bool{}}
	canvas := make([]paint, w*h)
	var saved []paint
	for i := range p.frames {
		f := &p.frames[i]
		data, err := f.pixels()
		if err != nil {
			return m, err
		}
		if f.disposal == 3 {
			saved = append(saved[:0], canvas...)
		}
		var lookup [256]paint
		table := f.table
		if table == nil {
			table = p.table
		}
		for n := range lookup {
			lookup[n] = opaque(rgb{})
			if n < len(table) {
				lookup[n] = opaque(table[n])
			}
		}
		if f.transparent >= 0 {
			lookup[f.transparent] = 0
		}
		var used [256]bool
		right := min(f.width, w-f.left)
		for y := range f.height {
			for x, n := range data[y*f.width : (y+1)*f.width] {
				used[n] = true
				if c := lookup[n]; c != 0 && x < right && f.top+y < h {
					canvas[(f.top+y)*w+f.left+x] = c
				}
			}
		}
		for n, on := range used {
			switch {
			case on && lookup[n] == 0:
				m.clear = true
			case on:
				m.colors[lookup[n]] = true
			}
		}
		m.shown = append(m.shown, v.digest(canvas, w, h))
		switch f.disposal {
		case 2:
			for y := f.top; y < min(h, f.top+f.height); y++ {
				if right > 0 {
					clear(canvas[y*w+f.left : y*w+f.left+right])
				}
			}
		case 3:
			copy(canvas, saved)
		}
	}
	return m, nil
}

// Facts describes a GIF with numbers that a caller can compare.
type Facts struct {
	Width, Height, Frames       int
	DurationMS                  int
	Loop                        int // -1 without a loop, and 0 for an endless one.
	Colors                      int
	Transparent                 bool
	InterlacedFrames            int
	LocalTables                 int
	Comments, Names, Extensions int
	Background                  int // -1 without a shared color table.
	Left, Top                   int
	Delay, Disposal             int // -1 when the frames differ.
}

func (p *picture) facts(m measured) Facts {
	w, h := p.canvas()
	first := p.frames[0]
	f := Facts{
		Width: w, Height: h, Frames: len(p.frames), Loop: p.loop, Colors: len(m.colors), Transparent: m.clear,
		Comments: p.comments, Extensions: p.extensions, Background: p.background,
		Names: p.loose, Left: first.left, Top: first.top, Delay: first.delay * 10, Disposal: first.disposal,
	}
	if p.table == nil {
		f.Background = -1
	}
	for _, one := range p.frames {
		f.DurationMS += one.delay * 10
		if one.interlaced {
			f.InterlacedFrames++
		}
		if one.table != nil {
			f.LocalTables++
		}
		if one.name != "" {
			f.Names++
		}
		if one.delay != first.delay {
			f.Delay = -1
		}
		if one.disposal != first.disposal {
			f.Disposal = -1
		}
	}
	return f
}

// place names one frame of one input.
type place struct{ input, frame int }

// same reports whether the result shows exactly the wanted frames. An optimizer may join equal frames.
func same(list []*picture, order []place, v view, got measured, join bool) (bool, error) {
	shown := make([][]uint64, len(list))
	want := make([]uint64, len(order))
	for i, at := range order {
		if shown[at.input] == nil {
			m, err := list[at.input].measure(v)
			if err != nil {
				return false, err
			}
			shown[at.input] = m.shown
		}
		want[i] = shown[at.input][at.frame]
	}
	have := slices.Clone(got.shown)
	if join {
		want, have = slices.Compact(want), slices.Compact(have)
	}
	return slices.Equal(want, have), nil
}
