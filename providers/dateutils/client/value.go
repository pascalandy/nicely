package client

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// isoValue is the default input of the provider: a date, a time, or both, with an optional offset.
// dateadd accepts more, but then drops what it cannot read, such as T10:61:00 or a fraction of a second.
var isoValue = regexp.MustCompile(`^(?:[0-9]{4}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12][0-9]|3[01])(?:[T ](?:[01][0-9]|2[0-3]):[0-5][0-9](?::[0-5][0-9])?(?:Z|[+-][01][0-9]:[0-5][0-9])?)?|(?:[01][0-9]|2[0-3]):[0-5][0-9](?::[0-5][0-9])?)$`)

var (
	canonDate = regexp.MustCompile(`^[0-9]{4}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12][0-9]|3[01])`)
	canonTime = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]:(?:[0-5][0-9]|60)`)
	epoch     = regexp.MustCompile(`^@-?[0-9]{1,12}$`)
)

// value is what dateadd read: a date, a time, or both. at holds the date.
type value struct {
	at          time.Time
	date, clock bool
}

// readValue reads the plain form that dateadd prints without a format, and returns the length of that form.
func readValue(text string) (value, int, bool) {
	if day := canonDate.FindString(text); day != "" {
		at, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return value{}, 0, false
		}
		v, size := value{at: at, date: true}, len(day)
		if rest := text[size:]; strings.HasPrefix(rest, "T") && canonTime.MatchString(rest[1:]) {
			v.clock, size = true, size+len("T00:00:00")
		}
		return v, size, true
	}
	if canonTime.MatchString(text) {
		return value{clock: true}, len("00:00:00"), true
	}
	return value{}, 0, false
}

// spell returns a value as dateadd must get it, or false when no part of it may reach dateadd.
// The words for the present and @ values carry an offset, because dateadd moves them by --from-zone.
func (o Options) spell(text string, now time.Time) (string, bool) {
	if len(o.InputFormats) != 0 {
		return text + end, text != ""
	}
	text, today := strings.TrimSpace(text), now.UTC()
	switch text {
	case "now":
		return today.Format(time.RFC3339), true
	case "time":
		return today.Format(time.TimeOnly), true
	case "today":
		return today.Format(time.DateOnly), true
	case "tomorrow":
		return today.AddDate(0, 0, 1).Format(time.DateOnly), true
	case "yesterday":
		return today.AddDate(0, 0, -1).Format(time.DateOnly), true
	}
	if epoch.MatchString(text) {
		seconds, err := strconv.ParseInt(text[1:], 10, 64)
		at := time.Unix(seconds, 0).UTC()
		return at.Format(time.RFC3339), err == nil && at.Year() >= firstYear && at.Year() <= lastYear
	}
	return text, isoValue.MatchString(text)
}

// understand asks dateadd to read each value and adds nothing, so the client sees what it understood.
// An invalid value gives nil.
func (s *session) understand(spelled []string) ([]*value, error) {
	// The zone stays out: it changes no reading, and many values with a zone need one run each.
	local := s.options
	local.FromZone = ""
	args := append(local.reading(local.InputFormats, end), "--empty-mode", "--", "+0d")
	found, _, err := s.lines(spelled, args...)
	if err != nil {
		return nil, err
	}
	values := make([]*value, len(found))
	for i, text := range found {
		if v, size, ok := readValue(text); ok && size == len(text) {
			values[i] = &v
		}
	}
	return values, nil
}

// lacks reports whether the value has not the part that a duration or a zone needs.
func (o Options) lacks(v value, d Duration) bool {
	clock, calendar := d.needs()
	return !v.clock && (clock || o.zoned()) || !v.date && (calendar || o.zoned())
}

// fits refuses a sum that dateadd would get wrong with exit 0.
func (o Options) fits(v value, d Duration, subject string, line int) error {
	clock, calendar := o.prints()
	if !v.clock && clock || !v.date && calendar {
		return refuse(CodePartMissing, subject, line)
	}
	if v.date && !d.span(v.at, o.zoned()) {
		return refuse(CodeOutOfRange, subject, line)
	}
	return nil
}

func (o Options) fitsWhole(v value, d Duration, subject string, line int) error {
	if o.lacks(v, d) {
		return refuse(CodePartMissing, subject, line)
	}
	return o.fits(v, d, subject, line)
}
