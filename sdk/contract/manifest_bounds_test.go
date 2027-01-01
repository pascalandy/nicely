package contract

import (
	"errors"
	"strings"
	"testing"
)

const boundManifest = `format_version=1
contract_version=1
domain="demo"
[[commands]]
path="demo"
[[commands]]
path="demo run"
`

func TestManifestBounds(t *testing.T) {
	m, err := ParseManifest([]byte(boundManifest+`
[[commands.args]]
name="n"
type="integer"
minimum=0
maximum=2.0
values=["0","2"]
[[commands.flags]]
name="ratio"
value="number"
type="number"
minimum=-0.5
maximum=1
values=["-0.5","1.0"]
default=1
`), "demo")
	if err != nil {
		t.Fatal(err)
	}
	a, f := m.Commands[1].Args[0], m.Commands[1].Flags[0]
	if a.Minimum != int64(0) || a.Maximum != float64(2) || f.Minimum != -0.5 || f.Maximum != int64(1) {
		t.Fatal(a, f)
	}
	if !a.Accepts("0") || !a.Accepts("2") || a.Accepts("1") || !f.Accepts("-0.5") || !f.Accepts("1.0") || f.Accepts("0") {
		t.Fatal(a, f)
	}
	a = Arg{Type: TypeInteger, Minimum: int64(9007199254740993), Maximum: int64(9007199254740994)}
	if a.Accepts("9007199254740992") || !a.Accepts("9007199254740993") || a.Accepts("9007199254740995") {
		t.Fatal("lost integer precision")
	}
}

func TestDefaultsNeedNotMatchValues(t *testing.T) {
	manifest := boundManifest + `
[[commands.flags]]
name="size"
value="size"
values=["small", "large"]
default="auto"
[[commands.flags]]
name="count"
value="count"
type="integer"
values=["1", "2"]
default=0
`
	m, err := ParseManifest([]byte(manifest), "demo")
	if err != nil {
		t.Fatal(err)
	}
	flags := m.Commands[1].Flags
	if flags[0].Default != "auto" || flags[1].Default != int64(0) {
		t.Fatalf("unexpected defaults: %#v", flags)
	}
	if !flags[0].Accepts("small") || !flags[0].Accepts("large") || flags[0].Accepts("auto") || flags[0].Accepts("medium") {
		t.Fatalf("string choices were not enforced: %#v", flags[0])
	}
	if !flags[1].Accepts("1") || !flags[1].Accepts("2") || flags[1].Accepts("0") || flags[1].Accepts("3") {
		t.Fatalf("integer choices were not enforced: %#v", flags[1])
	}
}

func TestInvalidBounds(t *testing.T) {
	for _, tc := range []struct{ input, rule string }{
		{`args=[{name="a", minimum=1}]`, "bounds"},
		{`args=[{name="a", type="boolean", maximum=1}]`, "bounds"},
		{`flags=[{name="f", minimum=1}]`, "bounds"},
		{`args=[{name="a", type="integer", minimum=0.1}]`, "bounds"},
		{`args=[{name="a", type="number", maximum=nan}]`, "bounds"},
		{`flags=[{name="f", value="n", type="number", minimum=-inf}]`, "bounds"},
		{`flags=[{name="f", value="n", type="integer", maximum="1"}]`, "bounds"},
		{`args=[{name="a", type="integer", minimum=9007199254740993, maximum=9007199254740992.0}]`, "bounds"},
		{`flags=[{name="f", value="n", type="number", maximum=1, default=1.1}]`, "default"},
		{`flags=[{name="f", value="n", type="integer", minimum=1, default=0}]`, "default"},
		{`flags=[{name="f", value="n", type="integer", minimum=1, values=["0"]}]`, "values"},
		{`flags=[{name="f", value="n", type="integer", minimum=1, values=["0"], default=1}]`, "values"},
		{`args=[{name="a", type="number", maximum=1, values=["1","1.1"]}]`, "values"},
		{`flags=[{name="f", value="1bad"}]`, "flag_value_name"},
	} {
		_, err := ParseManifest([]byte(boundManifest+tc.input), "demo")
		e, ok := errors.AsType[*RuleError](err)
		if !ok || e.Rule != "extension."+tc.rule {
			t.Errorf("%s: %v", tc.input, err)
			continue
		}
		if tc.rule == "flag_value_name" && (e.Data["Path"] != "demo run" || e.Data["Name"] != "1bad" || e.Data["Flag"] != "--f") {
			t.Fatal(e)
		}
	}
}

func TestStatusDisallowsBounds(t *testing.T) {
	m := Manifest{Domain: "demo"}
	c := Command{Path: []string{"demo", "status"}, Result: Result{Kind: ResultReport}, Effects: &Effects{}, Flags: []Flag{{Name: "live"}, {Name: "timeout", Value: "duration"}}}
	if !m.IsStatus(c) {
		t.Fatal("invalid fixture")
	}
	for i := range c.Flags {
		c.Flags[i].Minimum = int64(0)
		if m.IsStatus(c) {
			t.Fatal(c.Flags[i])
		}
		c.Flags[i].Minimum = nil
	}
}

func TestTrueOnlyRequiresSwitches(t *testing.T) {
	mixed := strings.Replace(boundManifest, "format_version=1", "format_version=2", 1) + `
flags = [{name="out", value="file"}, {name="in-place"}]
flag_groups = [{flags=["out","in-place"], max=1, true_only=`
	if _, err := ParseManifest([]byte(mixed+"false}]"), "demo"); err != nil {
		t.Fatal(err)
	}
	_, err := ParseManifest([]byte(mixed+"true}]"), "demo")
	if e, ok := errors.AsType[*RuleError](err); !ok || e.Rule != "extension.flag_group" {
		t.Fatalf("expected invalid flag group, got %v", err)
	}
}

func TestFlagGroupFormats(t *testing.T) {
	const switches = `
flags = [{name="red"}, {name="blue"}]
flag_groups = [{flags=["red","blue"], min=1, max=1`
	for _, tc := range []struct {
		format, option, rule string
		enabled              bool
	}{
		{"1", "", "", false},
		{"1", ",true_only=false", "", false},
		{"1", ",true_only=true", "extension.true_only", false},
		{"2", "", "", false},
		{"2", ",true_only=false", "", false},
		{"2", ",true_only=true", "", true},
		{"3", ",true_only=true", "extension.format_version", false},
	} {
		input := strings.Replace(boundManifest, "format_version=1", "format_version="+tc.format, 1) + switches + tc.option + "}]"
		m, err := ParseManifest([]byte(input), "demo")
		if tc.rule != "" {
			if e, ok := errors.AsType[*RuleError](err); !ok || e.Rule != tc.rule {
				t.Errorf("format %s%s: got %v, want %s", tc.format, tc.option, err, tc.rule)
			}
		} else if err != nil || m.Commands[1].FlagGroups[0].TrueOnly != tc.enabled {
			t.Errorf("format %s%s: want true_only=%t, got %v (%v)", tc.format, tc.option, tc.enabled, m.Commands, err)
		}
	}
}
