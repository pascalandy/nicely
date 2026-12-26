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
	for i, name := range what.modules {
		if isDrawing(name) {
			return nil, &Error{Code: CodeModuleInvalid, Reason: "drawing_module", Value: name}
		}
		if other, isAlias := jsonAliases[name]; isAlias {
			what.modules[i] = other
		}
	}
	if len(what.modules) > 0 {
		what.args = []string{"--structure", strings.Join(what.modules, ":")}
	}
	return c.facts(ctx, what, timings)
}

func (c Client) facts(ctx context.Context, what selected, timings bool) ([]Fact, error) {
	args := append([]string{"--json"}, what.args...)
	if timings {
		args = append(args, "--stat")
	}
	out, err := c.run(ctx, what.config, args...)
	if err != nil {
		return nil, err
	}
	facts, err := decodeFacts(out, timings)
	if err != nil {
		return nil, err
	}
	if len(what.modules) > 0 && !slices.EqualFunc(facts, what.modules, func(f Fact, name string) bool { return strings.EqualFold(f.Module, name) }) {
		return nil, runtimeError()
	}
	facts = slices.DeleteFunc(facts, func(f Fact) bool { return !f.Detected && isDrawing(f.Module) })
	if len(facts) > 0 && Undetected(facts) == len(facts) {
		return nil, &Error{Code: CodeNothingDetected, Reason: "nothing_detected", Value: facts[0].Module + ": " + facts[0].Reason}
	}
	return facts, nil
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
			fact.Value = compact.Bytes()
		} else {
			fact.Reason = *e.Error
		}
		facts = append(facts, fact)
	}
	return facts, nil
}
