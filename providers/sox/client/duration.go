package client

import (
	"math"
	"strconv"
	"strings"
)

// tooLong names the effect after which the audio would last more than a day, or gives an empty text.
// sox writes such a result until the disk is full. The estimate reads only the effects that can make the audio much longer.
func tooLong(chain []effect, rate, seconds float64) string {
	for _, e := range chain {
		values := e.words[1:]
		switch e.words[0] {
		case "repeat":
			seconds *= factor(values, 1) + 1
		case "pad":
			for _, v := range values {
				length, _, _ := strings.Cut(v, "@")
				seconds += span(length, rate)
			}
		case "delay":
			longest := 0.0
			for _, v := range values {
				longest = max(longest, span(v, rate))
			}
			seconds += longest
		case "speed", "tempo":
			seconds /= factor(values, 1)
		case "stretch":
			seconds *= factor(values, 1)
		case "echo", "echos":
			for _, v := range values {
				seconds += span(v, rate) / 1000
			}
		}
		if !(seconds <= maxSeconds) {
			return e.words[0]
		}
	}
	return ""
}

// factor reads the first number. The letter c means a pitch in cents.
func factor(values []string, other float64) float64 {
	for _, v := range values {
		text, cents := strings.CutSuffix(v, "c")
		if n, err := strconv.ParseFloat(text, 64); err == nil {
			if cents {
				n = math.Pow(2, n/1200)
			}
			return n
		}
	}
	return other
}

// span reads a length in the forms of sox, such as 90, 1:30, 00:01:30.5, and 4410s for samples. Another text gives 0.
func span(text string, rate float64) float64 {
	text = strings.TrimLeft(text, "=+")
	if samples, ok := strings.CutSuffix(text, "s"); ok {
		n, _ := strconv.ParseFloat(samples, 64)
		return n / rate
	}
	total := 0.0
	for part := range strings.SplitSeq(text, ":") {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0
		}
		total = total*60 + n
	}
	return total
}
