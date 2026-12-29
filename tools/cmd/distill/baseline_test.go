package main

import (
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func TestBaseline(t *testing.T) {
	known := records.Diagnostic{Field: "schema_incomplete", Job: "demo list", Message: "schema missing count"}
	other := known
	other.Message = "schema missing pages"
	key := debtKey("demo", known)
	reports := []result{{Tool: "demo", Diagnostics: []records.Diagnostic{known, other}}}
	if err := ratchet(reports, map[string]bool{key: true}, true); err != nil || len(reports[0].Diagnostics) != 1 || reports[0].Diagnostics[0] != other {
		t.Fatalf("new violation hidden: %v %v", reports, err)
	}
	if err := ratchet(reports, map[string]bool{key: true}, true); err == nil || !strings.Contains(err.Error(), key) {
		t.Fatalf("stale entry accepted: %v", err)
	}
}
