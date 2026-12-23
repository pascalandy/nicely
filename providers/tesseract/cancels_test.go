package tesseract

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/tesseract/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestCancelsBothSignals(t *testing.T) {
	reg := registry(t)
	printer := testPrinter(t)
	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   contract.Verdict
	}{
		{"sigint", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{"sigterm", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			if err := os.Mkdir(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(dir, "started")
			script := "#!/bin/sh\n" + versionLine + "\n: > \"" + marker + "\"\nexec /bin/sleep 10\n"
			if err := os.WriteFile(filepath.Join(bin, "tesseract"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			input := filepath.Join(dir, "input.png")
			writeFile(t, input, "image bytes")
			c := client.Client{Manifest: manifest}
			providertest.Cancels(t, reg, providertest.CancelCase{
				Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{input},
			}, func(ctx context.Context) contract.Outcome {
				_, err := c.OCR(ctx, provider.Call{Path: "tesseract text", JSON: true, Printer: printer}, client.OCRRequest{
					Input: input, Output: filepath.Join(dir, "out.txt"), Format: client.FormatText, Lang: "eng", PSM: 3,
				})
				var wrapErr *client.WrapOutcomeError
				if errors.As(err, &wrapErr) {
					return wrapErr.Outcome
				}
				return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime}}}
			})
		})
	}
}
