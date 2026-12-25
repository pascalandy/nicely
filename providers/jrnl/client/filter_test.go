package client

import (
	"errors"
	"testing"
)

func TestTagSymbol(t *testing.T) {
	for tag, want := range map[string]bool{"§": false, "§a": true, "@": false, "@a": true} {
		if _, err := (Filter{Tags: []string{tag}}).arguments("§@"); (err == nil) != want {
			t.Errorf("%s: %v", tag, err)
		}
	}
}

func TestFilterRefusals(t *testing.T) {
	for want, f := range map[string]Filter{
		"day_filter": {Month: "2", Day: "29"}, "contains": {Contains: []string{" "}}, "number_filter": {Month: "13"}, "date_filter": {On: "2026-02-30"},
	} {
		var refused *UsageError
		if _, err := f.arguments("@"); !errors.As(err, &refused) || refused.Field != want {
			t.Errorf("%s: %v", want, err)
		}
	}
	var refused *UsageError
	if _, err := (Filter{Contains: []string{"a -not-tagged"}}).arguments("@"); !errors.As(err, &refused) || refused.Field != "contains" {
		t.Errorf("a filter inside a text: %v", err)
	}
	if _, err := (Filter{Year: "2024", Month: "2", Day: "29"}).arguments("@"); err != nil {
		t.Error(err)
	}
}
