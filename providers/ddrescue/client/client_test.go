package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestParseMap(t *testing.T) {
	blocks, err := parseMap([]byte("# Mapfile\n  # more\n0x00000C00     +               1\n#  pos size\n0x0 0x400 +\n0x400 02000 + # joined\n0x800 1024 -\r\n0xC00 0x10 ?"))
	want := []Block{{Range{0, 0x800}, '+'}, {Range{0x800, 0xC00}, '-'}, {Range{0xC00, 0xC10}, '?'}}
	if err != nil || !reflect.DeepEqual(blocks, want) {
		t.Fatalf("%v %v", blocks, err)
	}
	for _, text := range []string{
		"0 +\n0 8 +\n",
		"0 + 1\n9 8 +\n",
		"0 + 2147483647\n0 512 +\n",
		"0 + +1\n0 512 +\n",
		"0 + 09\n0 512 +\n",
		"\t# tabbed comment\n0\t+\t1\r\n0\t512\v+\f\r\n",
	} {
		if _, err := parseMap([]byte(text)); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
	for _, text := range []string{
		"", "# only\n", "0 + 1\n", "0 ! 1\n0 8 +\n", "0 + 0\n0 8 +\n", "0 + -1\n0 8 +\n", "0 + 2147483648\n0 512 +\n", "0 + 0x1\n0 512 +\n", "0 + 1_000\n0 512 +\n",
		"0 + 1\n0\u00a0512 +\n", "0\u00a0+ 1\n0 512 +\n", "\u00a0# comment\n0 + 1\n0 512 +\n", "0 + 1\n0\u0085512 +\n", "0 + 1\u00a0\n0 512 +\n", "0 + 1\n0 512 +\u00a0\n",
		"x + 1\n0 8 +\n", "0 + 1 1\n0 8 +\n", "0\n0 8 +\n",
		"0 + 1\n0 8\n", "0 + 1\n0 8 ++\n", "0 + 1\n0 8 x\n", "0 + 1\n0 0 +\n", "0 + 1\n-1 8 +\n", "0 + 1\n0 0b1 +\n", "0 + 1\n0 0o7 +\n", "0 + 1\n0 09 +\n",
		"0 + 1\n0 8 +\n9 8 -\n", "0 + 1\n0 8 +\n7 8 -\n", "0 + 1\n9223372036854775807 1 +\n", "0 + 1\n0 9223372036854775808 +\n",
	} {
		if blocks, err := parseMap([]byte(text)); err == nil {
			t.Errorf("%q gives %v", text, blocks)
		}
	}
}

func TestCleanMap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.map")
	raw := strings.Join([]string{
		"# Mapfile. Created by GNU ddrescue version 1.30",
		"# Command line: ddrescue -- /private/line",
		"end /private/out /private/out.map",
		"# Start time:   2026-12-30 13:35:58",
		"# Current time: 2026-12-30 13:35:59",
		"# Finished",
		"# current_pos  current_status  current_pass",
		"0x00000000     +               1",
		"#      pos        size  status",
		"0x00000000  0x00000200  +",
		"0x00000200  0x00000200  -",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	blocks, err := cleanMap(path)
	if err != nil {
		t.Fatal(err)
	}
	wantBlocks := []Block{{Range{0, 0x200}, '+'}, {Range{0x200, 0x400}, '-'}}
	if !reflect.DeepEqual(blocks, wantBlocks) {
		t.Fatalf("blocks = %v, want %v", blocks, wantBlocks)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantText := strings.Join([]string{
		"# Mapfile. Created by GNU ddrescue version 1.30",
		"# Finished",
		"# current_pos  current_status  current_pass",
		"0x00000000     +               1",
		"#      pos        size  status",
		"0x00000000  0x00000200  +",
		"0x00000200  0x00000200  -",
		"",
	}, "\n")
	if string(got) != wantText {
		t.Fatalf("cleaned map =\n%s\nwant =\n%s", got, wantText)
	}
}

func TestRanges(t *testing.T) {
	a := []Range{{0, 10}, {20, 30}, {40, 50}}
	b := []Range{{5, 25}, {30, 40}, {45, 46}}
	if got := intersect(a, b); !reflect.DeepEqual(got, []Range{{5, 10}, {20, 25}, {45, 46}}) {
		t.Errorf("%v", got)
	}
	if got := subtract(a, b); !reflect.DeepEqual(got, []Range{{0, 5}, {25, 30}, {40, 45}, {46, 50}}) {
		t.Errorf("%v", got)
	}
	if got := subtract(a, nil); !reflect.DeepEqual(got, a) {
		t.Errorf("%v", got)
	}
}

type badDisk struct{}

func (badDisk) ReadAt([]byte, int64) (int, error) { return 0, syscall.EIO }

func TestCompare(t *testing.T) {
	base := bytes.Repeat([]byte("old "), 40_000)
	fresh := bytes.Repeat([]byte("n"), 100_000)
	pieces := []piece{copied(Range{10, 20}, bytes.NewReader(fresh), 0), copied(Range{60_000, 140_000}, bytes.NewReader(fresh), 5), copied(Range{170_000, 170_001}, bytes.NewReader(fresh), 0)}
	want := append(bytes.Clone(base), make([]byte, 10_001)...)
	copy(want[10:20], fresh)
	copy(want[60_000:140_000], fresh)
	want[170_000] = 'n'
	check := func(data []byte) error {
		return compare(bytes.NewReader(data), int64(len(want)), bytes.NewReader(base), pieces)
	}
	if err := check(want); err != nil {
		t.Fatal(err)
	}
	for _, at := range []int{0, 15, 20, 59_999, 60_000, 65_536, 139_999, 140_000, 165_000, 170_000} {
		wrong := bytes.Clone(want)
		wrong[at] ^= 1
		if check(wrong) == nil {
			t.Errorf("a wrong byte %d passes", at)
		}
	}
	if check(want[:len(want)-1]) == nil || check(append(want, 0)) == nil {
		t.Error("a wrong size passes")
	}
	if err := compare(strings.NewReader("saved"), 5, nil, []piece{copied(Range{0, 5}, badDisk{}, 0)}); err != nil {
		t.Errorf("a second read that fails on a bad disk: %v", err)
	}
	if compare(strings.NewReader("saved"), 5, nil, []piece{copied(Range{0, 5}, strings.NewReader("sav"), 0)}) == nil {
		t.Error("a cut input passes")
	}
}

// TestFilled follows the answers of ddrescue in sources/ddrescue-experiments.txt.
func TestFilled(t *testing.T) {
	buf := make([]byte, 72)
	p := filled(Range{0x800, 0xC00}, []byte("BAD-SECTOR "), true, 0x800, '-')
	if err := p.read(buf, 0); err != nil || string(buf) != "\n# position 0x00000800 sector 0x00000004 status - CTOR BAD-SECTOR BAD-SE" {
		t.Errorf("%q %v", buf, err)
	}
	if err := p.read(buf, 520); err != nil || !strings.HasPrefix(string(buf), "ion 0x00000A00 sector 0x00000005 status - AD-SECTOR ") {
		t.Errorf("%q %v", buf, err)
	}
	for size, want := range map[int64]string{1: "\x00", 3: "\n#\x00", 49: "\n# position 0x00000000 sector 0x00000000 status \x00", 50: "\n# position 0x00000000 sector 0x00000000 status - ", 51: "\n# position 0x00000000 sector 0x00000000 status - c"} {
		short := make([]byte, size)
		if err := filled(Range{0, size}, []byte("abc"), true, 0, '-').read(short, 0); err != nil || string(short) != want {
			t.Errorf("%d: %q %v", size, short, err)
		}
	}
	p = filled(Range{100, 200_100}, []byte("BAD-SECTOR "), false, 100, '-')
	if err := p.read(buf[:14], chunk-3); err != nil || string(buf[3:14]) != "BAD-SECTOR " || string(buf[:3]) == "BAD" {
		t.Errorf("%q %v", buf[:14], err)
	}
}

var testManifest = []byte(`
format_version = 1
contract_version = 1
domain = "ddrescue"

[programs.ddrescue]
version = "1.30"

[[commands]]
path = "ddrescue"
summary = "ddrescue.summary"

[[commands]]
path = "ddrescue copy"
summary = "ddrescue.command.copy"
effects = { user_writes = true, network = false, paid = false }
modes = { dry_run = true }
requires = { bins = ["ddrescue"] }
`)

func TestCancellation(t *testing.T) {
	m, err := contract.ParseManifest(testManifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		dir := t.TempDir()
		bin, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		script := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 'GNU ddrescue 1.30'; exit 0; }\n: > '" + marker + "'\nexec /bin/sleep 10\n"
		if err := os.WriteFile(filepath.Join(bin, "ddrescue"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		file := func(name string) string { return filepath.Join(dir, name) }
		for name, text := range map[string]string{"in": "data", "image": "dat", "map": "0 + 1\n0 3 +\n"} {
			if err := os.WriteFile(file(name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		outcome := func(err error) contract.Outcome {
			var stopped *OutcomeError
			if errors.As(err, &stopped) {
				return stopped.Outcome
			}
			return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime}}}
		}
		c := Client{Manifest: testManifest, Call: provider.Call{Path: "ddrescue copy", JSON: true}, Input: "damaged.img"}
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			_, err := c.Rescue(ctx, RescueRequest{Input: file("in"), Image: file("image"), Map: file("map"), Area: Area{OutputPosition: -1}, Resume: true, Allowed: []string{file("image"), file("map")}})
			// A signal also ends the copy of a large file outside ddrescue.
			if _, late := io.Copy(io.Discard, stoppable{ctx, c, strings.NewReader("data")}); m.Registry().Decide(outcome(late)) != want {
				t.Errorf("a late signal gives %v", late)
			}
			stopped := outcome(err)
			if len(stopped.Errors) != 1 || !strings.Contains(stopped.Errors[0].Message, "damaged.img") {
				t.Errorf("the answer does not name the input: %+v", stopped)
			}
			return stopped
		})
	}
}
