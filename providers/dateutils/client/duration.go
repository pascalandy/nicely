package client

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Years that dateadd can hold. It counts in 1601 to 4095, and wraps around without a word.
// Keep a year of headroom on each side of the supported range.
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

// backStep keeps each subtraction below the observed dateadd error threshold.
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

// checkSpan checks every intermediate date, including steps that later cancel out.
func (s *session) checkSpan(v *value, d Duration, subject string, line int) error {
	first, last := firstYear, lastYear
	if s.options.zoned() {
		first, last = firstZoned, lastZoned
	}
	inside := func() bool { return v.at.Year() >= first && v.at.Year() <= last }
	if !inside() {
		return refuse(CodeOutOfRange, subject, line)
	}
	for _, p := range d {
		_, clock := clockUnits[p.unit]
		if clock && !v.clock {
			// In add-text, dateadd ignores clock units on a date without a time.
			continue
		}
		if p.unit == "rs" {
			// At most one leap second per UTC day, including both partial days.
			// Only dateadd knows which of those days actually include one.
			nominal := p.advance(v.at)
			margin := time.Duration(max(p.count, -p.count)/86400+2) * time.Second
			low, high := nominal.Add(-margin), nominal.Add(margin)
			if high.Year() < first || low.Year() > last {
				return refuse(CodeOutOfRange, subject, line)
			}
			stamp := v.at.Format("2006-01-02T15:04:05")
			if v.leap {
				stamp = v.at.Format("2006-01-02T15:04:") + "60"
			}
			args := append([]string{"--", stamp}, Duration{p}.words()...)
			result, _, err := s.run("", args...)
			if err != nil {
				return err
			}
			next, size, ok := readValue(result)
			if !ok || !next.date || !next.clock || result[size:] != "\n" {
				return &RuntimeError{Reason: "malformed result"}
			}
			if next.at.Before(low) || next.at.After(high) {
				return &RuntimeError{Reason: "inconsistent real-second result"}
			}
			*v = next
		} else {
			// Calendar steps preserve :60. Ordinary clock steps count it as the next minute.
			if clock && v.leap {
				v.at = v.at.Add(time.Second)
				v.leap = false
			}
			v.at = p.advance(v.at)
		}
		if !inside() {
			return refuse(CodeOutOfRange, subject, line)
		}
	}
	return nil
}

func (p part) advance(at time.Time) time.Time {
	n := int(p.count)
	switch p.unit {
	case "y", "mo":
		if p.unit == "y" {
			n *= 12
		}
		// dateadd clamps January 31 plus one month to the last day of February.
		firstDay := at.AddDate(0, n, 1-at.Day())
		lastDay := firstDay.AddDate(0, 1, -1).Day()
		at = firstDay.AddDate(0, 0, min(at.Day(), lastDay)-1)
	case "w":
		at = at.AddDate(0, 0, 7*n)
	case "d":
		at = at.AddDate(0, 0, n)
	case "b":
		at = addBusinessDays(at, n)
	default:
		seconds := p.count * int64(clockUnits[p.unit]/time.Second)
		at = time.Unix(at.Unix()+seconds, 0).UTC()
	}
	return at
}

// addBusinessDays counts the first weekday before skipping whole weeks, even on a weekend.
func addBusinessDays(at time.Time, n int) time.Time {
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for n > 0 {
		at = at.AddDate(0, 0, step)
		if at.Weekday() == time.Saturday || at.Weekday() == time.Sunday {
			continue
		}
		n--
		at = at.AddDate(0, 0, step*7*(n/5))
		n %= 5
	}
	return at
}
