package client

import (
	"context"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Frame is what gifsicle prints about one frame.
type Frame struct {
	Index                    int
	Name                     string
	Width, Height, Left, Top int
	DelayMS                  int
	Disposal                 string
	Interlaced               bool
	Transparent              int // The transparent index, or -1.
	CompressedBytes          int
	Colors                   []string
}

// Info describes one GIF, with the colors that its frames show.
type Info struct {
	Facts
	Bytes           int64
	CompressedBytes int
	Colors          []string // The shared color table.
	Comments        []string
	Extensions      []string
	List            []Frame
	Messages        []string
}

const nameLabel = "0xCE"

// The lines of gifsicle --cinfo --xinfo --sinfo, as sources/gifsicle-experiments.txt shows them.
var (
	screenLine   = regexp.MustCompile(`^  logical screen ([0-9]+)x([0-9]+)$`)
	loopLine     = regexp.MustCompile(`^  loop (?:count ([0-9]+)|forever)$`)
	frameLine    = regexp.MustCompile(`^  \+ image #([0-9]+)(?: #(.*))? ([0-9]+)x([0-9]+)(?: at ([0-9]+),([0-9]+))?( interlaced)?(?: transparent ([0-9]+))?$`)
	sizeLine     = regexp.MustCompile(`^    compressed size ([0-9]+)$`)
	timeLine     = regexp.MustCompile(`^    (?:disposal ([a-z0-9]+))?(?: ?delay ([0-9]+)\.([0-9]{2})s)?$`)
	commentLine  = regexp.MustCompile(`^ +(?:end )?comment (.*)$`)
	extendedLine = regexp.MustCompile(`^ +(?:end )?extension (.*)$`)
	tableLine    = regexp.MustCompile(`^ +\|(?: +[0-9]+: #[0-9A-F]{6})+ *$`)
	tableColor   = regexp.MustCompile(`#[0-9A-F]{6}`)
)

// Inspect reads the report of gifsicle, and compares it with the file.
func (c Client) Inspect(ctx context.Context, call provider.Call, path string) (Info, error) {
	s, err := c.open(call)
	if err != nil {
		return Info{}, err
	}
	defer s.close()
	if err := s.add(path); err != nil {
		return Info{}, err
	}
	if err := s.decode(); err != nil {
		return Info{}, err
	}
	p := s.list[0]
	ended, err := s.run(ctx, []string{"--color-info", "--extension-info", "--size-info", s.copies[0]})
	if err != nil {
		return Info{}, err
	}
	m, err := p.measure(view{})
	if err != nil {
		return Info{}, &ImageError{path}
	}
	info := Info{Facts: p.facts(m), Bytes: s.bytes[0], Messages: messages(string(ended.Stderr))}
	return info, info.read(string(ended.Stdout), p)
}

func (i *Info) read(text string, p *picture) error {
	width, height, turns, loose := 0, 0, -1, 0
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		var last *Frame
		if len(i.List) > 0 {
			last = &i.List[len(i.List)-1]
		}
		switch m := []string(nil); {
		case match(screenLine, line, &m):
			width, height = atoi(m[1]), atoi(m[2])
		case match(loopLine, line, &m):
			turns = atoi(m[1])
		case match(frameLine, line, &m):
			f := Frame{
				Index: atoi(m[1]), Name: m[2], Width: atoi(m[3]), Height: atoi(m[4]), Left: atoi(m[5]), Top: atoi(m[6]),
				Interlaced: m[7] != "", Transparent: -1, Disposal: "none", Colors: []string{},
			}
			if m[8] != "" {
				f.Transparent = atoi(m[8])
			}
			i.List = append(i.List, f)
		case match(tableLine, line, &m):
			colors := tableColor.FindAllString(line, -1)
			if last != nil {
				last.Colors = append(last.Colors, colors...)
			} else {
				i.Colors = append(i.Colors, colors...)
			}
		case match(commentLine, line, &m):
			i.Comments = append(i.Comments, m[1])
		case match(extendedLine, line, &m):
			// gifsicle lists a name that has no frame after it as an extension.
			if m[1] == nameLabel {
				loose++
			} else {
				i.Extensions = append(i.Extensions, m[1])
			}
		case last != nil && match(sizeLine, line, &m):
			last.CompressedBytes = atoi(m[1])
			i.CompressedBytes += last.CompressedBytes
		case last != nil && match(timeLine, line, &m):
			if m[1] != "" {
				last.Disposal = m[1]
			}
			last.DelayMS = (atoi(m[2])*100 + atoi(m[3])) * 10
		}
	}
	// The report has no version, so a new shape must not pass for an answer.
	ok := width == p.width && height == p.height && turns == p.loop && len(i.List) == len(p.frames) && len(i.Colors) == len(p.table) &&
		len(i.Comments) == p.comments && loose == p.loose && len(i.Extensions) == p.extensions
	for n, f := range p.frames {
		ok = ok && i.List[n].Index == n && i.List[n].Width == f.width && i.List[n].Height == f.height &&
			i.List[n].Left == f.left && i.List[n].Top == f.top && i.List[n].DelayMS == f.delay*10 &&
			len(i.List[n].Colors) == len(f.table) && i.List[n].Transparent == f.transparent
	}
	if !ok {
		return errReport
	}
	// gifsicle prints each byte outside ASCII as an octal number, so the texts come from the file.
	i.Comments = p.texts
	for n, f := range p.frames {
		i.List[n].Name = strings.ToValidUTF8(f.name, "\uFFFD")
	}
	return nil
}

func match(line *regexp.Regexp, text string, found *[]string) bool {
	*found = line.FindStringSubmatch(text)
	return *found != nil
}
