package client

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Drawing is one symbol as terminal text.
type Drawing struct {
	Text, Style, Level                      string
	Version, Modules, Lines, Columns, Bytes int
	DataBytes                               int
	// InkMarksDark is true when the painted cells are the dark modules of the symbol.
	InkMarksDark bool
	Color        bool
}

// Show draws one symbol as text and checks each of its cells.
func (c Client) Show(ctx context.Context, call provider.Call, o Options, style string) (Drawing, error) {
	if style == "" {
		style = "utf8"
	}
	if styles[style] == "" {
		return Drawing{}, invalid("style", "unknown --style")
	}
	if _, err := number("margin", o.Margin, 0, maxShowMargin, 0); err != nil {
		return Drawing{}, err
	}
	s, err := o.prepare()
	if err != nil {
		return Drawing{}, err
	}
	if err := c.check(ctx, call); err != nil {
		return Drawing{}, err
	}
	m, version, err := c.matrix(ctx, call, s)
	if err != nil {
		return Drawing{}, err
	}
	raw, err := c.run(ctx, call, s.args(styles[style], s.margin, "-"))
	if err != nil {
		return Drawing{}, err
	}
	d := Drawing{
		Text: string(raw), Style: style, Level: s.Level, Version: version, Modules: len(m), Bytes: len(raw), DataBytes: s.dataBytes,
		InkMarksDark: slices.Contains([]string{"ascii", "utf8-inverted", "ansi", "ansi256", "ansiutf8-inverted"}, style),
		Color:        strings.HasPrefix(style, "ansi"),
	}
	cells, err := readCells(d.Text, style)
	if err != nil {
		return Drawing{}, err
	}
	d.Lines, d.Columns = strings.Count(d.Text, "\n"), len(cells[0])
	top, across := s.margin, 1
	if strings.Contains(style, "utf8") {
		// One line holds two rows, so qrencode rounds the upper margin down to whole lines.
		top = s.margin / 2 * 2
	} else {
		across = 2
	}
	rows := len(m) + 2*top
	if strings.Contains(style, "utf8") {
		rows++ // An odd number of modules leaves half a line, which is light.
	}
	if len(cells) != rows {
		return Drawing{}, errors.New("unexpected number of lines in the drawing")
	}
	for y, row := range cells {
		if len(row) != across*(len(m)+2*s.margin) {
			return Drawing{}, errors.New("unexpected width of the drawing")
		}
		for x, ink := range row {
			if ink != (m.dark(x/across, y+s.margin-top, s.margin) == d.InkMarksDark) {
				return Drawing{}, errors.New("the drawing differs from the symbol")
			}
		}
	}
	return d, nil
}

// readCells gives the painted cells of each row. A line of a UTF-8 style holds two rows.
func readCells(text, style string) ([][]bool, error) {
	if !utf8.ValidString(text) || !strings.HasSuffix(text, "\n") {
		return nil, errors.New("the drawing is cut short")
	}
	painted := style == "ansi" || style == "ansi256"
	var rows [][]bool
	for line := range strings.Lines(text) {
		var upper, lower []bool
		black := false
		for line = strings.TrimSuffix(line, "\n"); line != ""; {
			if code, rest, ok := strings.Cut(line, "m"); ok && strings.HasPrefix(line, "\x1b[") {
				black = code == "\x1b[40" || code == "\x1b[48;5;16"
				line = rest
				continue
			}
			r, size := utf8.DecodeRuneInString(line)
			line = line[size:]
			switch {
			case r == ' ' && painted:
				upper = append(upper, black)
			case r == ' ':
				upper, lower = append(upper, false), append(lower, false)
			case r == '#' && strings.HasPrefix(style, "ascii"), r == '█':
				upper, lower = append(upper, true), append(lower, true)
			case r == '▀':
				upper, lower = append(upper, true), append(lower, false)
			case r == '▄':
				upper, lower = append(upper, false), append(lower, true)
			default:
				return nil, errors.New("unknown cell in the drawing")
			}
		}
		rows = append(rows, upper)
		if strings.Contains(style, "utf8") {
			rows = append(rows, lower)
		}
	}
	return rows, nil
}
