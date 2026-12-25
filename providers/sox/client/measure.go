package client

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Details describes one file that the caller names.
type Details struct {
	Sound
	Path     string
	Warnings []string
}

// Inspect decodes each file whole.
func (c Client) Inspect(ctx context.Context, call provider.Call, r Request) ([]Details, error) {
	list, _, done, err := c.read(ctx, call, r)
	if err != nil {
		return nil, err
	}
	defer done()
	all := make([]Details, len(list))
	for i, in := range list {
		all[i] = Details{in.Sound, in.path, in.warnings}
	}
	return all, nil
}

func (c Client) read(ctx context.Context, call provider.Call, r Request) ([]loaded, *session, func(), error) {
	t := task{}
	if err := r.sources(&t); err != nil {
		return nil, nil, nil, err
	}
	for _, in := range t.inputs {
		if err := checkInput(in.path); err != nil {
			return nil, nil, nil, err
		}
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return nil, nil, nil, err
	}
	list, err := s.loadAll(t, &Result{})
	if err != nil {
		done()
		return nil, nil, nil, err
	}
	return list, s, done, nil
}

// Stats holds the measures of sox by their names.
type Stats struct {
	Sound
	// Amplitude holds the answer of the effect stat. Overall and Channels hold the answer of stats.
	Amplitude, Overall map[string]any
	Channels           []map[string]any
}

// Stats measures the levels, and the loudness on request.
func (c Client) Stats(ctx context.Context, call provider.Call, r Request) (Stats, error) {
	window := r.Flags["window"]
	if window == "" {
		window = "0.05"
	}
	if !number(0.01, 10)(window) {
		return Stats{}, invalid("window", "--window is out of range")
	}
	list, s, done, err := c.read(ctx, call, r)
	if err != nil {
		return Stats{}, err
	}
	defer done()
	in := list[0]
	res := Stats{Sound: in.Sound}
	options := []string{"stat", "-j"}
	if r.on("loudness") {
		options = append(options, "-e")
	}
	if err := s.measure(in, &res.Amplitude, options...); err != nil {
		return res, err
	}
	var both struct {
		Overall  map[string]any   `json:"overall"`
		Channels []map[string]any `json:"channels"`
	}
	if err := s.measure(in, &both, "stats", "-j", "-w", window); err != nil {
		return res, err
	}
	res.Overall, res.Channels = both.Overall, both.Channels
	read, ok := res.Amplitude["samples_read"].(float64)
	if !ok || int64(read) != in.Samples*int64(in.Channels) || res.Overall == nil || len(res.Channels) != in.Channels {
		return res, drift("statistics")
	}
	if in.Channels > 1 {
		// stat reads all channels as one row of samples, so the steps between them mean nothing.
		for _, name := range []string{"rough_frequency", "maximum_delta", "minimum_delta", "mean_delta", "rms_delta"} {
			delete(res.Amplitude, name)
		}
	}
	return res, nil
}

var (
	// endlessNumber finds the numbers that JSON does not know, such as the level of silence in decibels.
	endlessNumber = regexp.MustCompile(`:\s*-?(inf|nan)\b`)
	// lastComma finds the comma that stat leaves at its end when the audio is silent.
	lastComma = regexp.MustCompile(`,\s*}`)
)

func (s *session) measure(in loaded, into any, effect ...string) error {
	const limit = 1_000_000
	ended, rep, err := s.capture(limit, slices.Concat(in.args(in.name), []string{"-n"}, effect)...)
	if err != nil {
		return err
	}
	if err := mapRun(rep); err != nil {
		return err
	}
	text := string(ended.Stderr)
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end < start {
		return drift("statistics")
	}
	text = lastComma.ReplaceAllString(endlessNumber.ReplaceAllString(text[start:end+1], ": null"), "}")
	if json.Unmarshal([]byte(text), into) != nil {
		return drift("statistics")
	}
	return nil
}

// Played says what the device got.
type Played struct {
	Files, Clipped int64
	Seconds        float64
	Warnings       []string
}

// Play sends the files to the audio device, one after the other. It ends with the audio.
func (c Client) Play(ctx context.Context, call provider.Call, r Request) (Played, error) {
	driver, device, err := r.device()
	if err != nil {
		return Played{}, err
	}
	effects, err := parseEffects(r.Lists["effect"])
	if err != nil {
		return Played{}, err
	}
	for _, path := range files(effects) {
		if err := checkInput(path); err != nil {
			return Played{}, err
		}
	}
	list, s, done, err := c.read(ctx, call, r)
	if err != nil {
		return Played{}, err
	}
	defer done()
	words, err := s.chain(effects)
	if err != nil {
		return Played{}, err
	}
	res := Played{Warnings: []string{}}
	for _, in := range list {
		rep, err := s.sox(slices.Concat([]string{"-q"}, in.args(in.name), []string{"-t", driver, device}, words)...)
		if err != nil {
			return res, err
		}
		if len(rep.fails) > 0 && strings.HasPrefix(rep.fails[0].text, "can't open output file") || rep.exit != 0 && len(rep.fails) == 0 {
			detail := "sox stopped"
			if len(rep.fails) > 0 {
				detail = rep.fails[0].text
			}
			return res, &DeviceError{device, detail}
		}
		if err := mapRun(rep); err != nil {
			return res, err
		}
		res.Files++
		res.Seconds += in.Seconds()
		res.Clipped = max(res.Clipped, rep.clipped)
		res.Warnings = append(res.Warnings, rep.warnings()...)
	}
	res.Seconds = math.Round(res.Seconds*1000) / 1000
	return res, nil
}
