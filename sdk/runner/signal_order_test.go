package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/runner"
)

// family starts 201 children, waits for the middle one, and writes what it saw:
// its own signal, or the end of that child. The process table lists the newest
// child first or last, as the system chooses. So 100 signals keep the parent
// and that child apart in either order, without a delay in the runner.
const family = `
trap 'echo answered >> "$OUT"; exit 0' TERM
for _ in $(seq 100); do sleep 60 & done
sleep 60 & child="$!"
for _ in $(seq 100); do sleep 60 & done
echo ready > "$READY.tmp" && mv "$READY.tmp" "$READY"
wait "$child" 2> /dev/null
echo lost >> "$OUT"
`

// TestStopSignalsAParentBeforeItsChildren proves the order of Cancellation in
// contract.md. Since cfeb881a the children got their signal first. A provider
// that waited for one then ended without its answer, and a shell wrote Killed
// beside the answer of ncly (#676, #756).
func TestStopSignalsAParentBeforeItsChildren(t *testing.T) {
	for _, c := range []struct {
		sig  syscall.Signal
		want string
	}{
		{syscall.SIGTERM, "answered\n"},
		{syscall.SIGKILL, ""},
	} {
		t.Run(c.sig.String(), func(t *testing.T) {
			for round := range 3 {
				dir := t.TempDir()
				out, ready := filepath.Join(dir, "out"), filepath.Join(dir, "ready")
				cmd := exec.Command("/bin/sh", "-c", family)
				cmd.Env = append(os.Environ(), "OUT="+out, "READY="+ready)
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				exited := make(chan struct{})
				go func() {
					_ = cmd.Wait()
					close(exited)
				}()
				for _, err := os.Stat(ready); err != nil; _, err = os.Stat(ready) {
					select {
					case <-exited:
						t.Fatal("the program ended before its signal")
					case <-time.After(10 * time.Millisecond):
					}
				}
				runner.Stop(c.sig)
				<-exited
				got, err := os.ReadFile(out)
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if string(got) != c.want {
					t.Errorf("round %d: the program wrote %q, want %q", round, got, c.want)
				}
			}
		})
	}
}
