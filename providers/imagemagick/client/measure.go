package client

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Details describes one image that the caller names.
type Details struct {
	Image
	Path   string
	Frames int
	Bytes  int64
}

// Identify decodes each image whole.
func (c Client) Identify(ctx context.Context, call provider.Call, paths []string) ([]Details, error) {
	list, done, err := c.decode(ctx, call, paths)
	if err != nil {
		return nil, err
	}
	defer done()
	all := make([]Details, len(paths))
	for i, p := range list.pictures {
		all[i] = Details{p.frames[0], paths[i], len(p.frames), p.bytes}
	}
	return all, nil
}

type decoded struct {
	*session
	pictures []*picture
}

func (c Client) decode(ctx context.Context, call provider.Call, paths []string) (decoded, func(), error) {
	for _, path := range paths {
		if err := checkInput(path); err != nil {
			return decoded{}, nil, err
		}
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return decoded{}, nil, err
	}
	list, err := s.loadAll(paths)
	if err != nil {
		done()
		return decoded{}, nil, err
	}
	return decoded{s, list}, done, nil
}

// Comparison holds the error between two images: the number of the metric, and the same error from 0 to 1.
type Comparison struct {
	Total, Normalized float64
	// Endless is true when no finite number holds the total.
	Endless, Identical bool
}

// Metrics lists the metrics of magick compare that the provider offers.
var Metrics = []string{"AE", "DSSIM", "MAE", "MSE", "NCC", "PAE", "PHASH", "PSNR", "RMSE", "SSIM"}

// scoreForm reads the one line of compare on stderr, with the place that -subimage-search adds.
var scoreForm = regexp.MustCompile(`^([0-9.e+-]+|inf) \(([0-9.e+-]+|inf)\)(?: @ ([0-9]+),([0-9]+) \[[0-9.e+-]+\])?$`)

type score struct {
	Comparison
	x, y  int
	place bool
}

// score runs compare. It exits 0 or 1 by the likeness of the images, and prints its numbers on stderr.
func (s *session) score(args ...string) (score, error) {
	ended, err := s.run(append([]string{"compare", "-precision", "15"}, args...)...)
	if err != nil {
		return score{}, err
	}
	text := complaints(ended.Stderr)
	parts := scoreForm.FindStringSubmatch(text)
	if ended.Exit > 1 || parts == nil {
		return score{}, mapStderr(text)
	}
	var res score
	if res.Total, err = strconv.ParseFloat(parts[1], 64); err != nil {
		return res, drift("compare")
	}
	if res.Normalized, err = strconv.ParseFloat(parts[2], 64); err != nil {
		return res, drift("compare")
	}
	if res.Endless = math.IsInf(res.Total, 0) || math.IsInf(res.Normalized, 0); res.Endless {
		res.Total, res.Normalized = 0, 0
	}
	if res.place = parts[3] != ""; res.place {
		x, errX := strconv.Atoi(parts[3])
		y, errY := strconv.Atoi(parts[4])
		if errX != nil || errY != nil {
			return res, drift("compare")
		}
		res.x, res.y = x, y
	}
	return res, nil
}

// Compare measures how far the second image is from the first one. The pixels tell whether both are identical,
// because the best value of a metric changes between metrics.
func (c Client) Compare(ctx context.Context, call provider.Call, paths []string, metric, fuzz string) (Comparison, error) {
	if !oneOf(Metrics...)(metric) {
		return Comparison{}, invalid("metric", "unknown metric")
	}
	args := []string{"-metric", metric}
	if fuzz != "" {
		if metric != "AE" || !number(0, 100)(fuzz) {
			return Comparison{}, invalid("limit", "--fuzz goes with the metric AE")
		}
		args = append(args, "-fuzz", fuzz+"%")
	}
	list, done, err := c.decode(ctx, call, paths)
	if err != nil {
		return Comparison{}, err
	}
	defer done()
	if err := sameSize(list.pictures); err != nil {
		return Comparison{}, err
	}
	res, err := list.score(append(append(args, arguments(list.pictures)...), "null:")...)
	res.Identical = list.pictures[0].frames[0].Signature == list.pictures[1].frames[0].Signature
	return res.Comparison, err
}

// Place tells where a part fits best in an image. Its Comparison measures that place.
// Inside is false when magick names a place where the part would leave the image, so it found none.
type Place struct {
	Comparison
	Inside              bool
	X, Y, Width, Height int
}

// PlaceMetrics lists the metrics that find a part.
var PlaceMetrics = []string{"RMSE", "MAE", "MSE"}

// Find searches for a part in an image. The first path is the image.
func (c Client) Find(ctx context.Context, call provider.Call, paths []string, metric string) (Place, error) {
	if !oneOf(PlaceMetrics...)(metric) {
		return Place{}, invalid("find", "unknown metric")
	}
	list, done, err := c.decode(ctx, call, paths)
	if err != nil {
		return Place{}, err
	}
	defer done()
	for _, p := range list.pictures {
		if err := p.single(); err != nil {
			return Place{}, err
		}
	}
	whole, part := list.pictures[0].frames[0], list.pictures[1].frames[0]
	if part.Width > whole.Width || part.Height > whole.Height {
		return Place{}, &SizeError{}
	}
	// Without a threshold of 1, magick adds a warning for a poor match.
	args := []string{"-metric", metric, "-dissimilarity-threshold", "1", "-subimage-search"}
	res, err := list.score(append(append(args, arguments(list.pictures)...), "null:")...)
	if err != nil {
		return Place{}, err
	}
	if !res.place {
		return Place{}, drift("compare")
	}
	if res.x > whole.Width-part.Width || res.y > whole.Height-part.Height {
		return Place{Width: part.Width, Height: part.Height}, nil
	}
	at := Place{Comparison: res.Comparison, Inside: true, X: res.x, Y: res.y, Width: part.Width, Height: part.Height}
	found := list.path(".miff")
	area := fmt.Sprintf("%dx%d+%d+%d", at.Width, at.Height, at.X, at.Y)
	if _, err := list.magick(list.pictures[0].arg, "-crop", area, "+repage", "MIFF:"+found); err != nil {
		return Place{}, err
	}
	cut, err := list.probe("MIFF", found)
	if err != nil {
		return Place{}, err
	}
	at.Identical = cut.frames[0].Signature == part.Signature
	return at, nil
}

// Speed is one line of a benchmark: the conversions per second with a number of threads.
type Speed struct {
	Threads            int
	PerSecond, Elapsed float64
}

// Benchmark holds each measured number of threads, and the image that the conversion made.
type Benchmark struct {
	Image
	Iterations int
	Speeds     []Speed
}

var benchmarkLine = regexp.MustCompile(`^\s*Performance\[([0-9]+)\]: ([0-9]+)i ([0-9.]+)ips [0-9.]+e [0-9.]+u (?:([0-9]+):)?([0-9]+):([0-9.]+)$`)

// Benchmark repeats a conversion in one magick process, first with one thread, then with more.
func (c Client) Benchmark(ctx context.Context, call provider.Call, input string, flags map[string]string) (Benchmark, error) {
	iterations := flags["iterations"]
	if !integer(1, 10_000)(iterations) {
		return Benchmark{}, invalid("repeat", "the number is out of range")
	}
	i := slices.IndexFunc(transforms, func(o option) bool { return o.name == "resize" })
	pixels, _, err := pick(transforms[i:i+1], flags)
	if err != nil {
		return Benchmark{}, err
	}
	list, done, err := c.decode(ctx, call, []string{input})
	if err != nil {
		return Benchmark{}, err
	}
	defer done()
	out := list.path("")
	ended, err := list.run(slices.Concat([]string{"-bench", iterations, list.pictures[0].arg}, pixels, []string{"MIFF:" + out})...)
	if err != nil {
		return Benchmark{}, err
	}
	// magick prints the times on stderr. A failure adds a line.
	text := complaints(ended.Stderr)
	res := Benchmark{}
	for line := range strings.Lines(text) {
		parts := benchmarkLine.FindStringSubmatch(strings.TrimRight(line, "\n"))
		if ended.Exit != 0 || parts == nil || parts[2] != iterations {
			return Benchmark{}, mapStderr(text)
		}
		speed, err := readSpeed(parts)
		if err != nil {
			return Benchmark{}, err
		}
		res.Speeds = append(res.Speeds, speed)
	}
	if len(res.Speeds) == 0 {
		return Benchmark{}, drift("bench")
	}
	result, err := list.probe("MIFF", out)
	if err != nil {
		return Benchmark{}, err
	}
	res.Image = result.frames[0]
	res.Iterations, err = strconv.Atoi(iterations)
	return res, err
}

func readSpeed(parts []string) (Speed, error) {
	var n [7]float64
	for i, part := range parts[1:] {
		if part == "" {
			continue
		}
		value, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return Speed{}, drift("bench")
		}
		n[i] = value
	}
	return Speed{Threads: int(n[0]), PerSecond: n[2], Elapsed: n[3]*3600 + n[4]*60 + n[5]}, nil
}
