package client

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Years that dateadd can hold. It counts in 1601 to 4095, and wraps around without a word.
// One year on each side covers the days that the estimate of span can miss.
const (
	firstYear = 1602
	lastYear  = 4094
	// With a zone, dateadd is right in the years of the time zone tables only, and drifts by an hour after them.
	firstZoned = 1971
	lastZoned  = 2036
)

// part is one number and its unit, such as -3 and mo.
type part struct {
	count int64
	unit  string
}

// Duration is a duration that dateadd reads as the caller means it.
type Duration []part

// clockUnits change only a value that has a time. dateadd drops them for a date, and exits 0.
var clockUnits = map[string]time.Duration{"h": time.Hour, "m": time.Minute, "s": time.Second, "rs": time.Second}

// unitLimits keep each number within a span that dateadd counts without an overflow.
var unitLimits = map[string]int64{
	"y": 2_500, "mo": 30_000, "w": 130_000, "d": 920_000, "b": 660_000,
	"h": 20_000_000, "m": 1_000_000_000, "s": 2_147_483_647, "rs": 2_147_483_647,
}

var durationPart = regexp.MustCompile(`^\s*([+-]?)([0-9]+)(mo|rs|[ywdbhms]?)`)

// ParseDuration reads numbers with units, such as 1mo-2d or "1mo 2d". A number without a unit counts days.
// A sign holds for the parts that follow it, as in dateadd.
func ParseDuration(text string, line int) (Duration, error) {
	rest, sign := strings.ToLower(strings.TrimRight(text, " \t")), "+"
	var found Duration
	for rest != "" {
		m := durationPart.FindStringSubmatch(rest)
		if m == nil {
			return nil, refuse(CodeInvalidDuration, text, line)
		}
		if m[1] != "" {
			sign = m[1]
		}
		unit := m[3]
		if unit == "" {
			unit = "d"
		}
		count, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil || count > unitLimits[unit] {
			return nil, refuse(CodeOutOfRange, text, line)
		}
		if sign == "-" {
			count = -count
		}
		found, rest = append(found, part{count, unit}), rest[len(m[0]):]
		// "1 d" is no number of days for dateadd, so a unit never follows a space.
		if rest != "" && !strings.ContainsAny(rest[:1], "+- \t0123456789") {
			return nil, refuse(CodeInvalidDuration, text, line)
		}
	}
	if len(found) == 0 {
		return nil, refuse(CodeInvalidDuration, text, line)
	}
	return found, nil
}

// backStep is the most business days that dateadd subtracts right in one part.
// From 276 on, its date is one to four days wrong, with exit 0.
const backStep = 250

// words gives each part its own sign and unit.
func (d Duration) words() []string {
	words := []string{}
	for _, p := range d {
		for ; p.unit == "b" && p.count < -backStep; p.count += backStep {
			words = append(words, "-"+strconv.Itoa(backStep)+"b")
		}
		sign := "+"
		if p.count < 0 {
			sign = ""
		}
		words = append(words, sign+strconv.FormatInt(p.count, 10)+p.unit)
	}
	return words
}

// needs tells whether a part changes the clock, and whether one changes the calendar.
func (d Duration) needs() (clock, calendar bool) {
	for _, p := range d {
		if p.count == 0 {
			continue
		}
		if _, ok := clockUnits[p.unit]; ok {
			clock = true
		} else {
			calendar = true
		}
	}
	return clock, calendar
}

// span reports whether each step of the sum stays in the years that dateadd holds.
func (d Duration) span(at time.Time, zoned bool) bool {
	first, last := firstYear, lastYear
	if zoned {
		first, last = firstZoned, lastZoned
	}
	inside := func() bool { return at.Year() >= first && at.Year() <= last }
	for _, p := range d {
		if !inside() {
			return false
		}
		n := int(p.count)
		switch p.unit {
		case "y":
			at = at.AddDate(n, 0, 0)
		case "mo":
			at = at.AddDate(0, n, 0)
		case "w":
			at = at.AddDate(0, 0, 7*n)
		case "d":
			at = at.AddDate(0, 0, n)
		case "b":
			at = at.AddDate(0, 0, n*7/5)
		default:
			at = at.AddDate(0, 0, int(p.count*int64(clockUnits[p.unit]/time.Second)/86_400))
		}
	}
	return inside()
}
