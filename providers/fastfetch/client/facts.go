package client

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
)

// Fact is what one module found. Value is set when Detected, and Reason otherwise.
type Fact struct {
	Module   string          `json:"module"`
	Detected bool            `json:"detected"`
	Value    json.RawMessage `json:"value,omitempty"`
	Reason   string          `json:"reason,omitempty"`
	// Milliseconds is the time of the module, when the caller asked for it.
	Milliseconds *float64 `json:"milliseconds,omitempty"`
}

// jsonAliases are modules that only have their own form in text.
var jsonAliases = map[string]string{"monitor": "display", "player": "media"}

// Show returns the facts of a source.
func (c Client) Show(ctx context.Context, from Source, timings bool) ([]Fact, error) {
	if err := c.check(ctx); err != nil {
		return nil, err
	}
	s, err := newScratch()
	if err != nil {
		return nil, err
	}
	defer s.remove()
	from.facts = true
	what, err := c.quiet(ctx, s, from)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(what.modules, isDrawing); i >= 0 {
		return nil, &Error{Code: CodeModuleInvalid, Reason: "drawing_module", Value: what.modules[i]}
	}
	return c.facts(ctx, what.asFacts(), timings)
}

// asFacts gives each named module its form as a fact.
func (what selected) asFacts() selected {
	if len(what.modules) == 0 {
		return what
	}
	what.modules = slices.Clone(what.modules)
	for i, name := range what.modules {
		if other, isAlias := jsonAliases[name]; isAlias {
			what.modules[i] = other
		}
	}
	what.args = []string{"--structure", strings.Join(what.modules, ":")}
	return what
}

// missing returns the modules of a source that found nothing. A text report leaves them out without a word.
// It fails when the report would hold no fact and no drawing at all.
func (c Client) missing(ctx context.Context, from Source) ([]Fact, error) {
	s, err := newScratch()
	if err != nil {
		return nil, err
	}
	defer s.remove()
	from.facts = true
	what, err := c.quiet(ctx, s, from)
	if err != nil {
		return nil, err
	}
	facts, drawings, err := c.look(ctx, what.asFacts(), false)
	if err != nil {
		return nil, err
	}
	if drawings == 0 {
		if err := nothing(facts); err != nil {
			return nil, err
		}
	}
	return slices.DeleteFunc(facts, func(f Fact) bool { return f.Detected }), nil
}

func (c Client) facts(ctx context.Context, what selected, timings bool) ([]Fact, error) {
	facts, _, err := c.look(ctx, what, timings)
	if err == nil {
		err = nothing(facts)
	}
	if err != nil {
		return nil, err
	}
	return facts, nil
}

// nothing is the error of a report where each module found nothing.
func nothing(facts []Fact) error {
	if len(facts) == 0 || Undetected(facts) < len(facts) {
		return nil
	}
	return &Error{Code: CodeNothingDetected, Reason: "nothing_detected", Value: strings.TrimSuffix(facts[0].Module+": "+facts[0].Reason, ": ")}
}

// look returns the facts, and counts the modules that only draw.
func (c Client) look(ctx context.Context, what selected, timings bool) (facts []Fact, drawings int, err error) {
	args := append([]string{"--json"}, what.args...)
	if timings {
		args = append(args, "--stat")
	}
	out, err := c.run(ctx, what.config, args...)
	if err != nil {
		return nil, 0, err
	}
	facts, err = decodeFacts(out, timings)
	if err != nil {
		return nil, 0, err
	}
	if len(what.modules) > 0 && !slices.EqualFunc(facts, what.modules, func(f Fact, name string) bool { return strings.EqualFold(f.Module, name) }) {
		return nil, 0, runtimeError()
	}
	all := len(facts)
	facts = slices.DeleteFunc(facts, func(f Fact) bool { return !f.Detected && isDrawing(f.Module) })
	return facts, all - len(facts), nil
}

// Undetected counts the modules that found nothing.
func Undetected(facts []Fact) int {
	count := 0
	for _, f := range facts {
		if !f.Detected {
			count++
		}
	}
	return count
}

// decodeFacts reads the answer of --json. A config of the wrong shape gives one
// object with an error instead of a list.
func decodeFacts(out []byte, timings bool) ([]Fact, error) {
	var refused struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(out, &refused) == nil && refused.Error != "" {
		return nil, &Error{Code: CodeConfigInvalid, Reason: "config_refused", Value: refused.Error}
	}
	var entries []struct {
		Type   string          `json:"type"`
		Result json.RawMessage `json:"result"`
		Error  *string         `json:"error"`
		Stat   *float64        `json:"stat"`
	}
	if json.Unmarshal(out, &entries) != nil || entries == nil {
		return nil, runtimeError()
	}
	facts := make([]Fact, 0, len(entries))
	for _, e := range entries {
		if e.Type == "" || (len(e.Result) > 0) == (e.Error != nil) || timings != (e.Stat != nil) {
			return nil, runtimeError()
		}
		fact := Fact{Module: e.Type, Detected: e.Error == nil, Milliseconds: e.Stat}
		if fact.Detected {
			var compact bytes.Buffer
			if json.Compact(&compact, e.Result) != nil {
				return nil, runtimeError()
			}
			if fact.Detected = !hollow(e.Type, compact.Bytes()); fact.Detected {
				fact.Value = compact.Bytes()
			}
		} else {
			fact.Reason = *e.Error
		}
		facts = append(facts, fact)
	}
	return facts, nil
}

// hollow is true for the result of a module that found nothing without an error, such as an empty list.
// fastfetch 2.72.0 then prints an error in its text report only.
func hollow(module string, value []byte) bool {
	switch {
	case strings.EqualFold(module, "custom"):
		return false // its text comes from the caller
	case string(value) == `{"all":0}`:
		return true // no package of a known manager
	}
	var fields map[string]any
	if json.Unmarshal(value, &fields) != nil {
		return slices.Contains([]string{"[]", `""`}, string(value))
	}
	for key, field := range fields {
		if strings.EqualFold(module, "bios") && key == "type" {
			continue // fastfetch names a type also when it knows nothing else
		}
		if field != nil && field != "" {
			return false
		}
	}
	return true
}
