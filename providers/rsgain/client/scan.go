package client

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Bounds and default of the target loudness, in LUFS.
const (
	MinLoudness     = -30
	MaxLoudness     = -5
	DefaultLoudness = -18
)

// Client runs rsgain through sdk/wrap.
type Client struct {
	Manifest []byte
}

// Options holds the settings of a measure.
type Options struct {
	Loudness        int
	PreventClipping bool
	Album           bool
}

// Level is the measure of one track or of one album.
type Level struct {
	// Measurable is false for silence, or for audio under 400 ms. Loudness is then 0.
	Measurable bool
	Loudness   float64
	Gain       float64
	Peak       float64
	Clipping   bool
	// gain and peak are the texts that rsgain writes in the tags.
	gain, peak string
}

// Scan holds the level of each file, in input order, and of the album when Options asks for it.
type Scan struct {
	Tracks []Level
	Album  Level
}

func (o Options) args(mode string) []string {
	args := []string{"custom", "-s", mode, "-O", "-l", strconv.Itoa(o.Loudness), "-c", "n"}
	if o.PreventClipping {
		args[len(args)-1] = "p"
	}
	if o.Album {
		args = append(args, "-a")
	}
	return args
}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "rsgain", Args: args, Input: input, Manifest: c.Manifest,
		Env: map[string]string{"LC_ALL": "C"},
	}
}

func (c Client) installed(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("", nil)); problem != nil {
		return &OutcomeError{*problem}
	}
	return nil
}

// prepare makes the checks that every command shares, and reads each input.
func (c Client) prepare(ctx context.Context, call provider.Call, inputs []string, o Options) ([]media, error) {
	if err := c.installed(ctx, call); err != nil {
		return nil, err
	}
	if o.Loudness < MinLoudness || o.Loudness > MaxLoudness {
		return nil, &UsageError{"loudness", "the target loudness is out of range"}
	}
	seen := make([]os.FileInfo, 0, len(inputs))
	read := make([]media, 0, len(inputs))
	for _, path := range inputs {
		if err := platform.CheckRegularInput(path); err != nil {
			return nil, pathError(path, "input", err)
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, pathError(path, "input", err)
		}
		for _, other := range seen {
			if os.SameFile(info, other) {
				return nil, &UsageError{"repeated", "the same file appears twice: " + path}
			}
		}
		seen = append(seen, info)
	}
	for _, path := range inputs {
		m, err := inspect(path)
		if err != nil {
			return nil, pathError(path, "input", err)
		}
		read = append(read, m)
	}
	return read, nil
}

// Scan measures files without changing them.
func (c Client) Scan(ctx context.Context, call provider.Call, inputs []string, o Options) (Scan, error) {
	if _, err := c.prepare(ctx, call, inputs, o); err != nil {
		return Scan{}, err
	}
	return c.measure(ctx, call, "s", inputs, inputs, o)
}

// measure runs one scan or one write of tags on paths. Its errors name the files of the user.
func (c Client) measure(ctx context.Context, call provider.Call, mode string, paths, names []string, o Options) (Scan, error) {
	args := o.args(mode)
	for _, path := range paths {
		args = append(args, platform.FileArg(path))
	}
	input := names[0]
	if len(names) > 1 {
		input = strings.Join(names, ", ")
	}
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return Scan{}, &OutcomeError{*problem}
	}
	if ended.Exit != 0 {
		if !unreadable(ended.Stderr) {
			return Scan{}, &OutcomeError{ended.Failed()}
		}
		if len(paths) == 1 {
			return Scan{}, &FileError{CodeInvalidAudio, names[0]}
		}
		if err := c.blame(ctx, call, paths, names, o); err != nil {
			return Scan{}, err
		}
		return Scan{}, &OutcomeError{ended.Failed()}
	}
	scan, missing, ok := parseScan(string(ended.Stdout), paths, o.Album)
	switch {
	case missing >= 0 && len(paths) > 1:
		if err := c.blame(ctx, call, paths, names, o); err != nil {
			return Scan{}, err
		}
		return Scan{}, &OutcomeError{ended.Malformed()}
	case missing >= 0:
		return Scan{}, &FileError{CodeInvalidAudio, names[missing]}
	case !ok:
		return Scan{}, &OutcomeError{ended.Malformed()}
	case o.Album && !scan.Album.Measurable:
		return Scan{}, &FileError{CodeSilentAlbum, input}
	}
	return scan, nil
}

// blame measures each file alone and returns the first error. rsgain does not name the file that it cannot
// read, and two files of a call can have one name.
func (c Client) blame(ctx context.Context, call provider.Call, paths, names []string, o Options) error {
	for i := range paths {
		if _, err := c.measure(ctx, call, "s", paths[i:i+1], names[i:i+1], Options{Loudness: o.Loudness}); err != nil {
			return err
		}
	}
	return nil
}

const scanHeader = "Filename\tLoudness (LUFS)\tGain (dB)\tPeak\t Peak (dB)\tPeak Type\tClipping Adjustment?\n"

// parseScan reads the table of rsgain, which has one row per file in the order of the call.
// rsgain leaves out a file without audio and exits 0. missing is the index of that file, or -1.
func parseScan(out string, paths []string, album bool) (scan Scan, missing int, ok bool) {
	if out == "" {
		// rsgain could read none of the files, such as for a codec that its build lacks.
		return scan, 0, false
	}
	out, ok = strings.CutPrefix(out, scanHeader)
	if !ok {
		return scan, -1, false
	}
	row := func(name string) (level Level, found, valid bool) {
		rest, found := strings.CutPrefix(out, name+"\t")
		if !found {
			return level, false, false
		}
		line, rest, ended := strings.Cut(rest, "\n")
		out = rest
		level, valid = parseLevel(strings.Split(line, "\t"))
		return level, true, valid && ended
	}
	for i, path := range paths {
		level, found, valid := row(filepath.Base(path))
		if !found {
			return scan, i, false
		}
		if !valid {
			return scan, -1, false
		}
		scan.Tracks = append(scan.Tracks, level)
	}
	if album {
		if scan.Album, _, ok = row("Album"); !ok {
			return scan, -1, false
		}
	}
	return scan, -1, out == ""
}

// parseLevel reads the cells that follow the name: loudness, gain, peak, peak in dB, peak type, and clipping.
func parseLevel(cells []string) (Level, bool) {
	if len(cells) != 6 || cells[4] != "Sample" || cells[5] != "Y" && cells[5] != "N" {
		return Level{}, false
	}
	level := Level{Clipping: cells[5] == "Y", gain: cells[1] + " dB", peak: cells[2]}
	var err error
	if level.Peak, err = strconv.ParseFloat(cells[2], 64); err != nil || level.Peak < 0 || math.IsInf(level.Peak, 0) || math.IsNaN(level.Peak) {
		return Level{}, false
	}
	if cells[0] == "-∞" {
		// The gain of a silent album is infinite, and the gain of a silent track is 0.
		return level, true
	}
	level.Measurable = true
	if level.Loudness, err = strconv.ParseFloat(cells[0], 64); err != nil {
		return Level{}, false
	}
	level.Gain, err = strconv.ParseFloat(cells[1], 64)
	return level, err == nil && !math.IsInf(level.Gain+level.Loudness, 0) && !math.IsNaN(level.Gain+level.Loudness)
}
