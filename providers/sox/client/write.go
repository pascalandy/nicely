package client

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Request describes one call. Confirm asks before it replaces a file, and is nil without a terminal.
type Request struct {
	Verb, Output  string
	Inputs        []string
	Flags         map[string]string
	Lists         map[string][]string
	DryRun, Force bool
	Confirm       func(path string) error
}

func (r Request) on(name string) bool { return r.Flags[name] == "true" }

// Result holds the files in the order of the call. Published counts those that reached their path.
type Result struct {
	Files     []File
	Published int
	Clipped   int64
	Warnings  []string
	// SameAudio means that the only output decodes to the exact samples of the only input.
	SameAudio, CommentsKept bool
	// Facts describes a result without audio, such as a picture.
	Facts map[string]any
}

// task is one processing chain: its options, its inputs, its effects, and its output.
type task struct {
	globals []string
	inputs  []source
	// feed replaces the inputs, for a generated sound or a device.
	feed    []string
	read    []string
	effects []effect
	// after holds words that the client adds after the effects of the caller.
	after []string
	// tail does the same, from the length of the input.
	tail   func([]loaded) []string
	out    format
	layout layout
	outArg []string
	// comments is the text that the caller gives to the output.
	comments *string
	// match checks the inputs together, and gives the length of the result in seconds, or -1.
	match func([]loaded) (float64, error)
	// make replaces the run for a result without audio.
	make func(*session, []loaded, *File) (map[string]any, error)
	// parts means several outputs, named after the pattern.
	parts bool
	// live means that a dry run cannot do the work.
	live string
}

// Write makes every file privately, checks each one, then publishes them. A dry run stops before the publication.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	plan, ok := plans[r.Verb]
	if !ok {
		return Result{}, errors.New("unknown verb")
	}
	t, err := plan(r)
	if err != nil {
		return Result{}, err
	}
	for _, in := range t.inputs {
		t.read = append(t.read, in.path)
	}
	t.read = append(t.read, files(t.effects)...)
	for _, path := range t.read {
		if err := checkInput(path); err != nil {
			return Result{}, err
		}
	}
	res := Result{Files: []File{{Path: r.Output}}, Warnings: []string{}}
	if !t.parts {
		if err := (*session)(nil).reserve(r, t.read, res.Files); err != nil {
			return Result{}, err
		}
	}
	var before map[string]fs.FileInfo
	if t.parts {
		before = parts(r.Output)
	}
	s, done, err := c.open(ctx, call)
	if err != nil {
		return Result{}, err
	}
	defer done()
	s.before = before
	if t.live != "" && r.DryRun {
		return res, nil
	}
	if err := s.produce(r, t, &res); err != nil {
		return Result{}, err
	}
	if r.DryRun {
		return res, nil
	}
	for i := range res.Files {
		if err := res.Files[i].publish(); err != nil {
			return res, err
		}
		res.Published++
		if old := res.Files[i].was; platform.HasLinks(old) {
			for j := i + 1; j < len(res.Files); j++ {
				next := &res.Files[j]
				next.was = platform.AfterReplace(next.Path, next.was, old)
			}
		}
	}
	return res, nil
}

func (s *session) loadAll(t task, res *Result) ([]loaded, error) {
	list := make([]loaded, len(t.inputs))
	for i, in := range t.inputs {
		var err error
		if list[i], err = s.load(in); err != nil {
			return nil, err
		}
		res.Warnings = append(res.Warnings, list[i].warnings...)
	}
	return list, nil
}

func (s *session) produce(r Request, t task, res *Result) error {
	list, err := s.loadAll(t, res)
	if err != nil {
		return err
	}
	if len(list) > 0 {
		if name := tooLong(t.effects, list[0].Rate, t.layout.rate, float64(list[0].Samples)/list[0].Rate); name != "" {
			return &EffectError{name + tooLongText}
		}
	}
	want := -1.0
	if t.match != nil {
		if want, err = t.match(list); err != nil {
			return err
		}
	}
	f := &res.Files[0]
	if t.make != nil {
		f.private = s.path(".out")
		if res.Facts, err = t.make(s, list, f); err != nil {
			return err
		}
		info, err := os.Stat(f.private)
		if err != nil || info.Size() == 0 {
			return errors.Join(drift("no file"), err)
		}
		f.Bytes = info.Size()
		return nil
	}
	if t.parts {
		return s.makeParts(r, t, list, want, res)
	}
	f.private = s.path("." + t.out.name)
	rep, err := s.render(t, list, f.private, res)
	if err != nil {
		return err
	}
	if err := s.finish(t, rep, f); err != nil {
		return err
	}
	if want >= 0 && !t.sameLength(want, float64(f.Samples)/f.Rate, f.Sound, 1) {
		return drift(fmt.Sprintf("%g s instead of %g s", f.Seconds(), want))
	}
	res.SameAudio = len(list) == 1 && f.fingerprint == list[0].fingerprint && f.Rate == list[0].Rate && f.Channels == list[0].Channels
	expected := ""
	if len(list) > 0 {
		expected = list[0].commentText
	}
	if t.comments != nil {
		expected = *t.comments
	}
	res.CommentsKept = expected == "" || sameComments(expected, f.commentText)
	if t.comments != nil && !res.CommentsKept {
		return invalid("comment", "the %s file cannot hold these comments", t.out.name)
	}
	return nil
}

// exact tells whether an encoding keeps each sample. ADPCM and GSM work in blocks, also inside a WAV file.
func exact(encoding string) bool {
	return !strings.Contains(encoding, "ADPCM") && slices.ContainsFunc([]string{"PCM", "-law", "FLAC", "WavPack"}, func(name string) bool { return strings.Contains(encoding, name) })
}

// sameLength compares the length of the result with the expected one. Types that work in blocks fill the last one, and an MP3 file starts with a silent one.
func (t task) sameLength(want, got float64, first Sound, files int) bool {
	const block, rounding = 0.25, 0.002
	each := float64(files)
	if t.out.counted && exact(first.Encoding) {
		return math.Abs(want-got)*first.Rate <= each+want*first.Rate*rounding
	}
	return math.Abs(want-got) <= each*block+want*rounding
}

// render runs the chain into one private file, or into the parts of a pattern.
func (s *session) render(t task, list []loaded, private string, res *Result) (report, error) {
	args := append([]string{"-V3"}, t.globals...)
	s.names = append(s.names, private, "the output")
	for _, in := range list {
		args = append(args, in.args(in.name)...)
	}
	args = append(args, t.feed...)
	args = append(append(args, t.layout.args()...), t.outArg...)
	if t.comments == nil && len(list) > 0 && t.out.tags() {
		// sox writes the bytes of a comment as Latin-1 letters.
		if text, ok := latin1(list[0].commentText); ok && text != "" {
			args = append(args, "--comment", text)
		}
	}
	effects, err := s.chain(t.effects)
	if err != nil {
		return report{}, err
	}
	args = append(append(append(args, "-t", t.out.name, private), effects...), t.after...)
	if t.tail != nil {
		args = append(args, t.tail(list)...)
	}
	rep, err := s.sox(args...)
	if err != nil {
		return report{}, err
	}
	if t.live != "" && (rep.exit != 0 || len(rep.fails) > 0) {
		detail := "sox stopped"
		if len(rep.fails) > 0 {
			detail = rep.fails[0].text
		}
		return report{}, &DeviceError{t.live, detail}
	}
	if t.parts {
		// The last part ends with the audio, before its full length.
		rep.warns = slices.DeleteFunc(rep.warns, func(m message) bool {
			return slices.ContainsFunc(missed, func(text string) bool { return strings.Contains(m.text, text) })
		})
	}
	if t.tail != nil {
		// The chain ends before the added silence does.
		rep.warns = slices.DeleteFunc(rep.warns, func(m message) bool { return m.source == "pad" })
	}
	if err := mapRun(rep); err != nil {
		return report{}, err
	}
	if text := t.layout.refused(rep); text != "" {
		return report{}, invalid("encoding", "%s", text)
	}
	res.Clipped = rep.clipped
	for _, text := range rep.warnings() {
		if !slices.Contains(res.Warnings, text) {
			res.Warnings = append(res.Warnings, text)
		}
	}
	return rep, nil
}

// finish decodes the private file, and compares it with the request.
func (s *session) finish(t task, rep report, f *File) error {
	in := source{path: f.Path, format: t.out}
	if t.out.bare {
		in.layout = t.layout
	}
	got, _, err := s.decode(in, f.private)
	var bad *AudioError
	if errors.As(err, &bad) {
		if bad.empty {
			return &NoAudioError{}
		}
		return drift("the file does not decode: " + bad.Detail)
	}
	if err != nil {
		return err
	}
	if got.Samples == 0 {
		return &NoAudioError{}
	}
	if rep.rate == 0 {
		return drift("no description of the output")
	}
	const rounding = 0.002
	if math.Abs(got.Rate-rep.rate) > rep.rate*rounding || got.Channels != rep.channels {
		return invalid("encoding", "the %s type cannot hold %g Hz and %d channels", t.out.name, rep.rate, rep.channels)
	}
	l := t.layout
	if l.rate > 0 && math.Abs(got.Rate-l.rate) > max(1, l.rate/1000) || l.channels > 0 && got.Channels != l.channels || l.bits > 0 && got.Bits > 0 && got.Bits != l.bits {
		return invalid("encoding", "the %s file got %g Hz, %d channels, and %d bits", t.out.name, got.Rate, got.Channels, got.Bits)
	}
	f.Sound, f.Bytes = got, got.Bytes
	return nil
}

// latin1 gives the text as Latin-1 bytes. ok is false when a letter has no such byte.
func latin1(text string) (string, bool) {
	raw := make([]byte, 0, len(text))
	for _, r := range text {
		if r > 0xff {
			return "", false
		}
		raw = append(raw, byte(r))
	}
	return string(raw), true
}
