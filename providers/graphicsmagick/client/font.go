package client

import (
	_ "embed"
	"os"
)

//go:embed blank.bdf
var blankFont []byte

// unlabeled gives the first arguments of each montage. gm measures its label font even without a label,
// and starts Ghostscript for its default font. A private font keeps gm alone, and +label drops the labels inside the images.
func (s *session) unlabeled() ([]string, error) {
	if s.font == "" {
		path := s.path(".bdf")
		if err := os.WriteFile(path, blankFont, 0o600); err != nil {
			return nil, err
		}
		s.font = path
	}
	return []string{"-font", s.font, "+label"}, nil
}
