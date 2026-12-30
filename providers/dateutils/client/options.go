package client

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/pascalandy/nicely/sdk/provider"
)

// end closes each input format and each date that the caller gives with one.
// Without it, dateadd reads 01/03/2012x as 01/03/2012, and exits 0. No checked text holds this character.
const end = "\x01"

// Options holds the flags as the caller wrote them. An empty value is absent.
type Options struct {
	Format, Base, Locale, FromLocale, FromZone, Zone string
	InputFormats                                     []string
}

// calendars are the names that dateadd takes in place of an output format.
// Left out: bizda prints 0000-00-00b, ldn is one day early, and ymcw writes a Sunday as 07 instead of 00.
var calendars = []string{"ymd", "ywd", "jdn", "mdn"}

// englishLocales are the English locale identifiers shipped in dateutils' locale table.
// dateadd falls back to English for unknown locales, so only its real English entries pass without a probe.
var englishLocales = []string{
	"en_AG", "en_AU", "en_BW", "en_CA", "en_DK", "en_GB", "en_HK", "en_IE", "en_IN",
	"en_NG", "en_NZ", "en_PH", "en_SG", "en_US", "en_ZA", "en_ZM", "en_ZW",
}

var (
	// outputSpecs are the documented specifiers that print a true value.
	// Left out because the result is false: %N prints zeros, and %w is 07 on a Sunday.
	// Left out because the result is unreadable: %db prints broken bytes on a weekend, and %n splits a line.
	// %rs and %rY repeat others.
	outputSpecs = regexp.MustCompile(`%(?:%|t|_[aby]|O[dmyY]|[dm]th|[-0]?[dmHIMS]|[aAbBcCDFgGjQqsuUVWyYZpPT])`)
	clockSpecs  = regexp.MustCompile(`^%[-0]?[HIMpPSTZ]$`)
	// suffixed finds a letter that dateadd takes as a part of the specifier before it, such as the B of %dB.
	suffixed = regexp.MustCompile(`%[-0_O]?[a-zA-Z](?:[bB]|th)`)
	ordinals = regexp.MustCompile(`%[dm]th`)
	// instants print the clock of --zone as if it were UTC.
	instants = regexp.MustCompile(`%s|^(?:jdn|mdn)$`)
	// inputSpecs are the specifiers that dateadd reads as strptime does.
	inputSpecs = regexp.MustCompile(`%[%YymbBdFHIMSpTZsaA]`)
	nameSpecs  = regexp.MustCompile(`%[-0]?[aAbB]`)
	daySpecs   = regexp.MustCompile(`%[dFs]`)
	hourSpecs  = regexp.MustCompile(`%[HTs]|%I.*%p`)
	zoneName   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+/-]*$`)
	localeName = regexp.MustCompile(`^[a-z]{2,3}_[A-Z]{2}[A-Za-z@]*$`)
)

func usage(field, value string) error {
	return &UsageError{Field: field, Detail: provider.Display(value)}
}

func hasControl(text string) bool { return strings.ContainsFunc(text, unicode.IsControl) }

// prints tells which parts of a value the output format shows.
func (o Options) prints() (clock, calendar bool) {
	if slices.Contains(calendars, o.Format) {
		return false, true
	}
	for _, spec := range outputSpecs.FindAllString(o.Format, -1) {
		switch {
		case clockSpecs.MatchString(spec):
			clock = true
		case spec != "%%" && spec != "%t":
			calendar = true
		}
	}
	return clock, calendar
}

func (o Options) zoned() bool { return o.Zone != "" || o.FromZone != "" }

func blend(format string) bool { return suffixed.MatchString(ordinals.ReplaceAllString(format, "")) }

func (o Options) check() error {
	if o.Format != "" && !slices.Contains(calendars, o.Format) {
		rest := outputSpecs.ReplaceAllString(o.Format, "")
		if rest == o.Format || strings.Contains(rest, "%") || blend(o.Format) || hasControl(o.Format) {
			return usage("format", o.Format)
		}
	}
	for _, format := range o.InputFormats {
		rest := inputSpecs.ReplaceAllString(format, "")
		if strings.Contains(rest, "%") || blend(format) || hasControl(format) || !daySpecs.MatchString(format) && !hourSpecs.MatchString(format) {
			return usage("input_format", format)
		}
		if o.FromZone != "" && strings.Contains(format, "%s") {
			// dateadd moves Unix seconds by --from-zone.
			return usage("seconds_zone", format)
		}
	}
	if o.Base != "" {
		// dateadd ignores a base that it cannot read.
		at, err := time.Parse(time.DateOnly, o.Base)
		if err != nil || at.Year() < firstYear || at.Year() > lastYear {
			return usage("base", o.Base)
		}
	}
	for _, zone := range []string{o.FromZone, o.Zone} {
		if zone != "" && !zoneName.MatchString(zone) {
			return refuse(CodeUnknownZone, zone, 0)
		}
	}
	if len(o.InputFormats) == 0 && o.Base != "" {
		return usage("needs_input_format", "--base")
	}
	if len(o.InputFormats) == 0 && o.FromLocale != "" {
		return usage("needs_input_format", "--from-locale")
	}
	if o.Zone != "" && instants.MatchString(o.Format) {
		return usage("format_zone", o.Format)
	}
	if o.Locale != "" && o.FromLocale != "" {
		// dateadd reads English names when a call has both.
		return usage("one_locale", "--from-locale")
	}
	if o.Locale != "" && !nameSpecs.MatchString(o.Format) {
		return usage("needs_name", "--locale")
	}
	return nil
}

// reading returns the arguments that tell dateadd how to read a value. Each format ends with the given mark.
func (o Options) reading(formats []string, mark string) []string {
	var args []string
	for _, format := range formats {
		args = append(args, "--input-format="+format+mark)
	}
	for _, flag := range []struct{ name, value string }{
		{"--base=", o.Base}, {"--from-locale=", o.FromLocale}, {"--from-zone=", o.FromZone},
	} {
		if flag.value != "" {
			args = append(args, flag.name+flag.value)
		}
	}
	return args
}

// writing returns the arguments that tell dateadd how to print a value.
func (o Options) writing() []string {
	var args []string
	for _, flag := range []struct{ name, value string }{{"--format=", o.Format}, {"--locale=", o.Locale}, {"--zone=", o.Zone}} {
		if flag.value != "" {
			args = append(args, flag.name+flag.value)
		}
	}
	return args
}

// checkLocales refuses a locale that dateadd does not know, because it then uses English and exits 0.
func (s *session) checkLocales() error {
	for _, locale := range []string{s.options.Locale, s.options.FromLocale} {
		if locale == "" || slices.Contains(englishLocales, locale) {
			continue
		}
		if strings.HasPrefix(locale, "en_") || !localeName.MatchString(locale) {
			return refuse(CodeUnknownLocale, locale, 0)
		}
		var days, names []string
		for month := range 12 {
			at := time.Date(2012, time.Month(month+1), month+1, 0, 0, 0, 0, time.UTC)
			days, names = append(days, at.Format(time.DateOnly)), append(names, at.Format("Monday January"))
		}
		found, _, err := s.lines(days, "--locale="+locale, "--format=%A %B", "--", "+0d")
		if err != nil {
			return err
		}
		if slices.Equal(found, names) {
			return refuse(CodeUnknownLocale, locale, 0)
		}
	}
	return nil
}
