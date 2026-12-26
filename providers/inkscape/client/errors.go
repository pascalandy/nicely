package client

import (
	"errors"
	"strings"
)

var (
	ErrDrawing  = errors.New("invalid drawing")
	ErrOptions  = errors.New("invalid options")
	ErrResult   = errors.New("incomplete result")
	ErrOccupied = errors.New("occupied destination")
)

// Causes of a refused drawing. Each one has a hint in the catalog.
const (
	Broken      = "broken"
	External    = "external"
	Unsupported = "unsupported"
	Missing     = "missing"
	Font        = "font"
)

// Drawing says why a drawing or a selection is refused.
type Drawing struct{ Cause string }

func (e *Drawing) Error() string { return "invalid drawing: " + e.Cause }
func (*Drawing) Unwrap() error   { return ErrDrawing }

func refuse(cause string) error { return &Drawing{cause} }

// Each pattern was seen with exit 0 and a partial or wrong result. sources/probes.txt has the runs.
var patterns = []struct{ text, cause string }{
	{"Malformed SVG path", Broken},
	{"Invalid number in the 'points' attribute", Broken},
	{"could not parse transform attribute", Broken},
	{"parser error", Broken},
	{"No pages selected", Missing},
	{"was not found in the document", Missing},
	{"is not a visible item", Missing},
	{"URI::getContents failed", External},
	{"Invalid glyph found", Font},
}

// Messages of a complete result. checkSVG refuses each external file before, so the last three are about the address of a link or a filter without an image.
var harmless = []string{
	"Fontconfig error: Cannot load default config file",
	"Failed to wrap object of type 'PangoFT2FontMap'",
	"Failed to wrap object of type 'GtkRecentManager'",
	"is not an absolute URI using the “file” scheme",
	"Can't get document for referenced URI",
	"SPFeImage::reread_href: failed to load image",
}

func diagnostics(stderr string) error {
	unknown := false
	for line := range strings.SplitSeq(stderr, "\n") {
		for _, p := range patterns {
			if strings.Contains(line, p.text) {
				return refuse(p.cause)
			}
		}
		unknown = unknown || !quiet(line)
	}
	if unknown {
		return ErrResult
	}
	return nil
}

func quiet(line string) bool {
	if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "Exporting only object with id=") && strings.HasSuffix(line, "all other objects hidden.") {
		return true
	}
	for _, text := range harmless {
		if strings.Contains(line, text) {
			return true
		}
	}
	return false
}
