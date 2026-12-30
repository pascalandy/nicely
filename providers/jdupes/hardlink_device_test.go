package jdupes

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/jdupes/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

type fakeDeviceFileInfo struct {
	os.FileInfo
	stat syscall.Stat_t
}

func (f fakeDeviceFileInfo) Sys() any { return &f.stat }

func TestHardlinkCrossDeviceRefusal(t *testing.T) {
	fixture(t)
	aInfo, bInfo := stat(t, "tree/a"), stat(t, "tree/b")
	bStat := *bInfo.Sys().(*syscall.Stat_t)
	bStat.Dev = aInfo.Sys().(*syscall.Stat_t).Dev + 1
	c := client.Client{
		Folders: []string{"tree"},
		Files: map[string]os.FileInfo{
			"tree/a": aInfo,
			"tree/b": fakeDeviceFileInfo{FileInfo: bInfo, stat: bStat},
		},
	}
	m := client.Matches{Groups: [][]string{{"tree/a", "tree/b"}}, Duplicates: 1, Bytes: 3}

	modes := []struct {
		name  string
		flags map[string]string
	}{
		{"dry-run", map[string]string{"dry-run": "true"}},
		{"no-force", map[string]string{}},
		{"force", map[string]string{"force": "true"}},
	}
	for _, mode := range modes {
		for _, jsonMode := range []bool{false, true} {
			call := invocation(t, "hardlink", "tree")
			call.JSON = jsonMode
			for k, v := range mode.flags {
				call.Flags[k] = v
			}
			var stdout bytes.Buffer
			call.Stdout = &stdout
			out := change(t.Context(), call, c, m)
			if got := registry(t).Decide(out); got.Lead != contract.UsageInvalid || got.Exit != contract.ExitUsage {
				t.Fatalf("%s json=%t: got %+v", mode.name, jsonMode, got)
			}
			if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Hint, "--one-file-system") {
				t.Fatalf("%s json=%t: missing --one-file-system hint: %+v", mode.name, jsonMode, out.Errors)
			}
			if stdout.Len() != 0 {
				t.Fatalf("%s json=%t: leaked stdout %q", mode.name, jsonMode, stdout.String())
			}
			if !os.SameFile(aInfo, stat(t, "tree/a")) || !os.SameFile(bInfo, stat(t, "tree/b")) || os.SameFile(stat(t, "tree/a"), stat(t, "tree/b")) {
				t.Fatalf("%s json=%t: files changed on disk", mode.name, jsonMode)
			}
			for _, p := range []string{"tree/a", "tree/b"} {
				data, err := os.ReadFile(p)
				if err != nil || string(data) != "abc" {
					t.Fatalf("%s json=%t: %s content altered: %v %q", mode.name, jsonMode, p, err, string(data))
				}
			}
		}
	}
}
