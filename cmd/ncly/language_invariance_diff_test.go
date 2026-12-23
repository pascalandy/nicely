package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// humanTextPaths is the explicit list of JSON paths permitted to vary across
// languages. Any difference outside this list fails invariance checks.
var humanTextPaths = map[string]bool{
	"$.errors[*].message":            true,
	"$.errors[*].hint":               true,
	"$.warnings[*].message":          true,
	"$.warnings[*].hint":             true,
	"$.checks[*].message":            true,
	"$.checks[*].hint":               true,
	"$.services[*].message":          true,
	"$.services[*].hint":             true,
	"$.pending_checks[*].message":    true,
	"$.greeting":                     true,
	"$.commands[*].summary":          true,
	"$.commands[*].args[*].summary":  true,
	"$.commands[*].flags[*].summary": true,
}

func decodeSingleJSONLine(t *testing.T, label, text string) any {
	t.Helper()
	line, ok := strings.CutSuffix(text, "\n")
	if !ok || strings.Contains(line, "\n") {
		t.Fatalf("%s: want one JSON line, got %q", label, text)
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(line)))
	dec.UseNumber()
	var val any
	if err := dec.Decode(&val); err != nil {
		t.Fatalf("%s: invalid JSON: %v\n%s", label, err, text)
	}
	return val
}

// compareInvarianceJSON structurally compares enVal and langVal.
// Only paths in humanTextPaths and the lang config value may differ.
// Hints that hold only a command must stay identical across languages.
func compareInvarianceJSON(concrete, pattern string, enVal, langVal any, parent map[string]any, requestedLang string) ([]string, int) {
	switch ev := enVal.(type) {
	case map[string]any:
		lv, ok := langVal.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s: type %T, want object", concrete, langVal)}, 0
		}
		enKeys := slices.Sorted(maps.Keys(ev))
		langKeys := slices.Sorted(maps.Keys(lv))
		if !slices.Equal(enKeys, langKeys) {
			return []string{fmt.Sprintf("%s: keys %v != en keys %v", concrete, langKeys, enKeys)}, 0
		}
		var diffs []string
		changed := 0
		for _, k := range enKeys {
			d, c := compareInvarianceJSON(concrete+"."+k, pattern+"."+k, ev[k], lv[k], ev, requestedLang)
			diffs = append(diffs, d...)
			changed += c
		}
		return diffs, changed

	case []any:
		lv, ok := langVal.([]any)
		if !ok {
			return []string{fmt.Sprintf("%s: type %T, want array", concrete, langVal)}, 0
		}
		if len(ev) != len(lv) {
			return []string{fmt.Sprintf("%s: length %d != en length %d", concrete, len(lv), len(ev))}, 0
		}
		var diffs []string
		changed := 0
		for i := range ev {
			d, c := compareInvarianceJSON(fmt.Sprintf("%s[%d]", concrete, i), pattern+"[*]", ev[i], lv[i], nil, requestedLang)
			diffs = append(diffs, d...)
			changed += c
		}
		return diffs, changed

	case string:
		lv, ok := langVal.(string)
		if !ok {
			return []string{fmt.Sprintf("%s: type %T, want string", concrete, langVal)}, 0
		}
		if pattern == "$.commands[*].config[*].value" && parent != nil && parent["key"] == "lang" {
			if lv != requestedLang {
				return []string{fmt.Sprintf("%s: lang config value %q, want %q", concrete, lv, requestedLang)}, 0
			}
			return nil, 0
		}
		if humanTextPaths[pattern] {
			if strings.TrimSpace(lv) == "" {
				return []string{fmt.Sprintf("%s: empty human text", concrete)}, 0
			}
			if strings.HasSuffix(pattern, ".hint") && isCommandOnlyHint(ev, parent) {
				if lv != ev {
					return []string{fmt.Sprintf("%s: command hint changed from %q to %q", concrete, ev, lv)}, 0
				}
				return nil, 0
			}
			if lv != ev {
				return nil, 1
			}
			return nil, 0
		}
		if lv != ev {
			return []string{fmt.Sprintf("%s: machine string changed from %q to %q", concrete, ev, lv)}, 0
		}
		return nil, 0

	case json.Number:
		lv, ok := langVal.(json.Number)
		if !ok {
			return []string{fmt.Sprintf("%s: type %T, want number", concrete, langVal)}, 0
		}
		if lv.String() != ev.String() {
			return []string{fmt.Sprintf("%s: number changed from %s to %s", concrete, ev, lv)}, 0
		}
		return nil, 0

	case bool:
		lv, ok := langVal.(bool)
		if !ok || lv != ev {
			return []string{fmt.Sprintf("%s: bool changed from %v to %v", concrete, ev, langVal)}, 0
		}
		return nil, 0

	case nil:
		if langVal != nil {
			return []string{fmt.Sprintf("%s: value %v, want null", concrete, langVal)}, 0
		}
		return nil, 0

	default:
		return []string{fmt.Sprintf("%s: unexpected JSON type %T", concrete, enVal)}, 0
	}
}

var commandHintPrefixes = []string{"ncly", "sudo", "brew", "pacman", "apt", "dnf", "uv", "pip"}

// isCommandOnlyHint reports whether enHint is a bare command rather than prose.
func isCommandOnlyHint(enHint string, parent map[string]any) bool {
	if parent != nil {
		if rawNext, ok := parent["next"].([]any); ok && len(rawNext) > 0 {
			words := make([]string, 0, len(rawNext))
			allStrings := true
			for _, w := range rawNext {
				s, ok := w.(string)
				if !ok {
					allStrings = false
					break
				}
				words = append(words, s)
			}
			if allStrings && strings.Join(words, " ") == enHint {
				return true
			}
		}
	}
	if strings.HasSuffix(enHint, ".") {
		return false
	}
	fields := strings.Fields(enHint)
	return len(fields) > 0 && slices.Contains(commandHintPrefixes, fields[0])
}

// TestCompareInvarianceJSONDetectsDefects proves that the structural comparator
// rejects changes to codes, command hints, next arrays, keys, numbers, and enums.
func TestCompareInvarianceJSONDetectsDefects(t *testing.T) {
	base := map[string]any{
		"ok":               false,
		"contract_version": json.Number("1"),
		"errors": []any{map[string]any{
			"code":    "NOT_FOUND",
			"message": "Not found.",
			"hint":    "ncly describe",
			"next":    []any{"ncly", "describe"},
		}},
		"commands": []any{map[string]any{
			"summary": "Describe commands",
			"config":  []any{map[string]any{"key": "lang", "value": "en"}, map[string]any{"key": "skill.paths", "value": "a"}},
		}},
	}
	clone := func(t *testing.T) map[string]any {
		t.Helper()
		raw, err := json.Marshal(base)
		if err != nil {
			t.Fatal(err)
		}
		return decodeSingleJSONLine(t, "clone", string(raw)+"\n").(map[string]any)
	}

	valid := clone(t)
	valid["errors"].([]any)[0].(map[string]any)["message"] = "Introuvable."
	valid["commands"].([]any)[0].(map[string]any)["summary"] = "Afficher la liste"
	valid["commands"].([]any)[0].(map[string]any)["config"].([]any)[0].(map[string]any)["value"] = "fr-CA"
	if diffs, changed := compareInvarianceJSON("$", "$", base, valid, nil, "fr-CA"); len(diffs) != 0 || changed != 2 {
		t.Fatalf("valid diff rejected: diffs=%v changed=%d", diffs, changed)
	}

	defects := []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{"changed code", func(m map[string]any) { m["errors"].([]any)[0].(map[string]any)["code"] = "NON_TROUVE" }, "machine string changed"},
		{"changed command hint", func(m map[string]any) { m["errors"].([]any)[0].(map[string]any)["hint"] = "ncly decrire" }, "command hint changed"},
		{"changed next", func(m map[string]any) { m["errors"].([]any)[0].(map[string]any)["next"].([]any)[1] = "decrire" }, "machine string changed"},
		{"extra key", func(m map[string]any) { m["extra"] = "x" }, "keys"},
		{"changed number", func(m map[string]any) { m["contract_version"] = json.Number("2") }, "number changed"},
		{"changed non-lang config", func(m map[string]any) {
			m["commands"].([]any)[0].(map[string]any)["config"].([]any)[1].(map[string]any)["value"] = "b"
		}, "machine string changed"},
	}
	for _, tc := range defects {
		t.Run(tc.name, func(t *testing.T) {
			doc := clone(t)
			doc["commands"].([]any)[0].(map[string]any)["config"].([]any)[0].(map[string]any)["value"] = "fr-CA"
			tc.mutate(doc)
			diffs, _ := compareInvarianceJSON("$", "$", base, doc, nil, "fr-CA")
			if len(diffs) == 0 || !strings.Contains(strings.Join(diffs, "\n"), tc.want) {
				t.Fatalf("%s: got diffs %v, want %q", tc.name, diffs, tc.want)
			}
		})
	}
}
