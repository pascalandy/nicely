package client

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The names come from sources/sox-help.txt. An effect of the second list has a command of its own.
const (
	chainEffects = "allpass band bandpass bandreject bass bend biquad centercut channels chorus compand contrast dcshift deemph delay dither dolbyb dop downsample earwax echo echos equalizer fade fir firfit flanger gain highpass hilbert ladspa loudness lowpass mcompand norm oops overdrive pad phaser pitch rate remix repeat reverb reverse riaa saturation sdm silence sinc softvol speed speexdsp splice stretch swap synth tempo treble tremolo trim upsample vad vol"
	ownEffects   = "noiseprof noisered spectrogram stat stats"
	maxEffects   = 50
)

func isChainEffect(name string) bool { return slices.Contains(strings.Fields(chainEffects), name) }

func isEffect(name string) bool {
	return isChainEffect(name) || slices.Contains(strings.Fields(ownEffects), name)
}

// effect is one effect of the chain. File is the place of a value that names a file, or 0.
type effect struct {
	words []string
	file  int
}

// plainValue holds what the values of effects need, and no quote, control character, or shell sign.
var plainValue = regexp.MustCompile(`^[A-Za-z0-9.,:=+\-%@/|^*#~_ ]+$`)

// parseEffects reads one effect per text, such as "bass 6". It checks the names and the files, and sox checks the values.
func parseEffects(texts []string) ([]effect, error) {
	if len(texts) > maxEffects {
		return nil, &EffectError{"more than " + strconv.Itoa(maxEffects) + " effects"}
	}
	chain := make([]effect, len(texts))
	for i, text := range texts {
		words, ok := split(text)
		if !ok || len(words) == 0 {
			return nil, &EffectError{"an effect is empty, or a quote stays open"}
		}
		e := effect{words: words}
		name := words[0]
		if !isChainEffect(name) {
			return nil, &EffectError{"unknown effect " + name}
		}
		if err := e.findFile(); err != nil {
			return nil, err
		}
		for at, word := range words[1:] {
			if at+1 == e.file {
				continue
			}
			// sox would read such a value as the next effect, or as the end of the chain.
			if !plainValue.MatchString(word) || isEffect(word) || slices.Contains([]string{":", "newfile", "restart"}, word) {
				return nil, &EffectError{name + ": the value " + word + " is not allowed"}
			}
		}
		if endless(words) {
			return nil, &EffectError{name + ": the result would never end"}
		}
		chain[i] = e
	}
	return chain, nil
}

// findFile marks the value that sox reads as a file: the points of a filter, or a LADSPA plugin.
func (e *effect) findFile() error {
	name, values := e.words[0], e.words[1:]
	switch name {
	case "fir", "firfit":
		if len(values) == 0 || slices.Contains(values, "-") {
			return &EffectError{name + ": give the values or a file"}
		}
		if _, err := strconv.ParseFloat(values[0], 64); err != nil {
			if len(values) > 1 {
				return &EffectError{name + ": a file stands alone"}
			}
			e.file = 1
		}
	case "ladspa":
		at := slices.IndexFunc(values, func(v string) bool { return v != "-l" && v != "-r" })
		if at < 0 {
			return &EffectError{name + ": give the file of the plugin"}
		}
		e.file = at + 1
	}
	return nil
}

// endless finds the two effects that go on without an input.
func endless(words []string) bool {
	switch words[0] {
	case "repeat":
		return slices.Contains(words[1:], "-")
	case "synth":
		for _, word := range words[1:] {
			if n, err := strconv.ParseFloat(word, 64); err == nil {
				return n == 0
			}
			if !strings.HasPrefix(word, "-") {
				return false
			}
		}
	}
	return false
}

// split cuts a text at its spaces. Quotes keep a value whole.
func split(text string) (words []string, ok bool) {
	var word strings.Builder
	quote, inside := rune(0), false
	for _, r := range text {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote, inside = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if inside {
				words = append(words, word.String())
			}
			word.Reset()
			inside = false
		default:
			word.WriteRune(r)
			inside = true
		}
	}
	if inside {
		words = append(words, word.String())
	}
	return words, quote == 0
}

// files lists the files that the chain reads.
func files(chain []effect) []string {
	var list []string
	for _, e := range chain {
		if e.file > 0 {
			list = append(list, e.words[e.file])
		}
	}
	return list
}

// chain gives the words for sox, with a private name for each file.
func (s *session) chain(effects []effect) ([]string, error) {
	var args []string
	for _, e := range effects {
		words := slices.Clone(e.words)
		if e.file > 0 {
			suffix := ".txt"
			if words[0] == "ladspa" {
				suffix = ".so"
			}
			name, err := s.link(words[e.file], suffix)
			if err != nil {
				return nil, err
			}
			// sox looks for a plugin by its bare name in LADSPA_PATH.
			if words[0] == "ladspa" {
				name = strings.TrimPrefix(name, s.dir+"/")
			}
			words[e.file] = name
		}
		args = append(args, words...)
	}
	return args, nil
}
