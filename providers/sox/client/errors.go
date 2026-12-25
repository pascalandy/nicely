package client

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	CodeOutputConflict    contract.Code = "SOX_OUTPUT_CONFLICT"
	CodeAudioInvalid      contract.Code = "SOX_AUDIO_INVALID"
	CodeEffectInvalid     contract.Code = "SOX_EFFECT_INVALID"
	CodeInputMismatch     contract.Code = "SOX_INPUT_MISMATCH"
	CodeNoAudio           contract.Code = "SOX_NO_AUDIO"
	CodeDeviceUnavailable contract.Code = "SOX_DEVICE_UNAVAILABLE"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// AudioError reports an input that sox cannot decode whole.
type AudioError struct {
	Path, Detail string
	// empty means that sox read no sample at all.
	empty bool
}

func (e *AudioError) Error() string { return "bad audio: " + e.Path + ": " + e.Detail }

// EffectError reports an effect that the client or sox refused.
type EffectError struct{ Detail string }

func (e *EffectError) Error() string { return "effect: " + e.Detail }

// MismatchError reports inputs that cannot be combined.
type MismatchError struct{ Path, Detail string }

func (e *MismatchError) Error() string { return "inputs differ: " + e.Detail }

// NoAudioError reports a result without one sample.
type NoAudioError struct{}

func (e *NoAudioError) Error() string { return "the result holds no audio" }

// DeviceError reports an audio device that sox cannot open.
type DeviceError struct{ Name, Detail string }

func (e *DeviceError) Error() string { return "audio device: " + e.Detail }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// message is one line of sox, such as "sox WARN wav: premature EOF on input file".
type message struct{ source, text string }

// report holds the sorted messages of one run. sox can exit 0 after a failure that only its messages show.
type report struct {
	exit         int
	fails, warns []message
	clipped      int64
	// rate and channels are what sox says that it writes, or 0. An old type can store other values without a word.
	rate     float64
	channels int
}

var (
	messageLine = regexp.MustCompile(`^\S+ (FAIL|WARN) ([^\s:]+): (.*)$`)
	madeText    = regexp.MustCompile(`\nOutput File +: .*\nChannels +: (\d+)\nSample Rate +: (\S+)\n`)
	clippedText = regexp.MustCompile(`clipped (\d+) samples`)
)

// harmless holds the start of the message about the speed of a picture, in sources/sox-message-runs.txt.
var harmless = []string{"-y "}

func (s *session) report(ended wrap.Ended) report {
	r := report{exit: ended.Exit}
	if made := madeText.FindSubmatch(ended.Stderr); made != nil {
		r.channels, _ = strconv.Atoi(string(made[1]))
		r.rate, _ = strconv.ParseFloat(string(made[2]), 64)
	}
	for line := range strings.Lines(s.show(string(ended.Stderr))) {
		parts := messageLine.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if parts == nil {
			continue
		}
		m := message{parts[2], parts[3]}
		if parts[1] == "FAIL" {
			r.fails = append(r.fails, m)
			continue
		}
		// One effect after another counts the same samples again, so the largest number stands.
		if n := clippedText.FindStringSubmatch(m.text); n != nil {
			count, _ := strconv.ParseInt(n[1], 10, 64)
			r.clipped = max(r.clipped, count)
		}
		if !slices.ContainsFunc(harmless, func(start string) bool { return strings.HasPrefix(m.text, start) }) && !slices.Contains(r.warns, m) {
			r.warns = append(r.warns, m)
		}
	}
	return r
}

func (r report) warnings() []string {
	list := []string{}
	for _, m := range r.warns {
		list = append(list, m.source+": "+m.text)
	}
	return list
}

// find gives the first warning that holds one of the texts.
func (r report) find(texts ...string) string {
	for _, m := range r.warns {
		if slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(m.text, t) }) {
			return m.text
		}
	}
	return ""
}

// damage holds the warnings of an input that ends early or whose checksum is wrong. They stand in sources/sox-cut-runs.txt.
var damage = []string{"premature EOF", "file header gives the total number of samples", "short input file"}

// The next texts stand in sources/sox-message-runs.txt. noOutput starts the message about a file or a device that does not open.
const (
	noOutput      = "can't open output file"
	otherRate     = "can't encode at "
	otherChannels = " channels; setting to "
	otherEncoding = "can't encode"
)

// refused finds the warning that sox gives when it replaces what the caller asked for with another value.
func (l layout) refused(r report) string {
	switch {
	case l.rate > 0 && r.find(otherRate) != "":
		return r.find(otherRate)
	case l.channels > 0 && r.find(otherChannels) != "":
		return r.find(otherChannels)
	case l.bits > 0 || l.encoding != "":
		return r.find(otherEncoding)
	}
	return ""
}

// noDevice gives the reason when sox could not open or use the device, or an empty text.
func noDevice(r report) string {
	switch {
	case len(r.fails) > 0 && strings.HasPrefix(r.fails[0].text, noOutput):
		return r.fails[0].text
	case r.exit != 0 && len(r.fails) == 0:
		return "sox stopped"
	}
	return ""
}

// missed holds the warnings of a position after the end of the audio, in sources/sox-effect-runs.txt.
var missed = []string{"after expected end of audio", "not reached"}

// mapRun explains a failed run. The inputs were decoded before, so the cause is an effect, the output, or sox itself.
func mapRun(r report) error {
	if text := r.find(missed...); text != "" {
		return &EffectError{text}
	}
	if len(r.fails) == 0 {
		if r.exit != 0 {
			return fmt.Errorf("sox failed with exit %d", r.exit)
		}
		return nil
	}
	first := r.fails[0]
	switch {
	case isEffect(first.source):
		return &EffectError{first.source + ": " + first.text}
	case strings.HasPrefix(first.text, noOutput):
		return invalid("encoding", "%s", first.text)
	}
	return fmt.Errorf("sox failed: %s", first.text)
}
