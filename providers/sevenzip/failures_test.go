package sevenzip

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/sevenzip/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestFailuresOfTheTool(t *testing.T) {
	say := func(text string) string { return `[ "$1" = l ] || { echo '` + text + `' >&2; exit 2; }` }
	dir := t.TempDir()
	in, archive := put(t, filepath.Join(dir, "in.txt"), "hello"), put(t, filepath.Join(dir, "x.7z"), "archive")
	out := filepath.Join(dir, "out")
	for name, tc := range map[string]struct {
		extra, path string
		args        []string
		want        contract.Code
		exit        contract.ExitCode
	}{
		"password":      {noPassword, "test", []string{archive}, client.CodePasswordRequired, 2},
		"wrong":         {say("ERROR: Wrong password : a.txt"), "test", []string{archive}, client.CodePasswordWrong, 2},
		"not archive":   {say("Cannot open the file as archive"), "test", []string{archive}, client.CodeInvalidArchive, 2},
		"unreadable":    {say("WARNING: errno=13 : Permission denied\nsub/x"), "create", []string{out + ".7z", in}, client.CodePermissionDenied, 2},
		"duplicate":     {say("Duplicate filename on disk:"), "create", []string{out + ".7z", in}, contract.UsageInvalid, 2},
		"checksum":      {say("ERROR: CRC Failed : a.txt"), "verify", []string{archive}, client.CodeChecksumMismatch, 1},
		"below a link":  {say("ERROR: Cannot open output file : errno=20 : Not a directory : x/l/pwn"), "extract", []string{archive, out}, client.CodeUnsafeLink, 2},
		"hard link":     {say("ERROR: Cannot create hard link : errno=2 : No such file or directory : x/h : /etc/passwd"), "extract", []string{archive, out}, client.CodeUnsafeLink, 2},
		"late failure":  {strings.Replace(extracts, "MORE", `/bin/chmod 500 "$d/docs"; echo boom >&2; exit 2;`, 1), "extract", []string{archive, out}, contract.Runtime, 1},
		"more data":     {say("ERROR: There are some data after the end of the payload data : n"), "test", []string{archive}, client.CodeInvalidArchive, 2},
		"cut stream":    {say("ERROR: Unexpected end of data : c"), "test", []string{archive}, client.CodeInvalidArchive, 2},
		"wrong format":  {say("Is not archive"), "test", []string{archive}, client.CodeInvalidArchive, 2},
		"no checksums":  {say("Cannot open the file as [Hash] archive"), "verify", []string{archive}, contract.UsageInvalid, 2},
		"all excluded":  {`[ "$1" != a ] || { printf '\nAdd new data to archive: 0 files, 0 bytes\n'; exit 0; }`, "create", []string{out + ".7z", in}, contract.UsageInvalid, 2},
		"empty folder":  {`[ "$1" != a ] || { printf '\nAdd new data to archive: 1 folder, 0 files, 0 bytes\n'; exit 0; }`, "checksums", []string{out + ".md5", in}, client.CodeEmptyOutput, 2},
		"empty archive": {`[ "$1" != l ] || { printf '\n--\nType = tar\n\n----------\n'; exit 0; }`, "extract", []string{archive, out}, client.CodeEmptyOutput, 2},
		"link":          {say("ERROR: Dangerous link path was ignored : up : ../../etc"), "extract", []string{archive, out}, client.CodeUnsafeLink, 2},
		"unknown":       {say("boom"), "test", []string{archive}, contract.Runtime, 1},
		"drifted list":  {"echo unexpected; exit 0", "list", []string{archive}, contract.Runtime, 1},
		"drifted hash":  {"echo unexpected; exit 0", "hash", []string{in}, contract.Runtime, 1},
		"drifted speed": {"echo unexpected; exit 0", "benchmark", nil, contract.Runtime, 1},
		"drifted i":     {"", "formats", nil, contract.Runtime, 1},
		"lost files":    {`[ "$1" != x ] || exit 0`, "extract", []string{archive, out}, contract.Runtime, 1},
		"short archive": {`if [ "$1" = t ]; then printf '\nEverything is Ok\n\nSize:       2\n'; exit 0; fi`, "create", []string{out + ".7z", in}, contract.Runtime, 1},
		"short entry":   {`if [ "$1" = x ]; then echo hi; exit 0; fi`, "entry", []string{archive, "a.txt", out}, contract.Runtime, 1},
		"delete lied":   {`if [ "$1" = d ]; then printf '\nAdd new data to archive: 0 files, 0 bytes\n'; exit 0; fi`, "delete", []string{archive, "a.txt"}, contract.Runtime, 1},
		"bad link":      {strings.Replace(extracts, "MORE", `/bin/ln -s /etc "$d/abs";`, 1), "extract", []string{archive, out}, client.CodeUnsafeLink, 2},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.extra)
			got := verdict(t, provider.Call{Path: "sevenzip " + tc.path, Args: tc.args, Flags: flags{"force": "true"}, JSON: true})
			if got.Lead != tc.want || got.Exit != tc.exit {
				t.Errorf("got %+v, want %s", got, tc.want)
			}
			entries, err := os.ReadDir(dir)
			if data, readErr := os.ReadFile(archive); err != nil || len(entries) != 2 || readErr != nil || string(data) != "archive" {
				t.Errorf("the failure left files or changed the archive: %v", entries)
			}
		})
	}
}

func TestRemainingCodes(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	archive := put(t, filepath.Join(dir, "x.7z"), "archive")
	tool(t, `if [ "$1" = l ]; then printf '\n--\nType = Split\nVolumes = 2\n--\nType = 7z\n\n----------\nPath = a\nSize = 0\n\n'; exit 0; fi`)
	for path, want := range map[string]contract.Code{"sevenzip delete": client.CodeUnsupportedChange, "sevenzip entry": client.CodeEmptyOutput} {
		got := verdict(t, provider.Call{Path: path, Args: []string{archive, "a", filepath.Join(dir, "o")}, JSON: true})
		if got.Lead != want || got.Exit != contract.ExitUsage {
			t.Errorf("%s: %+v", path, got)
		}
	}
	got := m.Registry().Decide(failed(provider.Call{Printer: printer(t)}, &client.Error{Code: client.CodeOutputConflict, Path: archive}))
	if got.Lead != client.CodeOutputConflict || got.Exit != contract.ExitRuntime {
		t.Errorf("conflict: %+v", got)
	}
}

func TestCancels(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			archive, marker := put(t, filepath.Join(dir, "x.7z"), "archive"), filepath.Join(t.TempDir(), "started")
			tool(t, `if [ "$1" = x ]; then : > "`+marker+`"; exec /bin/sleep 60; fi`)
			call := provider.Call{Path: "sevenzip extract", Args: []string{archive, filepath.Join(dir, "new")}, JSON: true, Printer: printer(t)}
			providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[call.Path](ctx, call)
			})
		})
	}
}
