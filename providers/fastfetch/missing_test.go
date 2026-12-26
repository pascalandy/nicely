package fastfetch

import (
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/fastfetch/client"
)

// answers gives a fixed list of facts, and a text report without the modules that found nothing.
func answers(facts, text string) string {
	return `case " $* " in *" --json "*) echo '` + facts + `' ;; *" --show-errors "*) echo "Battery: none" ;; *) printf '` + text + `' ;; esac`
}

// TestHollowValues counts an empty result as missing. fastfetch 2.72.0 gives it without an error.
func TestHollowValues(t *testing.T) {
	for value, detected := range map[string]bool{
		`[]`: false, `{"all":0}`: false, `{"date":"","vendor":"","type":"BIOS"}`: false, `{}`: false, `""`: false, `{"a":null,"b":""}`: false,
		`{"date":"","vendor":"x","type":"BIOS"}`: true, `{"all":2}`: true, `0`: true, `[1]`: true, `{"load":0}`: true, `{"on":false}`: true,
	} {
		fake(t, answers(`[{"type":"BIOS","result":`+value+`},{"type":"OS","result":"x"}]`, ""))
		got := data(t, call("show", []string{"bios", "os"}))
		fact := got["facts"].([]client.Fact)[0]
		if fact.Detected != detected || (got["undetected"] == 0) != detected || (fact.Reason == "") != detected || (len(fact.Value) > 0) != detected {
			t.Errorf("%s: got %+v", value, fact)
		}
	}
	fake(t, answers(`[{"type":"Custom","result":""}]`, ""))
	if got := data(t, call("show", []string{"custom"})); got["undetected"] != 0 {
		t.Fatalf("got %+v", got)
	}
	fake(t, answers(`[{"type":"Battery","result":[]}]`, ""))
	c := call("show", []string{"battery"})
	c.JSON, c.Printer = true, testPrinter(t)
	if got := registry(t).Decide(run(c)); got != failed(client.CodeNothingDetected) {
		t.Fatalf("got %+v", got)
	}
}

// TestTextNamesTheMissing checks that a text report never hides a module that found nothing.
func TestTextNamesTheMissing(t *testing.T) {
	const none = `{"type":"Battery","error":"no battery"}`
	frame := "\\033[H\\nOS: x\\n\\033[J"
	for command, text := range map[string]string{"render": "OS: x\\n", "watch": frame} {
		fake(t, answers(`[`+none+`,{"type":"OS","result":"x"}]`, text))
		flags := []string{}
		if command == "watch" {
			flags = []string{"frames", "1"}
		}
		got := data(t, call(command, []string{"battery", "os"}, flags...))
		missing := got["missing"].([]client.Fact)
		if got["undetected"] != 1 || !slices.ContainsFunc(missing, func(f client.Fact) bool { return f.Module == "Battery" && f.Reason == "no battery" }) {
			t.Errorf("%s: got %+v", command, got)
		}
		if out := human(t, call(command, []string{"battery", "os"}, flags...)); !strings.Contains(out, "Not detected: Battery") {
			t.Errorf("%s: got %q", command, out)
		}
		fake(t, answers(`[`+none+`]`, strings.Replace(text, "OS: x", "", 1)))
		c := call(command, []string{"battery"}, flags...)
		c.JSON, c.Printer = true, testPrinter(t)
		if got := registry(t).Decide(run(c)); got != failed(client.CodeNothingDetected) {
			t.Errorf("%s: got %+v", command, got)
		}
	}
	// A drawing is content of its own.
	fake(t, answers(`[`+none+`,{"type":"Break","error":"no JSON"}]`, "\\n"))
	if got := data(t, call("render", []string{"battery", "break"})); got["undetected"] != 1 {
		t.Fatalf("got %+v", got)
	}
}

// TestRunShowsTheMissing asks for the error lines, because a second run would start the programs again.
func TestRunShowsTheMissing(t *testing.T) {
	config := write(t, t.TempDir()+"/c", `{"modules":["battery",{"type":"command","text":"true"}]}`)
	fake(t, answers(`[]`, "hidden"))
	if text := data(t, call("run", nil, "config", config, "text", "true"))["text"]; text != "Battery: none\n" {
		t.Fatalf("got %q", text)
	}
}
