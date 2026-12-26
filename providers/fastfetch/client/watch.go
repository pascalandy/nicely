package client

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/wrap"
)

// The limits of a watch.
const (
	MinInterval = 50
	MaxInterval = 60_000
	MaxFrames   = 100
	// MaxWatch bounds the frames multiplied by the interval.
	MaxWatch  = 10 * time.Minute
	watchStop = 30 * time.Second
)

// fastfetch 2.72.0 frames each report with these codes.
const (
	frameStart = "\x1b[H"
	frameEnd   = "\x1b[J"
)

// Watch repeats a text report, and returns count frames and the modules that found nothing. It takes only a logo that
// turns, because fastfetch draws any other logo in the first frame alone.
func (c Client) Watch(ctx context.Context, from Source, style Style, interval, count int) ([]string, []Fact, error) {
	if err := c.check(ctx); err != nil {
		return nil, nil, err
	}
	switch {
	case style.Logo.Type == "" && style.Logo.Source != "":
		style.Logo.Type = logoSpin
	case style.Logo.Type == "":
		style.Logo.Type = logoNone
	case style.Logo.Type != logoSpin && style.Logo.Type != logoNone:
		return nil, nil, Usage("watch_logo", style.Logo.Type)
	}
	s, err := newScratch()
	if err != nil {
		return nil, nil, err
	}
	defer s.remove()
	what, err := c.quiet(ctx, s, from)
	if err != nil {
		return nil, nil, err
	}
	args, _, err := c.logoArgs(ctx, s, style.Logo)
	if err != nil {
		return nil, nil, err
	}
	missing, drawn, err := c.missing(ctx, what)
	if err != nil {
		return nil, nil, err
	}
	args = append(append([]string{"--config", what.config}, args...), what.args...)
	args = append(args, "--dynamic-interval", strconv.Itoa(interval), "--pipe", strconv.FormatBool(!style.Color))

	work, stop := context.WithCancel(ctx)
	defer stop()
	frames := &frameWriter{count: count, enough: stop}
	program := c.program(args...)
	program.Stdout = frames
	program.Timeout = time.Duration(interval*count)*time.Millisecond + watchStop
	ended, problem := wrap.Exec(work, c.Call, program)
	switch {
	case ctx.Err() != nil && problem != nil:
		return nil, nil, &WrapOutcomeError{Outcome: *problem}
	case frames.done:
		kept, err := frames.split(style.Color)
		if err == nil {
			err = blank(drawn, strings.Join(kept, ""))
		}
		if err != nil {
			return nil, nil, err
		}
		return kept, missing, nil
	case problem != nil && work.Err() == nil:
		return nil, nil, &WrapOutcomeError{Outcome: *problem}
	case problem == nil && ended.Exit != 0:
		return nil, nil, mapStderr(ended.Stderr)
	}
	return nil, nil, runtimeError()
}

// frameWriter keeps the output until it holds enough frames, then ends the run,
// because fastfetch never ends a watch.
type frameWriter struct {
	count  int
	enough func()
	kept   bytes.Buffer
	done   bool
}

func (w *frameWriter) Write(p []byte) (int, error) {
	if w.done || w.kept.Len() > outputLimit {
		w.enough()
		return len(p), nil
	}
	w.kept.Write(p)
	if bytes.Count(w.kept.Bytes(), []byte(frameEnd)) >= w.count {
		w.done = true
		w.enough()
	}
	return len(p), nil
}

func (w *frameWriter) split(color bool) ([]string, error) {
	frames := make([]string, 0, w.count)
	rest := w.kept.String()
	for range w.count {
		body, after, _ := strings.Cut(rest, frameEnd)
		_, body, found := strings.Cut(body, frameStart)
		if !found {
			return nil, runtimeError()
		}
		if !color {
			body = string(plain([]byte(body)))
		}
		frames, rest = append(frames, body), after
	}
	return frames, nil
}
