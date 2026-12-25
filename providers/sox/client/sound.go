package client

import (
	"runtime"
	"slices"
	"strconv"
	"strings"
)

const maxSeconds = 86_400

var waves = strings.Fields("sine square triangle sawtooth trapezium exp whitenoise noise tpdfnoise pinknoise brownnoise pluck")

func generate(r Request) (task, error) {
	t := task{}
	length := r.Flags["length"]
	if !number(0.0001, maxSeconds)(length) {
		return t, invalid("length", "--length is out of range")
	}
	tones := r.Lists["tone"]
	l, err := parseLayout(map[string]string{"rate": r.Flags["rate"], "channels": r.Flags["channels"]}, "")
	if err != nil {
		return t, err
	}
	if l.rate == 0 {
		l.rate = 48_000
	}
	t.after = []string{"trim", "0", length}
	if len(tones) > 0 {
		if l.channels > 0 {
			return t, invalid("channels", "each --tone makes one channel, so --channels is for silence only")
		}
		l.channels = len(tones)
		t.after = []string{"synth", length}
	}
	for _, text := range tones {
		words := strings.Fields(text)
		if len(words) == 0 || !slices.Contains(waves, words[0]) {
			return t, invalid("tone", "unknown wave in --tone %q", text)
		}
		for _, word := range words[1:] {
			if !plainValue.MatchString(word) || isEffect(word) || slices.Contains(waves, word) || word == ":" || strings.Trim(word, "abcdefghijklmnopqrstuvwxyz") == "" {
				return t, invalid("tone", "the value %q of --tone is not allowed", word)
			}
		}
		t.after = append(t.after, words...)
	}
	l.channels = max(l.channels, 1)
	t.feed = append(l.args(), "-n")
	seconds, _ := strconv.ParseFloat(length, 64)
	t.match = func([]loaded) (float64, error) { return seconds, nil }
	return t, r.output(&t)
}

// device gives the driver of the machine. The pulseaudio and sndio drivers contact a server, so the client never picks them.
func (r Request) device() (driver, name string, err error) {
	name = r.Flags["device"]
	if name == "" {
		name = "default"
	}
	if !plainValue.MatchString(name) || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "|") || strings.Contains(name, "://") {
		return "", "", invalid("device-name", "--device is no name of a device")
	}
	if runtime.GOOS == "darwin" {
		return "coreaudio", name, nil
	}
	return "alsa", name, nil
}

func record(r Request) (task, error) {
	t := task{}
	seconds := r.Flags["seconds"]
	if !number(0.01, maxSeconds)(seconds) {
		return t, invalid("length", "--seconds is out of range")
	}
	driver, name, err := r.device()
	if err != nil {
		return t, err
	}
	l, err := parseLayout(map[string]string{"rate": r.Flags["rate"], "channels": r.Flags["channels"]}, "")
	if err != nil {
		return t, err
	}
	t.live = name
	t.feed = append(l.args(), "-q", "-t", driver, name)
	t.after = []string{"trim", "0", seconds}
	return t, r.output(&t)
}

func noiseReduce(r Request) (task, error) {
	t := task{}
	amount := r.Flags["amount"]
	if amount == "" {
		amount = "0.5"
	}
	if !number(0, 1)(amount) {
		return t, invalid("amount", "--amount is out of range")
	}
	if err := r.sources(&t); err != nil {
		return t, err
	}
	// The profile is a file of the chain, like the points of a filter.
	// noisered fades the first window in, and drops the last one. So silence surrounds the audio, and comes off again.
	const window = 2048
	t.effects = []effect{{words: []string{"pad", strconv.Itoa(window) + "s", strconv.Itoa(2*window) + "s"}}, {words: []string{"noisered", r.Flags["profile"], amount}, file: 1}}
	t.match = keepLength
	t.tail = func(list []loaded) []string {
		return []string{"trim", strconv.Itoa(window) + "s", strconv.FormatInt(list[0].Samples, 10) + "s"}
	}
	return t, r.output(&t)
}
