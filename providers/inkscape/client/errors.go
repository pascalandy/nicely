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
	Hidden      = "hidden"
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
	{"Error parsing a 'points' attribute", Broken},
	{"could not parse transform attribute", Broken},
	{"parsing error", Broken},
	{"parser error", Broken},
	{"create_from_data_uri: malformed document", Broken},
	{"No pages selected", Missing},
	{"was not found in the document", Missing},
	{"is not a visible item", Missing},
	{"URI::getContents failed", External},
	{"Failed to open CMS profile URI", External},
	{"Invalid glyph found", Font},
	{"font face rule limited support", Font},
	{"unknown type: svg:", Unsupported},
}

// Messages of a complete result. checkSVG refuses each external file before the run.
// So the later ones are about the address of a link, a filter without an image, or a style that Inkscape does not know.
// HTML is accepted only when its switch has another drawing.
var harmless = []string{
	"Fontconfig error: Cannot load default config file",
	"Failed to wrap object of type 'PangoFT2FontMap'",
	"Failed to wrap object of type 'GtkRecentManager'",
	"is not an absolute URI using the “file” scheme",
	"Can't get document for referenced URI",
	"SPFeImage::reread_href: failed to load image",
	"unknown type: svg:foreignObject",
	"Ignoring unrecognized CSS property",
	"An Adobe proprietary tag was found",
}

func diagnostics(stderr string) error {
	unknown := false
	for line := range strings.SplitSeq(stderr, "\n") {
		if quiet(line) {
			continue
		}
		for _, p := range patterns {
			if strings.Contains(line, p.text) {
				return refuse(p.cause)
			}
		}
		unknown = true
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
	// An element of another vocabulary, such as editor metadata, is not part of the drawing.
	if _, name, found := strings.Cut(line, "WARNING: unknown type: "); found && !strings.HasPrefix(name, "svg:") {
		return true
	}
	for _, text := range harmless {
		if strings.Contains(line, text) {
			return true
		}
	}
	return false
}
