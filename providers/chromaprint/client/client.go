// Package client runs fpcalc through sdk/wrap, and refuses the audio that fpcalc reads in part with exit 0.
package client

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "fpcalc"
	// outputLimit holds the raw values of about two weeks of audio.
	outputLimit = 128 << 20
	// tolerance is the audio in seconds that can be missing before a file counts as damaged.
	tolerance = 1.0
)

// Client holds the manifest that declares fpcalc.
type Client struct{ Manifest []byte }

// Print is one fingerprint. Text holds its compressed form, or Values its raw form.
type Print struct {
	Items  int
	Text   string
	Values []int64
}

// Audio describes what fpcalc read of one file.
type Audio struct {
	// Duration is what the file states, or 0 when it states nothing.
	Duration float64
	// Analyzed is the length of the audio that fpcalc read, within an eighth of a second.
	// It is 0 when the audio is too short to measure.
	Analyzed float64
	Damaged  bool
}

// Whole is the fingerprint of one file.
type Whole struct {
	Audio
	Print
}

// Chunk is the fingerprint of one part. UnixTime is 0 unless Options.Clock is set.
type Chunk struct {
	Print
	Start, Duration, UnixTime float64
}

// Chunks holds the parts of one file, in order.
type Chunks struct {
	Audio
	Parts []Chunk
}

func (c Client) program(input string, args ...string) wrap.Program {
	return wrap.Program{Name: program, Args: args, Manifest: c.Manifest, Input: input, OutputLimit: outputLimit}
}

// Prepare makes every check that needs no audio, and names the first input that fails.
func (c Client) Prepare(ctx context.Context, call provider.Call, inputs []string, o Options) error {
	if err := o.check(); err != nil {
		return err
	}
	for _, input := range inputs {
		if err := checkInput(input); err != nil {
			return err
		}
	}
	if _, problem := wrap.Check(ctx, call, c.program("")); problem != nil {
		return &WrapError{*problem}
	}
	return nil
}

// run gives the answers of one call, and whether fpcalc met an error in the audio.
func (c Client) run(ctx context.Context, call provider.Call, input string, o Options) ([]answer, bool, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, append(o.args(), fileArg(input))...))
	if problem != nil {
		return nil, false, &WrapError{*problem}
	}
	if err := mapExit(input, ended, o.AllowDamaged); err != nil {
		return nil, false, err
	}
	answers, ok := parse(ended.Stdout, o)
	if !ok {
		return nil, false, &WrapError{ended.Malformed()}
	}
	return answers, strings.Contains(string(ended.Stderr), "ERROR: "), nil
}

// survey reads the audio once with algorithm 2, whose number of items gives the length of the audio.
// fpcalc exits 0 for many cut files, and prints the duration that their header states.
func (c Client) survey(ctx context.Context, call provider.Call, input string, o Options) (Audio, Print, error) {
	cut, err := cutWAV(input)
	if err != nil {
		return Audio{}, Print{}, err
	}
	if cut && !o.AllowDamaged {
		return Audio{}, Print{}, &DamagedError{input}
	}
	answers, damaged, err := c.run(ctx, call, input, o.plain())
	var short *TooShortError
	if errors.As(err, &short) && o.Algorithm == shortestAlgorithm {
		return Audio{Damaged: cut}, Print{}, nil
	}
	if err != nil {
		return Audio{}, Print{}, err
	}
	a := Audio{Duration: *answers[0].Duration, Analyzed: seconds(answers[0].print.Items), Damaged: damaged || cut}
	if a.Duration > 0 && o.within(a.Duration)-a.Analyzed > tolerance {
		if !o.AllowDamaged {
			return Audio{}, Print{}, &DamagedError{input}
		}
		a.Damaged = true
	}
	return a, answers[0].print, nil
}

// seconds gives the length of the audio behind n items of algorithm 2.
// sources/fpcalc-experiments.txt holds the counts that fix these numbers.
func seconds(n int) float64 {
	const rate, frame, step, lead = 11025, 4096, 1365, 18
	return float64((n+lead)*step+frame) / rate
}

// Whole gives one fingerprint of a file that Prepare accepted.
func (c Client) Whole(ctx context.Context, call provider.Call, input string, o Options) (Whole, error) {
	audio, found, err := c.survey(ctx, call, input, o)
	if err != nil {
		return Whole{}, err
	}
	if o == o.plain() {
		return Whole{audio, found}, nil
	}
	answers, damaged, err := c.run(ctx, call, input, o)
	if err != nil {
		return Whole{}, err
	}
	audio.Duration = *answers[0].Duration
	audio.Damaged = audio.Damaged || damaged
	return Whole{audio, answers[0].print}, nil
}

// Chunks gives one fingerprint for each part of a file that Prepare accepted.
func (c Client) Chunks(ctx context.Context, call provider.Call, input string, o Options) (Chunks, error) {
	audio, _, err := c.survey(ctx, call, input, o)
	if err != nil {
		return Chunks{}, err
	}
	began := time.Now()
	answers, damaged, err := c.run(ctx, call, input, o)
	if err != nil {
		return Chunks{}, err
	}
	audio.Damaged = audio.Damaged || damaged
	found := Chunks{Audio: audio}
	for i, a := range answers {
		part := Chunk{Print: a.print, Start: math.Round(float64(i)*o.Chunk*100) / 100, Duration: *a.Duration}
		if o.Clock {
			part.UnixTime = *a.Timestamp
			// A time outside of this run means that fpcalc ignored -ts.
			if at := time.UnixMilli(int64(part.UnixTime * 1000)); at.Before(began.Add(-time.Second)) || at.After(time.Now().Add(time.Second)) {
				return Chunks{}, errors.New("fpcalc gave a time outside of the run")
			}
		} else {
			part.Start = *a.Timestamp
		}
		found.Parts = append(found.Parts, part)
	}
	return found, nil
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
