package client

import (
	"context"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func TestBudget(t *testing.T) {
	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   contract.Code
	}{{"expired", 0, contract.Runtime}, {"interrupt", syscall.SIGINT, contract.Interrupted}, {"terminate", syscall.SIGTERM, contract.Terminated}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			b := budget{deadline: time.Now().Add(-time.Second)}
			if tc.signal != 0 {
				cancel(runner.SignalCause{Signal: tc.signal})
			}
			check := func(mode string, out *contract.Outcome) {
				t.Helper()
				if out == nil || (contract.Manifest{}).Registry().Decide(*out).Lead != tc.want {
					t.Fatalf("%s: got %+v, want %s", mode, out, tc.want)
				}
			}
			for mode := range modes {
				call := provider.Call{Path: "languagetool " + mode}
				if mode != "languages" {
					call.Args = []string{"input"}
				}
				_, out := b.read(ctx, call, nil)
				check(mode, out)
				if mode == "tree" || mode == "lines" {
					in := inputs{path: "input", files: []string{"input"}, text: "text"}
					_, out = in.batch(ctx, b, call, wrap.Program{}, mode)
					check(mode, out)
				}
			}
		})
	}
}

func TestRemainingBudget(t *testing.T) {
	b := budget{deadline: time.Now().Add(time.Minute)}
	before := time.Until(b.deadline)
	left, out := b.remaining(t.Context(), provider.Call{}, "")
	if out != nil || left > before || left < time.Until(b.deadline) {
		t.Fatalf("remaining %v, outcome %+v", left, out)
	}
}
