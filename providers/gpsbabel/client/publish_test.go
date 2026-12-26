package client

import (
	"errors"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// TestTarget proves that a file that appears or changes during the work stays as the other program left it.
func TestTarget(t *testing.T) {
	put := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	yes := func(string) error { return nil }
	for name, tc := range map[string]struct {
		consent Consent
		old     string
		late    func()
		want    contract.Code
	}{
		"no consent":            {Consent{}, "old", nil, contract.ConfirmationRequired},
		"force":                 {Consent{Force: true}, "old", nil, ""},
		"force, late change":    {Consent{Force: true}, "old", func() { put("out.a", "late one") }, CodeOutputConflict},
		"force, late file":      {Consent{Force: true}, "", func() { put("out.a", "late") }, CodeOutputConflict},
		"force, late removal":   {Consent{Force: true}, "old", func() { _ = os.Remove("out.a") }, ""},
		"yes":                   {Consent{Ask: yes}, "old", nil, ""},
		"yes to the late file":  {Consent{Ask: yes}, "old", func() { put("out.a", "late one") }, ""},
		"no":                    {Consent{Ask: func(string) error { return usage("output", "no") }}, "old", nil, contract.UsageInvalid},
		"change after the yes":  {Consent{Ask: func(path string) error { put(path, "changed"); return nil }}, "old", nil, CodeOutputConflict},
		"new file":              {Consent{}, "", nil, ""},
		"new file, late writer": {Consent{}, "", func() { put("out.a", "late") }, contract.ConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			put("from", "new")
			if tc.old != "" {
				put("out.a", tc.old)
			}
			target := newTarget("out.b", tc.consent, false)
			if tc.late != nil {
				tc.late()
			}
			before, _ := os.ReadFile("out.a")
			files := []file{{"from", "out.a"}}
			_, err := target.check(files, nil)
			if err == nil {
				_, err = target.publish(files)
			}
			var refusal *Refusal
			if tc.want == "" && err != nil || tc.want != "" && (!errors.As(err, &refusal) || refusal.Code != tc.want) {
				t.Fatalf("got %v", err)
			}
			want := "new"
			if tc.want != "" {
				want = string(before)
			}
			if name == "change after the yes" {
				want = "changed"
			}
			if after, err := os.ReadFile("out.a"); err != nil || string(after) != want {
				t.Fatalf("the file holds %q", after)
			}
		})
	}
}

// TestChangeAtTheEnd writes the file between the check and the publication.
func TestChangeAtTheEnd(t *testing.T) {
	t.Chdir(t.TempDir())
	for path, text := range map[string]string{"from": "new", "to": "old"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	target, files := newTarget("to", Consent{Force: true}, false), []file{{"from", "to"}}
	if n, err := target.check(files, nil); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err := os.WriteFile("to", []byte("late work"), 0o600); err != nil {
		t.Fatal(err)
	}
	var refusal *Refusal
	if _, err := target.publish(files); !errors.As(err, &refusal) || refusal.Code != CodeOutputConflict {
		t.Fatalf("got %v", err)
	}
	if data, _ := os.ReadFile("to"); string(data) != "late work" {
		t.Fatalf("the late work is lost: %q", data)
	}
}
