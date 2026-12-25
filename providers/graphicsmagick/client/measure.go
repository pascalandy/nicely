package client

import (
	"context"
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

// Comparison holds the error of each channel and of the whole image. A metric is Endless when no finite number holds it.
type Comparison struct {
	Channels           map[string]float64
	Total              float64
	Endless, Identical bool
	Within             bool
}

// Metrics lists the metrics of gm compare.
var Metrics = []string{"MAE", "MSE", "PAE", "PSNR", "RMSE"}

var (
	channelLine = regexp.MustCompile(`^\s*([A-Z][a-z]+):\s+([0-9.]+|inf)(\s+[0-9.]+)?\s*$`)
	limitLine   = regexp.MustCompile(`^\S*gm compare: image difference exceeds limit \([0-9.e+-]+ > [0-9.e+-]+\)\.$`)
)

// Compare measures how far the second image is from the first one.
func (c Client) Compare(ctx context.Context, call provider.Call, paths []string, metric, limit string) (Comparison, error) {
	if !oneOf(Metrics...)(metric) {
		return Comparison{}, invalid("metric", "unknown metric")
	}
	if limit != "" && (metric == "PSNR" || !number(0, 1)(limit)) {
		return Comparison{}, invalid("limit", "--maximum-error is out of range")
	}
	list, done, err := c.decode(ctx, call, paths)
	if err != nil {
		return Comparison{}, err
	}
	defer done()
	if err := sameSize(list.pictures); err != nil {
		return Comparison{}, err
	}
	args := []string{"compare", "-metric", metric}
	if limit != "" {
		args = append(args, "-maximum-error", limit)
	}
	ended, err := list.run(append(args, arguments(list.pictures)...)...)
	if err != nil {
		return Comparison{}, err
	}
	stderr := complaints(ended.Stderr)
	exceeds := ended.Exit == 1 && limit != "" && limitLine.MatchString(stderr)
	if !exceeds && (ended.Exit != 0 || stderr != "") {
		return Comparison{}, mapStderr(stderr)
	}
	res, err := parseComparison(string(ended.Stdout))
	res.Within = !exceeds
	res.Identical = res.Endless || metric != "PSNR" && res.Total == 0
	return res, err
}

func parseComparison(out string) (Comparison, error) {
	res := Comparison{Channels: map[string]float64{}}
	total := false
	for line := range strings.Lines(out) {
		parts := channelLine.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if parts == nil {
			continue
		}
		n, err := strconv.ParseFloat(parts[2], 64)
		if err != nil {
			return res, drift("compare")
		}
		switch {
		case parts[1] == "Total":
			total, res.Endless = true, parts[2] == "inf"
			if !res.Endless {
				res.Total = n
			}
		case parts[2] != "inf":
			res.Channels[strings.ToLower(parts[1])] = n
		}
	}
	if !total {
		return res, drift("compare")
	}
	return res, nil
}

// Speed holds the times of gm in seconds, and the image that the measured conversion made.
type Speed struct {
	Image
	Threads, Iterations   int
	User, System, Elapsed float64
	PerSecond             float64
	// FullDuration is true when gm repeated the conversion for the whole requested duration.
	FullDuration bool
}

var (
	benchmarkLine = regexp.MustCompile(`^Results: ([0-9]+) threads ([0-9]+) iter ([0-9.]+)s user ([0-9.]+)s total ([0-9.]+) iter/s ([0-9.]+) iter/cpu$`)
	timeLine      = regexp.MustCompile(`^convert .* ([0-9.]+)s user ([0-9.]+)s system [0-9]+% cpu ([0-9.]+) total$`)
)

// Benchmark repeats a conversion in one gm process. Time runs it once.
func (c Client) Benchmark(ctx context.Context, call provider.Call, input string, flags map[string]string) (Speed, error) {
	iterations, duration := flags["iterations"], flags["duration"]
	args := []string{"benchmark", "-iterations", iterations}
	switch {
	case (iterations == "") == (duration == ""):
		return Speed{}, invalid("repeat", "--iterations and --duration exclude each other")
	case iterations != "" && !integer(1, 1_000_000)(iterations), duration != "" && !integer(1, 60)(duration):
		return Speed{}, invalid("repeat", "the number is out of range")
	case duration != "":
		args = []string{"benchmark", "-duration", duration}
	}
	speed, err := c.measure(ctx, call, input, flags, args, benchmarkLine)
	if seconds, _ := strconv.Atoi(duration); seconds > 0 {
		speed.FullDuration = speed.Elapsed >= float64(seconds)
	}
	return speed, err
}

// Time gives the processor time and the elapsed time of one conversion.
func (c Client) Time(ctx context.Context, call provider.Call, input string, flags map[string]string) (Speed, error) {
	return c.measure(ctx, call, input, flags, []string{"time"}, timeLine)
}

// measured holds the flags of both commands that change the pixels.
func measured() []option {
	i := slices.IndexFunc(transforms, func(o option) bool { return o.name == "resize" })
	return transforms[i : i+1]
}

func (c Client) measure(ctx context.Context, call provider.Call, input string, flags map[string]string, args []string, form *regexp.Regexp) (Speed, error) {
	pixels, _, err := pick(measured(), flags)
	if err != nil {
		return Speed{}, err
	}
	list, done, err := c.decode(ctx, call, []string{input})
	if err != nil {
		return Speed{}, err
	}
	defer done()
	out := list.path("")
	args = append(append(append(args, "convert"), list.pictures[0].arg), pixels...)
	ended, err := list.run(append(args, "MIFF:"+out)...)
	if err != nil {
		return Speed{}, err
	}
	// gm prints the times on stderr. A failure adds a line.
	text := strings.TrimSpace(complaints(ended.Stderr) + string(ended.Stdout))
	parts := form.FindStringSubmatch(text)
	if ended.Exit != 0 || parts == nil || strings.Contains(text, "\n") {
		return Speed{}, mapStderr(text)
	}
	result, err := list.probe("MIFF", out)
	if err != nil {
		return Speed{}, err
	}
	n := make([]float64, len(parts))
	for i, part := range parts[1:] {
		if n[i], err = strconv.ParseFloat(part, 64); err != nil {
			return Speed{}, drift("time")
		}
	}
	speed := Speed{Image: result.frames[0]}
	if form == timeLine {
		speed.Iterations, speed.User, speed.System, speed.Elapsed = 1, n[0], n[1], n[2]
		return speed, nil
	}
	speed.Threads, speed.Iterations, speed.User, speed.Elapsed, speed.PerSecond = int(n[0]), int(n[1]), n[2], n[3], n[4]
	return speed, nil
}
