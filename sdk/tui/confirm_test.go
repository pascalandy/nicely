package tui

import (
	"io"
	"strings"
	"testing"
)

func TestConfirmAlwaysAcceptsYAndYes(t *testing.T) {
	for _, c := range []struct {
		words, answer string
		want          bool
	}{
		// autoeditor listed yes alone, and five other providers y alone.
		{"yes", "y", true},
		{"y", "yes", true},
		{"y, yes", "  YES ", true},
		{"", "Y", true},
		{"o, oui", "oui", true},
		{"o, oui", "y", true},
		{"y", "n", false},
		{"y", "", false},
		{"y", "yes please", false},
		{"y", "oui", false},
	} {
		got, err := Confirm(t.Context(), strings.NewReader(c.answer+"\n"), io.Discard, true, Confirmation{Question: "Go?", Choices: "[y/N]", Yes: c.words})
		if err != nil || got != c.want {
			t.Errorf("words %q, answer %q: got %v, %v, want %v", c.words, c.answer, got, err, c.want)
		}
	}
}
