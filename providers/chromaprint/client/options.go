package client

import (
	"math"
	"slices"
	"strconv"
)

// Defaults and bounds of the options. fpcalc reads a bad number as 0 in silence, so Options.check comes first.
const (
	DefaultLength    = 120
	DefaultAlgorithm = 2
	maxSeconds       = 1_000_000
	maxRate          = 768_000
	maxChannels      = 16
	// shortestAlgorithm needs less audio than the others.
	shortestAlgorithm = 5
)

// RawFormats names the headerless formats. fpcalc uses a rate and channels only for these.
var RawFormats = []string{
	"s8", "u8", "s16le", "s16be", "u16le", "u16be", "s24le", "s24be", "u24le", "u24be",
	"s32le", "s32be", "u32le", "u32be", "f32le", "f32be", "f64le", "f64be", "alaw", "mulaw",
}

// Options holds the settings of one call. A Length of 0 reads the whole file.
// Rate and Channels of 0 leave the default of fpcalc, which is 44100 Hz and 1 channel.
type Options struct {
	Length, Chunk       float64
	Algorithm           int
	Raw, Signed         bool
	Overlap, Clock      bool
	Format              string
	Rate, Channels      int
	AllowDamaged, Split bool
}

func (o Options) check() error {
	between := func(v, low, high float64) bool { return !math.IsNaN(v) && v >= low && v <= high }
	switch {
	case !between(o.Length, 0, maxSeconds):
		return &UsageError{"length", "the length is out of range"}
	case o.Split && (!between(o.Chunk, 0, maxSeconds) || o.Chunk == 0):
		return &UsageError{"chunk", "the length of a chunk is out of range"}
	case o.Algorithm < 1 || o.Algorithm > 5:
		return &UsageError{"algorithm", "no such algorithm"}
	case o.Signed && !o.Raw:
		return &UsageError{"signed", "signed values need the raw form"}
	case o.Format == "" && (o.Rate != 0 || o.Channels != 0):
		return &UsageError{"format", "a rate or a number of channels needs a headerless format"}
	case o.Format != "" && !slices.Contains(RawFormats, o.Format):
		return &UsageError{"format", "no such headerless format"}
	case o.Rate < 0 || o.Rate > maxRate:
		return &UsageError{"rate", "the sample rate is out of range"}
	case o.Channels < 0 || o.Channels > maxChannels:
		return &UsageError{"channels", "the number of channels is out of range"}
	}
	return nil
}

// within gives the part of a duration that the length lets fpcalc read.
func (o Options) within(duration float64) float64 {
	if o.Length > 0 {
		return min(duration, o.Length)
	}
	return duration
}

// plain keeps the audio of a call, and gives one compressed fingerprint with the default algorithm.
func (o Options) plain() Options {
	return Options{Length: o.Length, Algorithm: DefaultAlgorithm, Format: o.Format, Rate: o.Rate, Channels: o.Channels, AllowDamaged: o.AllowDamaged}
}

func (o Options) args() []string {
	args := []string{"-json", "-length", number(o.Length), "-algorithm", strconv.Itoa(o.Algorithm)}
	if o.Format != "" {
		args = append(args, "-format", o.Format)
	}
	if o.Rate > 0 {
		args = append(args, "-rate", strconv.Itoa(o.Rate))
	}
	if o.Channels > 0 {
		args = append(args, "-channels", strconv.Itoa(o.Channels))
	}
	if o.Split {
		args = append(args, "-chunk", number(o.Chunk))
	}
	for _, s := range []struct {
		on   bool
		name string
	}{{o.Overlap, "-overlap"}, {o.Clock, "-ts"}, {o.Raw, "-raw"}, {o.Signed, "-signed"}, {o.AllowDamaged, "-ignore-errors"}} {
		if s.on {
			args = append(args, s.name)
		}
	}
	return args
}
