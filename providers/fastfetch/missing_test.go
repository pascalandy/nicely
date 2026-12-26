package fastfetch

import (
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/fastfetch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// red is a line of --show-errors, as fastfetch 2.72.0 prints it with --pipe false.
func red(name, reason string) string {
	return "\x1b[m\x1b[1m\x1b[36m" + name + "\x1b[m: \x1b[m\x1b[1;31m" + reason + "\x1b[m\n"
}

// answers gives the output of each run: the facts, the report with errors, the one without them, and the text that the caller gets.
func answers(facts, errors, quiet, text string) string {
	return "case \" $* \" in *' --json '*) /bin/cat <<'END'\n" + facts + "\nEND\n;; *' --show-errors true '*) /bin/cat <<'END'\n" + errors +
		"\nEND\n;; *' --show-errors false '*) /bin/cat <<'END'\n" + quiet + "\nEND\n;; *) /bin/cat <<'END'\n" + text + "\nEND\n;; esac"
}

// TestHollowValues counts an empty result as missing. fastfetch 2.72.0 gives it without an error.
func TestHollowValues(t *testing.T) {
	for value, detected := range map[string]bool{
		`[]`: false, `{"all":0}`: false, `{"date":"","vendor":"","type":"BIOS"}`: false, `{}`: false, `""`: false, `{"a":null,"b":""}`: false,
		`{"date":"","vendor":"x","type":"BIOS"}`: true, `{"all":2}`: true, `0`: true, `[1]`: true, `{"load":0}`: true, `{"on":false}`: true,
	} {
		fake(t, answers(`[{"type":"BIOS","result":`+value+`},{"type":"OS","result":"x"}]`, "", "", ""))
		got := data(t, call("show", []string{"bios", "os"}))
		fact := got["facts"].([]client.Fact)[0]
		if fact.Detected != detected || (got["undetected"] == 0) != detected || (fact.Reason == "") != detected || (len(fact.Value) > 0) != detected {
			t.Errorf("%s: got %+v", value, fact)
		}
	}
	// An empty list of swaps says that the swap is off.
	fake(t, answers(`[{"type":"Swap","result":[]}]`, "", "", ""))
	if got := data(t, call("show", nil)); got["undetected"] != 0 || got["count"] != 1 {
		t.Fatalf("got %+v", got)
	}
	for facts, want := range map[string]contract.Verdict{
		`[{"type":"Battery","result":[]}]`: failed(client.CodeNothingDetected), `[]`: usage(client.CodeConfigInvalid), `[{"type":"Break","error":"no JSON"}]`: usage(client.CodeConfigInvalid),
	} {
		fake(t, answers(facts, "", "", ""))
		if got := verdict(t, call("show", nil)); got != want {
			t.Errorf("%s: got %+v", facts, got)
		}
	}
}

func verdict(t *testing.T, c provider.Call) contract.Verdict {
	t.Helper()
	c.JSON, c.Printer = true, testPrinter(t)
	return registry(t).Decide(run(c))
}

// TestTextNamesTheMissing checks that a text report never hides a module that found nothing.
func TestTextNamesTheMissing(t *testing.T) {
	battery, own, os := red("Battery", "no battery"), red("Mine", "my own red text"), "\x1b[m\x1b[1mOS\x1b[m: \x1b[mx\n"
	for name, tc := range map[string]struct {
		errors, quiet string
		missing       []string
		fails         bool
	}{
		"nothing missing":     {errors: os},
		"one missing":         {errors: battery + os, quiet: os, missing: []string{"Battery"}},
		"red text of a user":  {errors: battery + own, quiet: own, missing: []string{"Battery"}},
		"a hidden name":       {errors: "\x1b[m\x1b[1;31mno disk\x1b[m\n" + os, quiet: os, missing: []string{"?"}},
		"all missing":         {errors: battery, fails: true},
		"an empty report":     {errors: "\x1b[m\n", fails: true},
		"a drawing in colors": {errors: "\x1b[m\x1b[40m   \x1b[m\n"},
	} {
		for _, command := range []string{"render", "watch"} {
			text, flags := " ", []string{}
			if command == "watch" {
				text, flags = "\x1b[H \x1b[J", []string{"frames", "1"}
			}
			fake(t, answers("", tc.errors, tc.quiet, text))
			c := call(command, []string{"os"}, flags...)
			if tc.fails {
				if got := verdict(t, c); got != failed(client.CodeNothingDetected) {
					t.Errorf("%s, %s: got %+v", command, name, got)
				}
				continue
			}
			got, names := data(t, c), []string{}
			for _, f := range got["missing"].([]client.Fact) {
				names = append(names, f.Module)
				if f.Reason == "" || f.Detected {
					t.Errorf("%s, %s: got %+v", command, name, f)
				}
			}
			if !slices.Equal(names, tc.missing) || got["undetected"] != len(names) {
				t.Errorf("%s, %s: got %+v", command, name, got)
			}
			if out := human(t, c); strings.Contains(out, "Not detected: "+strings.Join(names, ", ")) != (len(names) > 0) {
				t.Errorf("%s, %s: got %q", command, name, out)
			}
		}
	}
}

// TestRunShowsTheMissing asks for the error lines, because a second run would start the programs again.
func TestRunShowsTheMissing(t *testing.T) {
	config := write(t, t.TempDir()+"/c", `{"modules":["battery",{"type":"command","text":"true"}]}`)
	fake(t, `case " $* " in *" --show-errors "*) echo "Battery: none" ;; *) echo hidden ;; esac`)
	if text := data(t, call("run", nil, "config", config, "text", "true"))["text"]; text != "Battery: none\n" {
		t.Fatalf("got %q", text)
	}
}
