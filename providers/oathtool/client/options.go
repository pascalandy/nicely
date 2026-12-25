package client

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	// maxCounter is the largest integer that every JSON reader keeps exact.
	maxCounter = 1<<53 - 1
	maxCount   = 1000
	// maxWindow keeps a check to a few seconds.
	maxWindow = 1_000_000
	maxStep   = 86_400
	// maxTime is the last second of the year 9999.
	maxTime = 253_402_300_799
)

// Options holds the flags of a call as the caller wrote them. An empty value keeps the default.
type Options struct {
	Counter, Count, Window, Digits         string
	Algorithm, Now, StartTime, StepSeconds string
	Base32                                 bool
}

func number(field, value string, fallback, low, high int64) (int64, error) {
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < low || n > high {
		return 0, &UsageError{Field: field, Detail: fmt.Sprintf("%s is not a whole number from %d to %d", provider.Display(value), low, high)}
	}
	return n, nil
}

// seconds reads an RFC 3339 time, or @ and Unix seconds. oathtool also reads free text,
// whose meaning depends on the time zone, so the client never passes it on.
func seconds(field, value string, fallback int64) (int64, error) {
	if value == "" {
		return fallback, nil
	}
	n := int64(-1)
	if digits, ok := strings.CutPrefix(value, "@"); ok {
		if parsed, err := strconv.ParseInt(digits, 10, 64); err == nil {
			n = parsed
		}
	} else if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		n = parsed.Unix()
	}
	if n < 0 || n > maxTime {
		return 0, &UsageError{Field: field, Detail: provider.Display(value) + " is not a time from 1970 to 9999"}
	}
	return n, nil
}

// position is the first counter of a call, and for TOTP the time that gives it.
type position struct {
	counter int64
	clock   *Clock
	args    []string
}

// Clock is how TOTP turned the time into a counter.
type Clock struct {
	Time, StartTime, StepSeconds, SecondsLeft int64
	Algorithm                                 string
}

func (o Options) hotp() (position, error) {
	counter, err := number("counter", o.Counter, 0, 0, maxCounter)
	if err != nil {
		return position{}, err
	}
	return position{counter: counter, args: []string{"--hotp", "--counter=" + strconv.FormatInt(counter, 10)}}, nil
}

func (o Options) totp(now time.Time) (position, error) {
	algorithm := o.Algorithm
	if algorithm == "" {
		algorithm = "sha1"
	}
	// oathtool answers an unknown mode with a SHA1 code and exit 0.
	if !slices.Contains([]string{"sha1", "sha256", "sha512"}, algorithm) {
		return position{}, &UsageError{Field: "algorithm", Detail: provider.Display(algorithm) + " is unknown"}
	}
	at, err := seconds("time", o.Now, now.Unix())
	if err != nil {
		return position{}, err
	}
	start, err := seconds("time", o.StartTime, 0)
	if err != nil {
		return position{}, err
	}
	step, err := number("step", o.StepSeconds, 30, 1, maxStep)
	if err != nil {
		return position{}, err
	}
	if at < start {
		return position{}, &UsageError{Field: "start_time", Detail: "the time is before the start time"}
	}
	elapsed := at - start
	clock := Clock{Time: at, StartTime: start, StepSeconds: step, SecondsLeft: step - elapsed%step, Algorithm: algorithm}
	return position{counter: elapsed / step, clock: &clock, args: []string{
		"--totp=" + strings.ToUpper(algorithm), fmt.Sprintf("--now=@%d", at),
		fmt.Sprintf("--start-time=@%d", start), fmt.Sprintf("--time-step-size=%ds", step),
	}}, nil
}
