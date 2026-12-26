// Package client runs fpcalc through sdk/wrap, and refuses the audio that fpcalc reads in part with exit 0.
package client

import (
	"context"
	"errors"
	"math"
	"strconv"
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
	// Duration is what the file states, or what fpcalc read of a whole file that states nothing. It is 0 for unknown.
	Duration float64
	// Checked means that the file states its length, so that a lost part shows.
	Checked bool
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
	damaged, err := mapExit(input, ended, o.AllowDamaged)
	if err != nil {
		return nil, false, err
	}
	answers, ok := parse(ended.Stdout, o)
	if !ok {
		return nil, false, &WrapError{ended.Malformed()}
	}
	return answers, damaged, nil
}

// survey reads the audio with algorithm 2, whose number of items gives the length of the audio.
// fpcalc exits 0 for many cut files, and prints the duration that their header states.
// The fingerprint is empty when the caller needs another run.
func (c Client) survey(ctx context.Context, call provider.Call, input string, o Options) (Audio, Print, error) {
	kind, broken := unstated, false
	if o.Format == "" {
		var err error
		if kind, broken, err = readLength(input); err != nil {
			return Audio{}, Print{}, err
		}
	}
	if broken && !o.AllowDamaged {
		return Audio{}, Print{}, &DamagedError{input}
	}
	plain := o.plain()
	if kind == guessed {
		plain.Length = 0
	}
	answers, damaged, err := c.run(ctx, call, input, plain)
	var short *TooShortError
	if errors.As(err, &short) && o.Algorithm == shortestAlgorithm {
		return c.shortSurvey(ctx, call, input, o, kind, broken)
	}
	if err != nil {
		return Audio{}, Print{}, err
	}
	found := answers[0].print
	a := Audio{Duration: *answers[0].Duration, Analyzed: seconds(found.Items), Damaged: damaged || broken}
	a.Checked = kind == stated && a.Duration > 0
	// A chain of Ogg streams holds more than the duration that FFmpeg gives.
	unknown := kind == guessed || a.Duration == 0 || kind == unstated && a.Analyzed-o.within(a.Duration) > tolerance
	if unknown && plain.Length > 0 {
		plain.Length = 0
		if answers, damaged, err = c.run(ctx, call, input, plain); err != nil {
			return Audio{}, Print{}, err
		}
		a.Damaged = a.Damaged || damaged
	}
	if unknown {
		// The whole file was read, so its own length is known.
		// The middle between this number of items and the next is closest.
		items := answers[0].print.Items
		a.Duration = math.Round((seconds(items)+seconds(items+1))*5) / 10
		a.Analyzed = o.within(a.Duration)
		if kind == guessed && a.Duration > a.Analyzed {
			// This fingerprint covers more than the caller wants.
			found = Print{}
		}
		return a, found, nil
	}
	return a, found, a.compare(input, o, a.Analyzed)
}

// shortSurvey reads audio that is too short for algorithm 2. Its length is then below that of the first item.
func (c Client) shortSurvey(ctx context.Context, call provider.Call, input string, o Options, kind length, broken bool) (Audio, Print, error) {
	plain := o.plain()
	plain.Algorithm = shortestAlgorithm
	answers, damaged, err := c.run(ctx, call, input, plain)
	if err != nil {
		return Audio{}, Print{}, err
	}
	a := Audio{Damaged: damaged || broken}
	if kind == guessed {
		return a, Print{}, nil
	}
	a.Duration = *answers[0].Duration
	a.Checked = kind == stated && a.Duration > 0
	return a, Print{}, a.compare(input, o, seconds(1))
}

// compare refuses or marks a file whose audio is shorter or longer than it states, by more than the tolerance.
func (a *Audio) compare(input string, o Options, read float64) error {
	if a.Duration == 0 || math.Abs(o.within(a.Duration)-read) <= tolerance {
		return nil
	}
	if !o.AllowDamaged {
		return &DamagedError{input}
	}
	a.Damaged = true
	return nil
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
	if o == o.plain() && found.Items > 0 {
		return Whole{audio, found}, nil
	}
	answers, damaged, err := c.run(ctx, call, input, o)
	if err != nil {
		return Whole{}, err
	}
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
