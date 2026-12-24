package client

import (
	"errors"
	"math"
	"regexp"
	"strconv"
)

// Measure holds what cjxl reports about an encode that it discards.
type Measure struct {
	Input         string
	Width, Height int
	Reps          int
	// Bytes is exact only when Exact is true. cjxl rounds a large size to a tenth of a kB.
	Bytes        int64
	Exact        bool
	BitsPerPixel float64
	// Speed is in megapixels per second, over all repetitions as cjxl summarizes them.
	Speed float64
}

// The shapes of sources/cjxl-benchmark.txt.
var (
	sizeLine  = regexp.MustCompile(`(?m)^Compressed to ([0-9]+(?:\.[0-9]+)?) (bytes|kB) \(([0-9]+\.[0-9]+) bpp(?:/frame)?\)\.$`)
	speedLine = regexp.MustCompile(`(?m)^([0-9]+) x ([0-9]+), (?:[a-z]+: )?([0-9]+(?:\.[0-9]+)?) MP/s(?: \[[0-9.]+, [0-9.]+\])?(?:, ([0-9]+) reps)?, [0-9]+ threads\.$`)
)

// parseMeasure reads the two result lines of cjxl --disable_output, and refuses any other shape.
func parseMeasure(stderr []byte, reps int) (Measure, error) {
	size, speed := sizeLine.FindSubmatch(stderr), speedLine.FindSubmatch(stderr)
	if size == nil || speed == nil {
		return Measure{}, errors.New("cjxl reported no size or no speed")
	}
	ran := 1
	if len(speed[4]) > 0 {
		ran, _ = strconv.Atoi(string(speed[4]))
	}
	amount, e1 := strconv.ParseFloat(string(size[1]), 64)
	bpp, e2 := strconv.ParseFloat(string(size[3]), 64)
	rate, e3 := strconv.ParseFloat(string(speed[3]), 64)
	w, e4 := strconv.Atoi(string(speed[1]))
	h, e5 := strconv.Atoi(string(speed[2]))
	if errors.Join(e1, e2, e3, e4, e5) != nil || amount <= 0 || w < 1 || h < 1 || ran != reps {
		return Measure{}, errors.New("cjxl reported an invalid measure")
	}
	exact := string(size[2]) == "bytes"
	if !exact {
		amount *= 1000
	}
	return Measure{Width: w, Height: h, Reps: ran, Bytes: int64(math.Round(amount)), Exact: exact, BitsPerPixel: bpp, Speed: rate}, nil
}
