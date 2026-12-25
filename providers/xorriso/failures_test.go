package xorriso

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/xorriso/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		line string
		code contract.Code
	}{
		{"create out absent", client.CodeFileNotFound},
		{"add absent.iso out new.txt", client.CodeFileNotFound},
		{"create out secret", client.CodePermissionDenied},
		{"mkdir secret out /k", client.CodePermissionDenied},
		{"mkdir /dev/null out /k", client.CodeDeviceRefused},
		{"mkdir stdio:/dev/sr0 out /k", client.CodeDeviceRefused},
		{"mkdir drive out /k", client.CodeDeviceRefused},
		{"create /dev/out src", client.CodeDeviceRefused},
		{"create drive src --force", client.CodeDeviceRefused},
		{"add one.iso out drive", client.CodeDeviceRefused},
		{"extract one.iso /dev/shm", client.CodeDeviceRefused},
		{"paste one.iso /a.txt drive out 0", client.CodeDeviceRefused},
		{"mkdir junk.iso out /k", client.CodeInvalidImage},
		{"extract cut.iso new", client.CodeInvalidImage},
		{"remove one.iso out /absent", client.CodeEntryNotFound},
		{"extract-file one.iso /absent out", client.CodeEntryNotFound},
		{"mkdir one.iso out /d", client.CodeEntryExists},
		{"add one.iso out src/a.txt", client.CodeEntryExists},
		{"clone one.iso out /a.txt /d", client.CodeEntryExists},
		{"revert-session one.iso out 7", client.CodeSessionNotFound},
		{"create out pipe", client.CodeUnsupportedFile},
		{"extract one.iso box", client.CodeOutputExists},
		{"extract-boot one.iso new", client.CodeNoBootData},
		{"create kept src", contract.ConfirmationRequired},
		{"mkdir one.iso one.iso /k", contract.ConfirmationRequired},
		{"extract-file one.iso /a.txt kept", contract.ConfirmationRequired},
		{"create src/out src", contract.UsageInvalid},
		{"create new.txt new.txt --force", contract.UsageInvalid},
		{"create absent/out src", contract.UsageInvalid},
		{"mkdir box out /k", contract.UsageInvalid},
		{"mkdir one.iso out /../k", contract.UsageInvalid},
		{"mkdir one.iso out /a.txt/k", contract.UsageInvalid},
		{"move one.iso out /d /d/e", contract.UsageInvalid},
		{"remove one.iso out /", contract.UsageInvalid},
		{"set one.iso out /a.txt", contract.UsageInvalid},
		{"set one.iso out /a.txt --mode=999", contract.UsageInvalid},
		{"set one.iso out /a.txt --acl=junk", contract.UsageInvalid},
		{"set one.iso out /a.txt --xattr=junk", contract.UsageInvalid},
		{"set one.iso out /a.txt --xattr=user.k=:end-of-list:", contract.UsageInvalid},
		{"set one.iso out /a.txt --modified=today", contract.UsageInvalid},
		{"mkisofs out src --boot-image=a.txt", contract.UsageInvalid},
		{"set-boot one.iso out /a.txt", contract.UsageInvalid},
		{"label one.iso out", contract.UsageInvalid},
		{"label one.iso out --volume-id=" + strings.Repeat("x", 33), contract.UsageInvalid},
		{"append-partition one.iso out new.txt 9 0xef", contract.UsageInvalid},
		{"append-partition one.iso out new.txt 2 ef", contract.UsageInvalid},
		{"add-bytes one.iso out digits 8 3 /part", contract.UsageInvalid},
		{"extract-bytes one.iso /a.txt 0 6 out", contract.UsageInvalid},
		{"extract-file one.iso /d out", contract.UsageInvalid},
		{"extract one.iso new /a.txt", contract.UsageInvalid},
		{"extract one.iso absent/new", contract.UsageInvalid},
		{"paste one.iso /a.txt digits out 11", contract.UsageInvalid},
		{"extract-file one.iso /a.txt one.iso --force", contract.UsageInvalid},
	} {
		t.Run(tc.line, func(t *testing.T) {
			dir := workspace(t)
			install(t, "")
			// The folder snapshot reads each file, so it cannot hold the special ones.
			paths := []string{dir}
			if strings.Contains(tc.line, "secret") || strings.Contains(tc.line, "pipe") {
				special(t)
				paths = []string{filepath.Join(dir, "one.iso"), filepath.Join(dir, "box")}
			}
			providertest.Refuses(t, Provider, callOf(t, tc.line), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, paths...)
		})
	}
}

func TestReadRefusals(t *testing.T) {
	workspace(t)
	install(t, "")
	for line, want := range map[string]contract.Code{
		"info /dev/null": client.CodeDeviceRefused, "check drive": client.CodeDeviceRefused, "check junk.iso": client.CodeInvalidImage,
		"list one.iso /absent": client.CodeEntryNotFound, "compare one.iso drive": client.CodeDeviceRefused, "compare one.iso absent": client.CodeFileNotFound,
		"list one.iso / --session=0": contract.UsageInvalid, "mount-command one.iso /dev/shm": client.CodeDeviceRefused,
	} {
		if _, v, _ := run(t, line); v.Lead != want || v.Exit != contract.ExitUsage {
			t.Errorf("%s: %+v", line, v)
		}
	}
}

func TestEntries(t *testing.T) {
	for name, tc := range map[string]struct {
		entry entry
		line  string
		code  contract.Code
	}{
		"absolute link": {link("/l", "/etc"), "extract one.iso new", client.CodeUnsafeEntry},
		"parent link":   {link("/l", "../x"), "extract one.iso new", client.CodeUnsafeEntry},
		"winding link":  {link("/l", "d/../.."), "extract one.iso new", client.CodeUnsafeEntry},
		"device":        {entry{"crw-r--r--", "/null", ""}, "extract one.iso new", client.CodeUnsafeEntry},
		"parent name":   {file("/..", "x"), "extract one.iso new", client.CodeUnsafeEntry},
		"empty file":    {file("/empty", ""), "extract-file one.iso /empty out", client.CodeEmptyOutput},
	} {
		t.Run(name, func(t *testing.T) {
			workspace(t)
			install(t, "")
			write(t, "one.iso", image(t, "old", with(tc.entry), nil))
			providertest.Refuses(t, Provider, callOf(t, tc.line), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, "one.iso", "box")
		})
	}
}

func TestFailuresOfTheRun(t *testing.T) {
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	const onWrite = `case "$*" in *-commit*) `
	for name, tc := range map[string]struct {
		line, extra string
		result      []entry
		want        contract.Verdict
	}{
		"unknown failure":  {"mkdir one.iso out /k", onWrite + `echo boom >&2; exit 5;; esac`, with(folder("/k")), runtime},
		"no change":        {"mkdir one.iso out /k", ``, tree, runtime},
		"another change":   {"mkdir one.iso out /k", ``, append(without("/a.txt"), folder("/k"), file("/a.txt", "ALPHA")), runtime},
		"another entry":    {"mkdir one.iso out /k", ``, with(folder("/k"), file("/z", "z")), runtime},
		"lost entry":       {"mkdir one.iso out /k", ``, append(without("/s"), folder("/k")), runtime},
		"cut result":       {"mkdir one.iso out /k", onWrite + `printf cut > "$FAKE/result.iso";; esac`, tree, runtime},
		"changed input":    {"create out src", ``, append(without("/a.txt"), file("/a.txt", "later")), contract.Verdict{Lead: client.CodeInputChanged, Exit: contract.ExitRuntime}},
		"competing create": {"mkdir one.iso out /k", onWrite + `echo other > out;; esac`, with(folder("/k")), contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
		"competing change": {"mkdir one.iso kept /k --force", onWrite + `echo other > new; /bin/mv new kept;; esac`, with(folder("/k")), contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
		"competing folder": {"extract one.iso new", `case "$*" in *-extract*) echo other > new/a.txt;; esac`, tree, contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := workspace(t)
			install(t, tc.extra)
			result(t, tc.result, nil)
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
				t.Errorf("a failed run published %d bytes", len(raw))
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	workspace(t)
	t.Setenv("PATH", t.TempDir())
	for _, line := range []string{"create out src", "mkdir one.iso out /k", "append-session one.iso out new.txt", "extract one.iso new", "extract-file one.iso /a.txt out", "paste one.iso /a.txt digits out 1"} {
		providertest.Refuses(t, Provider, callOf(t, line), want, "one.iso", "box", "digits")
	}
	for _, line := range []string{"info one.iso", "check one.iso", "compare one.iso src", "mount-command one.iso /mnt/x"} {
		if _, v, _ := run(t, line); v != want {
			t.Errorf("%s: %+v", line, v)
		}
	}
}

func TestCancel(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		for _, line := range []string{"mkdir one.iso out /k", "extract one.iso box/new"} {
			dir, marker := workspace(t), filepath.Join(t.TempDir(), "started")
			install(t, `case "$*" in *-commit*|*-extract*) : > '`+marker+`'; exec /bin/sleep 60;; esac`)
			call := callOf(t, line)
			c := providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{"one.iso", "box"}}
			providertest.Cancels(t, registry(t), c, func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
			private(t, dir)
		}
	}
}
