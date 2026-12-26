package client

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

const cents, tooLongText = "c", ": the result would last longer than a day"

// tooLong names the effect after which the audio would last more than a day, or gives an empty text.
// sox writes such a result until the disk is full. The estimate reads only the effects that change the length or the rate.
// out is the rate of the result, or 0. A trim right after the effect can end the audio in time.
func tooLong(chain []effect, rate, out, seconds float64) string {
	for i, e := range chain {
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
		case "trim":
			seconds = trimmed(values, rate, seconds)
		case "rate":
			rate = resampled(values, rate, out)
		case "upsample":
			rate *= factor(values, 2)
		case "downsample":
			rate /= factor(values, 2)
		case "speed":
			n := factor(values, 1)
			seconds, rate = seconds/n, rate*n
		case "tempo":
			seconds /= factor(values, 1)
		case "stretch":
			seconds *= factor(values, 1)
		case "echo", "echos":
			for _, v := range values {
				n, _, _ := leading(v)
				seconds += max(n, 0) / 1000
			}
		}
		if !(seconds <= maxSeconds) && (i+1 == len(chain) || chain[i+1].words[0] != "trim") {
			return e.words[0]
		}
	}
	return ""
}

var leadingNumber = regexp.MustCompile(`(?i)^[+-]?(?:0x[0-9a-f]+|(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?)`)

// leading reads the number at the start of a text, and gives the text after it. sox also accepts 0x10.
func leading(text string) (float64, string, bool) {
	found := leadingNumber.FindString(text)
	number := found
	if strings.Contains(strings.ToLower(found), "0x") {
		number += "p0"
	}
	n, _ := strconv.ParseFloat(number, 64)
	return n, text[len(found):], found != ""
}

// factor reads the first number. The letter c means a pitch in cents.
func factor(values []string, other float64) float64 {
	for _, v := range values {
		if n, rest, ok := leading(v); ok {
			if rest == cents {
				n = math.Pow(2, n/1200)
			}
			return n
		}
	}
	return other
}

// resampled reads the new rate of a rate effect, such as 8000 or 8k. Some options take the next word.
func resampled(values []string, rate, out float64) float64 {
	const valued = "-Q -i -c -B -A -p -b -d -R"
	if out > 0 {
		rate = out
	}
	for i, v := range values {
		n, rest, ok := leading(v)
		if !ok || n <= 0 || i > 0 && len(values[i-1]) == 2 && strings.Contains(valued, values[i-1]) {
			continue
		}
		if rest == "k" {
			n *= 1000
		}
		return n
	}
	return rate
}

// trimmed gives the position where a trim stops. Each second position is a stop.
func trimmed(values []string, rate, seconds float64) float64 {
	at := 0.0
	for _, v := range values {
		switch length := span(v, rate); v[0] {
		case '=':
			at = length
		case '-':
			at = seconds - length
		default:
			at += length
		}
	}
	if len(values)%2 == 1 {
		return seconds
	}
	return min(seconds, at)
}

var spanTerm = regexp.MustCompile(`(?i)([+-]?)((?:\d*:){0,2}(?:0x[0-9a-f]+|\d*\.?\d*(?:e\+?\d+s)?))([a-z]*)`)

// span reads a length in the forms of sox, such as 90, 90t, 1:30, 00:01:30.5, 4410s for samples, and sums such as 1:00-10s.
func span(text string, rate float64) float64 {
	total := 0.0
	for _, term := range spanTerm.FindAllStringSubmatch(strings.TrimLeft(text, "=+-"), -1) {
		number, samples := strings.CutSuffix(term[2]+term[3], "s")
		n, rest, _ := leading(number)
		if samples && rest == "" {
			n /= rate
		} else {
			n = 0
			for part := range strings.SplitSeq(term[2], ":") {
				value, _, _ := leading(part)
				n = n*60 + value
			}
		}
		if term[1] == "-" {
			n = -n
		}
		total += n
	}
	return total
}
