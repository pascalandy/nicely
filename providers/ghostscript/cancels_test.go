package ghostscript

import (
	"context"
	"errors"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/ghostscript/client"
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
			marker := filepath.Join(dir, "started")
			installFakeGS(t, `: > "`+marker+`"
exec /bin/sleep 10`)
			input := pdfInput(t, dir)
			out := filepath.Join(dir, "out.png")
			c := client.Client{Manifest: manifest}
			providertest.Cancels(t, reg, providertest.CancelCase{
				Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{input},
			}, func(ctx context.Context) contract.Outcome {
				_, err := c.Render(ctx, provider.Call{Path: "ghostscript render-page", JSON: true, Printer: printer}, client.RenderRequest{
					Input: input, Output: out, Format: client.FormatPNG, Page: 1, Resolution: client.DefaultResolution,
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
