package duf

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/duf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const probe = `if [ "$1" = "--version" ]; then echo "duf 0.9.1"; exit 0; fi
`

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// fake installs a duf that answers the version probe, then runs script.
func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "duf"), []byte("#!/bin/sh\n"+probe+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// answers installs a duf that prints table, or the JSON of mounts for -json.
// It keeps the words of the table call in the file that answers returns.
func answers(t *testing.T, table string, mounts ...client.Mount) string {
	t.Helper()
	dir := t.TempDir()
	list, err := json.Marshal(mounts)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"table": table, "json": string(list)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake(t, `if [ "$1" = "-json" ]; then exec /bin/cat "`+dir+`/json"; fi
printf '%s\n' "$@" > "`+dir+`/seen"
exec /bin/cat "`+dir+`/table"`)
	return filepath.Join(dir, "seen")
}

func mount(point, kind, device string) client.Mount {
	return client.Mount{
		Device: device, Group: "special", MountPoint: point, Type: kind, Options: "rw,nosuid",
		Total: 1000, Used: 345, Free: 600, Inodes: 10, InodesUsed: 4, InodesFree: 6, Blocks: 1, BlockSize: 1000,
	}
}

// table draws one group as duf does.
func table(rows ...string) string {
	return "+----+\n| 9 special devices |\n+----+\n| MOUNTED ON | TYPE | FILESYSTEM |\n+----+\n" + strings.Join(rows, "\n") + "\n+----+\n"
}

func run(call provider.Call) contract.Outcome {
	return Provider.Handlers[call.Path](context.Background(), call)
}

func data(t *testing.T, call provider.Call) fields {
	t.Helper()
	call.Printer, call.JSON = testPrinter(t), true
	out := run(call)
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	return out.Data.(fields)
}

func points(got fields) string {
	names := []string{}
	for _, entry := range got["filesystems"].([]fields) {
		names = append(names, entry["mount_point"].(string))
	}
	return strings.Join(names, " ")
}

func refuses(t *testing.T, call provider.Call, want contract.Verdict) {
	t.Helper()
	call.Printer, call.JSON = testPrinter(t), true
	if got := registry(t).Decide(run(call)); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for path := range Provider.Handlers {
		refuses(t, provider.Call{Path: path}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	missing := contract.Verdict{Lead: client.CodePathNotFound, Exit: contract.ExitUsage}
	denied := contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}
	list := func(flags map[string]string, args ...string) provider.Call {
		return provider.Call{Path: "duf list", Args: args, Flags: flags}
	}
	filter := func(name, value string) provider.Call {
		return provider.Call{Path: "duf inodes", Lists: map[string][]string{name: {value}}}
	}
	for _, tc := range []struct {
		name, script string
		call         provider.Call
		want         contract.Verdict
	}{
		{"missing path", "exit 9", list(nil, filepath.Join(dir, "nope")), missing},
		{"missing parent then dots", "exit 9", list(nil, filepath.Join(dir, "nope")+"/.."), missing},
		{"zero results", "exit 9", list(map[string]string{"max-results": "0"}), usage},
		{"too many results", "exit 9", list(map[string]string{"max-results": "100001"}), usage},
		{"empty type", "exit 9", filter("only-fs", ""), usage},
		{"empty mount point", "exit 9", filter("hide-mp", " "), usage},
		{"two types in one value", "exit 9", filter("hide-fs", "tmpfs,proc"), usage},
		{"path gone during the call", "echo 'lstat /x: no such file or directory'; exit 1", list(nil), missing},
		{"path closed during the call", "echo 'lstat /x: permission denied'; exit 1", list(nil), denied},
		{"unknown failure", "echo boom; exit 1", list(nil), failed},
		{"unknown table", "echo boom", list(nil), failed},
		{"unknown failure of mounts", "echo boom; exit 1", provider.Call{Path: "duf mounts"}, failed},
		{"empty JSON", "exit 0", provider.Call{Path: "duf mounts"}, failed},
		{"truncated JSON", `echo '[{"device": "a"'`, provider.Call{Path: "duf mounts"}, failed},
		{"entry without numbers", `echo '[{"device": "a", "mount_point": "/"}]'`, provider.Call{Path: "duf mounts"}, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			refuses(t, tc.call, tc.want)
		})
	}
}

func TestUnreadablePath(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	fake(t, "exit 9")
	closed := filepath.Join(t.TempDir(), "closed")
	if err := os.Mkdir(closed, 0o000); err != nil {
		t.Fatal(err)
	}
	refuses(t, provider.Call{Path: "duf list", Args: []string{closed + "/in"}}, contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage})
}

func TestUnreadableMountIsReported(t *testing.T) {
	fake(t, `if [ "$1" = "-json" ]; then echo "[]"; else echo "/x/y: permission denied" >&2; fi`)
	if got := data(t, provider.Call{Path: "duf mounts"}); got["unreadable"] != 1 || got["count"] != 0 {
		t.Fatalf("got %+v", got)
	}
	var stdout bytes.Buffer
	out := run(provider.Call{Path: "duf list", Printer: testPrinter(t), Stdout: &stdout})
	if got := out.Data.(fields); got["unreadable"] != 1 || got["count"] != 0 {
		t.Fatalf("got %+v", got)
	}
	want := "Filesystems: 0\nLeft out, because duf could not read it: 1\n/x/y: permission denied\nNo filesystem to show."
	if !strings.HasPrefix(stdout.String(), want) {
		t.Fatalf("stdout %q", stdout.String())
	}
}

func TestHumanOutput(t *testing.T) {
	answers(t, table("| /a\x1b[31m | tmpfs | t |"), mount("/a\x1b[31m", "tmpfs", "t"))
	for path, want := range map[string]string{
		"duf list":   "\"/a\\x1b[31m\"  34.5%  345 B of 1 kB used, 600 B available  tmpfs  t\nFilesystems: 1\n",
		"duf inodes": "\"/a\\x1b[31m\"  40%  4 of 10 used, 6 available  tmpfs  t\nFilesystems: 1\n",
		"duf mounts": "\"/a\\x1b[31m\"  tmpfs  special  t  rw,nosuid\nFilesystems: 1\n",
	} {
		var stdout bytes.Buffer
		run(provider.Call{Path: path, Printer: testPrinter(t), Stdout: &stdout})
		if stdout.String() != want {
			t.Errorf("%s: got %q, want %q", path, stdout.String(), want)
		}
	}
}

func TestCancellation(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.signal.String(), func(t *testing.T) {
			_ = os.Remove(marker)
			fake(t, `: > "`+marker+`"
exec /bin/sleep 10
`)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers["duf list"](ctx, provider.Call{Path: "duf list", JSON: true, Printer: testPrinter(t)})
			})
		})
	}
}
