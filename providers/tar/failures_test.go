package tar

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/tar/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestUnsafeMembers(t *testing.T) {
	const start = "rw-r--r-- 0/0 0 2026-01-02 03:04:05 "
	for name, listing := range map[string]string{
		"absolute":            "-" + start + `"/abs"`,
		"parent":              "-" + start + `"a/../../up"`,
		"device":              "crw-r--r-- 0/0 1,3 2026-01-02 03:04:05 " + `"null"`,
		"absolute link":       "l" + start + `"l" -> "/etc"`,
		"parent link":         "l" + start + `"d/l" -> "../.."`,
		"link through a link": "l" + start + `"a/d" -> ".."` + "\nl" + start + `"a/l" -> "d/.."`,
		"below a link":        "l" + start + `"l" -> "a"` + "\n-" + start + `"l/x"`,
		"hard link outside":   "h" + start + `"h" link to "../x"`,
		"hard link to a link": "l" + start + `"a/l" -> ".."` + "\nh" + start + `"h" link to "a/l"`,
	} {
		t.Run(name, func(t *testing.T) {
			folder(t)
			install(t, "")
			write(t, os.Getenv("FAKE")+"/listing", listing+"\n")
			want := contract.Verdict{Lead: client.CodeUnsafeMember, Exit: contract.ExitUsage}
			providertest.Refuses(t, Provider, callOf(t, "extract a.tar box"), want, "box")
			if name == "absolute" || name == "parent" {
				if _, v, _ := run(t, "compare a.tar box"); v != want {
					t.Errorf("compare: %+v", v)
				}
			}
		})
	}
}

func TestFailuresOfTheRun(t *testing.T) {
	for name, tc := range map[string]struct {
		line, extra string
		want        contract.Verdict
	}{
		"long name":        {"create out a.txt", `echo "$0: a.txt: file name is too long (cannot be split); not dumped" >&2; exit 2`, contract.Verdict{Lead: client.CodeFormatLimit, Exit: contract.ExitUsage}},
		"changed input":    {"create out a.txt", `echo "$0: a.txt: file changed as we read it" >&2; exit 1`, contract.Verdict{Lead: client.CodeInputChanged, Exit: contract.ExitRuntime}},
		"other content":    {"create out a.txt", `echo later > a.txt`, contract.Verdict{Lead: client.CodeInputChanged, Exit: contract.ExitRuntime}},
		"unreadable input": {"create out a.txt", `echo "$0: a.txt: Cannot open: Permission denied" >&2; exit 2`, contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}},
		"skipped socket":   {"create out a.txt", `echo "$0: a.txt: socket ignored" >&2`, contract.Verdict{Lead: client.CodeUnsupportedFile, Exit: contract.ExitUsage}},
		"damaged archive":  {"list a.tar", `echo "$0: Skipping to next header" >&2; exit 2`, contract.Verdict{Lead: client.CodeInvalidArchive, Exit: contract.ExitUsage}},
		"cut in a file":    {"list a.tar", `echo "$0: rmtlseek not stopped at a record boundary" >&2; exit 2`, contract.Verdict{Lead: client.CodeInvalidArchive, Exit: contract.ExitUsage}},
		"unknown failure":  {"create out a.txt", `echo boom >&2; exit 2`, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"cut result":       {"create out a.txt", `printf cut > "$file"; exit 0`, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"no result":        {"create out a.txt", `exit 0`, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"lost member":      {"append a.tar out a.txt", ``, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"other member":     {"extract-file a.tar a.txt out", `printf ALPHA; exit 0`, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}},
		"competing create": {"create out a.txt", `echo other > out`, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
		"competing change": {"create kept a.txt --force", `echo other > new; /bin/mv new kept`, contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
		"competing folder": {"extract a.tar new", `[ "$1" = --extract ] && echo other > new/a.txt`, contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t)
			install(t, tc.extra)
			result(t, archive(t, "alpha", file("a.txt")))
			if out, v, _ := run(t, tc.line); v != tc.want {
				t.Fatalf("%+v %+v", v, out)
			}
			private(t, dir)
			raw, err := os.ReadFile("out")
			if name == "competing create" {
				if string(raw) != "other\n" {
					t.Errorf("the other writer lost its file: %q", raw)
				}
			} else if err == nil {
				t.Errorf("a failed run published %q", raw)
			}
			if raw, _ := os.ReadFile("new/a.txt"); name == "competing folder" && string(raw) != "other\n" {
				t.Errorf("the other writer lost its file: %q", raw)
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, other := range []bool{false, true} {
		folder(t)
		install(t, "")
		if other {
			script := "#!/bin/sh\necho 'bsdtar 3.5.3 - libarchive 3.7.4'\n"
			if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "tar"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
		} else {
			t.Setenv("PATH", t.TempDir())
		}
		for _, line := range []string{"create out a.txt", "append a.tar out a.txt", "extract a.tar new", "extract-file a.tar a.txt out"} {
			providertest.Refuses(t, Provider, callOf(t, line), want, "a.tar", "box")
		}
		for _, line := range []string{"list a.tar", "compare a.tar box"} {
			if _, v, _ := run(t, line); v != want {
				t.Errorf("%s: %+v", line, v)
			}
		}
	}
}

func TestCancel(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, line := range []string{"create out a.txt", "extract a.tar box/new"} {
			dir, marker := folder(t), filepath.Join(t.TempDir(), "started")
			install(t, `[ "$1" = --list ] || { : > '`+marker+`'; exec /bin/sleep 60; }`)
			call := callOf(t, line)
			c := providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{"a.tar", "box"}}
			providertest.Cancels(t, registry(t), c, func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
			private(t, dir)
		}
	}
}
