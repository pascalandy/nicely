package client

import (
	"os"
	"strconv"
	"strings"
)

// plotStarts holds the first text of each kind of script, in sources/sox-plot-runs.txt.
var plotStarts = map[string]string{"gnuplot": "# gnuplot file", "octave": "% GNU Octave file", "data": "# "}

// plot saves the response of one filter as a script. sox stops before it reads the audio, and exits 2 for a success.
func plot(r Request) (task, error) {
	t := task{}
	program := r.Flags["program"]
	if program == "" {
		program = "gnuplot"
	}
	start, known := plotStarts[program]
	if !known {
		return t, invalid("plot", "unknown --program")
	}
	l, err := parseLayout(map[string]string{"rate": r.Flags["rate"]}, "")
	if err != nil {
		return t, err
	}
	if l.rate == 0 {
		l.rate = 44_100
	}
	if t.effects, err = parseEffects([]string{r.Flags["effect"]}); err != nil {
		return t, err
	}
	const silent = 0.1
	if name := tooLong(t.effects, l.rate, 0, silent); name != "" {
		return t, &EffectError{name + tooLongText}
	}
	t.make = func(s *session, _ []loaded, f *File) (map[string]any, error) {
		effects, err := s.chain(t.effects)
		if err != nil {
			return nil, err
		}
		// An effect without a plot runs on, so the silent input has an end.
		silence := s.path(".wav")
		if err := s.quiet(append(l.args(), "-n", silence, "trim", "0", strconv.FormatFloat(silent, 'f', -1, 64))...); err != nil {
			return nil, err
		}
		const limit, plotted = 16_000_000, 2
		ended, rep, err := s.capture(limit, append([]string{"--plot", program, silence, "-n"}, effects...)...)
		if err != nil {
			return nil, err
		}
		text := string(ended.Stdout)
		if len(rep.fails) > 0 {
			return nil, mapRun(rep)
		}
		if text == "" && rep.exit == 0 {
			return nil, &EffectError{t.effects[0].words[0] + ": sox has no " + program + " plot of this effect"}
		}
		if rep.exit != plotted || !strings.HasPrefix(text, start) {
			return nil, drift("plot")
		}
		return map[string]any{"rate": l.rate, "lines": strings.Count(text, "\n")}, os.WriteFile(f.private, []byte(text), 0o600)
	}
	return t, nil
}
