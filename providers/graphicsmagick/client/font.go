package client

import "os"

// blankFont is a BDF font that holds only a space.
const blankFont = `STARTFONT 2.1
FONT -nicely-blank-medium-r-normal--12-120-72-72-c-60-iso10646-1
SIZE 12 72 72
FONTBOUNDINGBOX 6 12 0 -2
STARTPROPERTIES 4
FONT_ASCENT 10
FONT_DESCENT 2
CHARSET_REGISTRY "ISO10646"
CHARSET_ENCODING "1"
ENDPROPERTIES
CHARS 1
STARTCHAR space
ENCODING 32
SWIDTH 500 0
DWIDTH 6 0
BBX 1 1 0 0
BITMAP
00
ENDCHAR
ENDFONT
`

// unlabeled gives the first arguments of each montage. gm measures its label font even without a label,
// and starts Ghostscript for its default font. A private font keeps gm alone, and +label drops the labels inside the images.
func (s *session) unlabeled() ([]string, error) {
	if s.font == "" {
		path := s.path(".bdf")
		if err := os.WriteFile(path, []byte(blankFont), 0o600); err != nil {
			return nil, err
		}
		s.font = path
	}
	return []string{"-font", s.font, "+label"}, nil
}
