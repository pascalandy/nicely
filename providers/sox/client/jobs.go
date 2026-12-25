package client

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
)

// plans gives the processing chain of each command that writes. It checks every value that sox does not check in time.
var plans = map[string]func(Request) (task, error){
	"convert": convert, "combine": combine, "effect": applyEffects, "split": splitParts, "generate": generate, "record": record,
	"noise profile": noiseProfile, "noise reduce": noiseReduce, "spectrogram": spectrogram, "spectrum": spectrum, "plot": plot,
}

func number(low, high float64) func(string) bool {
	return func(text string) bool {
		v, err := strconv.ParseFloat(text, 64)
		return err == nil && v >= low && v <= high
	}
}

func integer(low, high int) func(string) bool {
	return func(text string) bool {
		v, err := strconv.Atoi(text)
		return err == nil && v >= low && v <= high
	}
}

// input picks the type of one input. A file of bare samples needs the flags of convert.
func (r Request) input(path string) (source, error) {
	f, ok := pickFormat(path, "")
	if !ok {
		return source{}, invalid("input-format", "sox does not read the type of %s here", path)
	}
	if f.bare {
		return source{}, invalid("bare", "%s holds samples without their rate", path)
	}
	return source{path: path, format: f, lenient: r.on("allow-damaged")}, nil
}

func (r Request) sources(t *task) error {
	for _, path := range r.Inputs {
		in, err := r.input(path)
		if err != nil {
			return err
		}
		t.inputs = append(t.inputs, in)
	}
	return nil
}

// output picks the type of the result, and reads the flags that every command with an audio result has.
func (r Request) output(t *task) error {
	f, ok := pickFormat(r.Output, r.Flags["type"])
	if !ok || !f.write {
		return invalid("output-format", "sox does not write the type of %s here", r.Output)
	}
	t.out = f
	if t.layout.bits == 0 && r.Flags["bits"] != "" {
		l, err := parseLayout(map[string]string{"bits": r.Flags["bits"]}, "")
		if err != nil {
			return err
		}
		t.layout.bits = l.bits
	}
	fixed, asked := f.fixed(), t.layout
	if fixed.channels > 0 && asked.channels > 0 && fixed.channels != asked.channels || fixed.rate > 0 && asked.rate > 0 && fixed.rate != asked.rate {
		return invalid("encoding", "the %s type has its own rate and number of channels", f.name)
	}
	t.layout.channels, t.layout.rate = max(asked.channels, fixed.channels), max(asked.rate, fixed.rate)
	if f.bare && t.layout.rate == 0 {
		return invalid("bare-output", "%s would hold samples without their rate", r.Output)
	}
	if text := r.Flags["compression"]; text != "" {
		if !number(-1000, 1000)(text) {
			return invalid("encoding", "--compression is out of range")
		}
		t.outArg = append(t.outArg, "-C", text)
	}
	return nil
}

// keepLength expects a result as long as the first input.
func keepLength(list []loaded) (float64, error) { return float64(list[0].Samples) / list[0].Rate, nil }

func convert(r Request) (task, error) {
	t := task{}
	f, ok := pickFormat(r.Inputs[0], r.Flags["input-type"])
	if !ok {
		return t, invalid("input-format", "sox does not read the type of %s here", r.Inputs[0])
	}
	in := source{path: r.Inputs[0], format: f, lenient: r.on("allow-damaged"), ignoreLength: r.on("ignore-length")}
	var err error
	if in.layout, err = parseLayout(r.Flags, "input-"); err != nil {
		return t, err
	}
	if f.bare && in.layout.rate == 0 {
		return t, invalid("bare", "%s holds samples without their rate", in.path)
	}
	if f.name == "raw" && (in.layout.bits == 0 || in.layout.encoding == "") {
		return t, invalid("bare", "%s holds samples without their encoding", in.path)
	}
	if !f.bare && in.layout != (layout{}) {
		return t, invalid("bare-only", "the header of %s gives its rate and encoding", in.path)
	}
	if f.bare {
		in.layout.channels = max(in.layout.channels, 1)
		if err := f.checkOrder(in.layout, false); err != nil {
			return t, err
		}
	}
	if text := r.Flags["volume"]; text != "" {
		if !number(-1000, 1000)(text) {
			return t, invalid("volume", "--volume is out of range")
		}
		in.before = []string{"-v", text}
	}
	t.inputs = []source{in}
	t.match = keepLength
	if t.layout, err = parseLayout(r.Flags, ""); err != nil {
		return t, err
	}
	if f, _ := pickFormat(r.Output, r.Flags["type"]); f.bare && t.layout.rate == 0 {
		// Samples without a header keep the rate and the channels of the input, so the answer must name them.
		return t, invalid("bare-output", "%s would hold samples without their rate", r.Output)
	}
	if err := r.output(&t); err != nil {
		return t, err
	}
	if t.out.bare && t.layout.channels == 0 {
		return t, invalid("bare-output", "%s would hold samples without their number of channels", r.Output)
	}
	if t.out.name == "raw" && (t.layout.bits == 0 || t.layout.encoding == "") {
		return t, invalid("bare-output", "%s would hold samples without their encoding", r.Output)
	}
	if err := errors.Join(t.out.checkOrder(t.layout, true), r.levels(&t)); err != nil {
		return t, err
	}
	return t, r.comment(&t)
}

// levels reads the global options that change the level or the rounding of the samples.
func (r Request) levels(t *task) error {
	if r.on("no-dither") {
		t.globals = append(t.globals, "-D")
	}
	if r.on("guard") {
		t.globals = append(t.globals, "-G")
	}
	if text := r.Flags["norm"]; text != "" {
		if !number(-200, 0)(text) {
			return invalid("norm", "--norm is out of range")
		}
		t.globals = append(t.globals, "--norm="+text)
	}
	if text := r.Flags["replay-gain"]; text != "" {
		if text != "track" && text != "album" {
			return invalid("norm", "--replay-gain is unknown")
		}
		t.globals = append(t.globals, "--replay-gain", text)
	}
	return nil
}

// comment reads the texts for the output. Several texts stand on lines of their own.
func (r Request) comment(t *task) error {
	texts := r.Lists["comment"]
	if len(texts) == 0 {
		return nil
	}
	text := strings.Join(texts, "\n")
	if strings.ContainsRune(text, 0) {
		return invalid("comment", "a comment holds a zero byte")
	}
	t.comments = &text
	if t.out.tags() {
		raw, ok := latin1(text)
		if !ok {
			return invalid("comment", "an MP3 comment of sox holds Latin-1 letters only")
		}
		text = raw
	}
	t.outArg = append(t.outArg, "--comment", text)
	written := strings.Join(texts, "\n")
	t.comments = &written
	return nil
}

func combine(r Request) (task, error) {
	mode := r.Flags["mode"]
	if mode == "" {
		mode = "concatenate"
	}
	t := task{globals: []string{"--combine", mode}}
	if !slices.Contains([]string{"concatenate", "sequence", "mix", "mix-power", "merge", "multiply"}, mode) {
		return t, invalid("mode", "unknown --mode")
	}
	if len(r.Inputs) < 2 {
		return t, invalid("several", "one input cannot be combined")
	}
	if err := r.sources(&t); err != nil {
		return t, err
	}
	volumes := r.Lists["volume"]
	if len(volumes) > 0 && len(volumes) != len(r.Inputs) {
		return t, invalid("volumes", "%d volumes for %d inputs", len(volumes), len(r.Inputs))
	}
	for i, text := range volumes {
		if !number(-1000, 1000)(text) {
			return t, invalid("volume", "--volume is out of range")
		}
		t.inputs[i].before = []string{"-v", text}
	}
	joined := mode == "concatenate" || mode == "sequence"
	t.match = func(list []loaded) (float64, error) {
		total, longest := int64(0), int64(0)
		for _, in := range list {
			if math.Abs(in.Rate-list[0].Rate) > 0 {
				return 0, &MismatchError{in.path, "the sample rates differ"}
			}
			if joined && in.Channels != list[0].Channels {
				return 0, &MismatchError{in.path, "the numbers of channels differ"}
			}
			total += in.Samples
			longest = max(longest, in.Samples)
		}
		if joined {
			return float64(total) / list[0].Rate, nil
		}
		return float64(longest) / list[0].Rate, nil
	}
	if err := r.output(&t); err != nil {
		return t, err
	}
	return t, nil
}

func applyEffects(r Request) (task, error) {
	t := task{}
	var err error
	if t.effects, err = parseEffects(r.Lists["effect"]); err != nil {
		return t, err
	}
	// downsample and dop make another rate, which sox keeps only when the output asks for it.
	if t.layout, err = parseLayout(map[string]string{"rate": r.Flags["rate"]}, ""); err != nil {
		return t, err
	}
	if err := r.sources(&t); err != nil {
		return t, err
	}
	if err := r.output(&t); err != nil {
		return t, err
	}
	return t, r.levels(&t)
}
