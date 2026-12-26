package client

import (
	"math"
	"strconv"
	"strings"
)

type Box struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// parseBoxes skips empty lines: Inkscape writes one for each line break of a text, and for a drawing without objects.
func parseBoxes(text string) ([]Box, error) {
	boxes := []Box{}
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, ",")
		if len(fields) != 5 || fields[0] == "" {
			return nil, ErrResult
		}
		b := Box{ID: fields[0]}
		for i, p := range []*float64{&b.X, &b.Y, &b.Width, &b.Height} {
			n, err := strconv.ParseFloat(fields[i+1], 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || i >= 2 && n < 0 {
				return nil, ErrResult
			}
			*p = n
		}
		boxes = append(boxes, b)
	}
	return boxes, nil
}
