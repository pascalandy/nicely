package client

import (
	"slices"
	"testing"
)

func TestCombine(t *testing.T) {
	for _, tc := range []struct {
		name, full, terse   string
		base                int
		result, reading     string
		approximate, number bool
	}{
		{"plain", "2 + 2 = 4\n", "4\n", 10, "4", "2 + 2 = 4", false, true},
		{"both forms", "sqrt(32) / 3 = (4/3) * sqrt(2) = approx. 1.885\n", "(4/3) * sqrt(2) = approx. 1.885\n", 10, "1.885", "sqrt(32) / 3 = (4/3) * sqrt(2) = approx. 1.885", true, true},
		{"rounded by the terse mode", "1 / 3 = 1/3\n", "0.3333333333\n", 10, "1/3", "1 / 3 = 1/3", false, false},
		{"random", "rand() = approx. 0.25\n", "0.75\n", 10, "0.25", "rand() = approx. 0.25", true, true},
		{"equation", "(x^2) = 4\nx = 2 or x = -2\n", "x = 2 or x = -2\n", 10, "x = 2 or x = -2", "(x^2) = 4\nx = 2 or x = -2", false, false},
		{"rounded equation", "(1 / 3) = x\nx = 1/3\n", "x = approx. 0.3333\n", 10, "x = 1/3", "(1 / 3) = x\nx = 1/3", false, false},
		{"four forms", "52 = 0011 0100 = 064 = 52 = 0x34\n", "0011 0100 = 064 = 52 = 0x34\n", 10, "0011 0100 = 064 = 52 = 0x34", "52 = 0011 0100 = 064 = 52 = 0x34", false, false},
		{"brackets", "f(x) = (a = b)\n", "other\n", 10, "(a = b)", "f(x) = (a = b)", false, false},
		{"latex", "$\\displaystyle \\frac{1}{3} = \\frac{1}{3}$\n", "$\\displaystyle \\num{0.3}$\n", 10, `$\displaystyle \frac{1}{3}$`, `$\displaystyle \frac{1}{3} = \frac{1}{3}$`, false, false},
		{"no reading", "a\tb\nc\n", "a\tb\nc\n", 10, "a\tb\nc", "", false, false},
		{"base 16", "-300 = -0x12C\n", "-0x12C\n", 16, "-0x12C", "-300 = -0x12C", false, true},
		{"base 36 with a unit", "5 meters = 5 m\n", "5 m\n", 36, "5 m", "5 meters = 5 m", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := combine(parseReply(tc.full), parseReply(tc.terse), tc.base)
			if a.Result != tc.result || a.Reading != tc.reading || a.Approximate != tc.approximate || (a.Number != nil) != tc.number {
				t.Fatalf("got %+v", a)
			}
		})
	}
}

func TestParseNumber(t *testing.T) {
	for _, tc := range []struct {
		text string
		base int
		want float64
	}{{"-2.5E-3", 10, -0.0025}, {"-0000 0001 0010 1100", 2, -300}, {"0454", 8, 300}, {"0x12C", 16, 300}, {"ZZ", 36, 1295}} {
		if got := parseNumber(tc.text, tc.base); got == nil || *got != tc.want {
			t.Fatalf("%q in base %d: got %v", tc.text, tc.base, got)
		}
	}
	for _, text := range []string{"1/3", "5 m", "", "1E999", "true"} {
		if got := parseNumber(text, 10); got != nil {
			t.Fatalf("%q: got %v", text, *got)
		}
	}
}

func TestParseReplyMessages(t *testing.T) {
	r := parseReply("It has been 88 days since the exchange rates last were updated.\n" + ratesQuestion + "10 USD = approx. EUR 8.7\nwarning: odd\nerror: bad\naborted\n")
	if r.ratesAge != 88 || r.text != "10 USD = approx. EUR 8.7" || !slices.Equal(r.warnings, []string{"odd"}) || !slices.Equal(r.errors, []string{"bad"}) || !r.aborted {
		t.Fatalf("got %+v", r)
	}
	if r := parseReply("warning: It has been 9 days since the exchange rates last were updated.\n1\n"); r.ratesAge != 9 || r.warnings != nil {
		t.Fatalf("got %+v", r)
	}
}

func TestRefusedCommand(t *testing.T) {
	for line, want := range map[string]string{
		"exrates": "exrates", "/EXRATES": "exrates", "save mode": "save mode", "store Definitions": "store definitions",
		"set upxrates 1": "set upxrates", "set  save   config on": "set save config", "clear history": "clear", "delete v": "delete",
		"quit": "quit", "clear stack": "", "store six": "", "set precision 20": "", "set unit": "", "2+2": "", "/": "",
	} {
		if got := refusedCommand(line); got != want {
			t.Fatalf("%q: got %q", line, got)
		}
	}
}
