package client

import (
	"errors"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestPrivatePublication(t *testing.T) {
	for _, phase := range []string{"control", "probe", "work", "companion"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			input := dir + "/in.pdf"
			output := dir + "/in.pdf"
			companion := dir + "/in.pdf.~qpdf-orig"
			for _, file := range []string{input, output, companion} {
				if err := os.WriteFile(file, []byte("original"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, err := platform.PrepareOutputs(t.Context(), []string{output, companion})
			if err != nil {
				t.Fatal(err)
			}
			during := ":"
			switch phase {
			case "work":
				during = `echo competing > "` + output + `"`
			case "probe":
				if err := os.WriteFile(output, []byte("competing\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "companion":
				during = `echo competing > "` + companion + `"`
			}
			script := `#!/bin/sh
` + during + `
/bin/cp "$1" "$1.~qpdf-orig"
echo result > "$1"
`
			bin := t.TempDir()
			if err := os.WriteFile(bin+"/qpdf", []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			_, err = NewDirect().Rewrite(ctx, RewriteReq{Input: input, ReplaceInput: true})
			want, second := "original", "original"
			if phase == "control" {
				if err != nil {
					t.Fatal(err)
				}
				want, second = "result\n", "original"
			} else {
				if !errors.Is(err, platform.ErrOutputChanged) {
					t.Fatalf("expected output conflict, got %v", err)
				}
				if phase == "companion" {
					second = "competing\n"
				} else {
					want = "competing\n"
				}
			}
			for path, expected := range map[string]string{output: want, companion: second} {
				if got, err := os.ReadFile(path); err != nil || string(got) != expected {
					t.Errorf("%s: %q, %v, want %q", path, got, err, expected)
				}
			}
		})
	}
}
