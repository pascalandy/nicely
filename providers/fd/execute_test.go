package fd

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/fd/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestCommandFailure gives each match its own verdict. The fake reads the exact name after "--".
func TestCommandFailure(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "bad"), "")
	write(t, filepath.Join(dir, "good"), "")
	fake(t, `for last; do :; done
case " $* " in *" --exec"*) echo "ran $last"; [ "$last" != bad ]; exit;; esac
printf '`+dir+`/good\0`+dir+`/bad\0'`)
	call := provider.Call{Path: "fd exec", Args: []string{"/bin/sh"}, Lists: map[string][]string{"path": {dir}}, Printer: testPrinter(t), JSON: true}
	out := run(call)
	if v := registry(t).Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
	if len(out.Results) != 2 || len(out.Results[0].Errors) != 1 || out.Results[0].Errors[0].Code != client.CodeCommandFailed || len(out.Results[1].Errors) != 0 {
		t.Fatalf("got %+v", out.Results)
	}
	if got := out.Results[1].Data.(fields); got["stdout"] != "ran good\n" {
		t.Fatalf("got %+v", got)
	}
	call.Path = "fd exec-batch"
	fake(t, `case " $* " in *" --exec-batch "*) echo partial; exit 1;; esac
printf '`+dir+`/good\0'`)
	out = run(call)
	if v := registry(t).Decide(out); v.Lead != client.CodeCommandFailed || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
	if out.Data.(fields)["stdout"] != "partial\n" {
		t.Fatalf("got %+v", out.Data)
	}
}

func TestCancellation(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "started")
	kept := filepath.Join(dir, "kept")
	write(t, kept, "kept")
	slow := `: > "` + marker + `"
exec /bin/sleep 10
`
	for _, tc := range []struct{ path, script string }{
		{"fd find", slow},
		{"fd exec", `case " $* " in *" --exec "*) ` + slow + `;; esac
printf '` + kept + `\0'`},
	} {
		for _, sig := range []struct {
			signal syscall.Signal
			want   contract.Verdict
		}{
			{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
			{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
		} {
			t.Run(tc.path+" "+sig.signal.String(), func(t *testing.T) {
				_ = os.Remove(marker)
				fake(t, tc.script)
				providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig.signal, Want: sig.want, Paths: []string{kept}}, func(ctx context.Context) contract.Outcome {
					call := provider.Call{Path: tc.path, JSON: true, Printer: testPrinter(t)}
					if tc.path == "fd exec" {
						call.Args = []string{"/bin/sh"}
					}
					return Provider.Handlers[tc.path](ctx, call)
				})
			})
		}
	}
}
