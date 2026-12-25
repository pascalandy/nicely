package pngquant

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusesInBothModes(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	raw := source(t, 3)
	in, out := write(t, at("in.png"), raw), at("out.png")
	occupied, text := write(t, at("old.png"), []byte("keep")), write(t, at("text.png"), []byte("hello"))
	cut := write(t, at("cut.png"), raw[:len(raw)-4])
	empty := write(t, at("empty.png"), nil)
	long := bytes.Clone(raw)
	long[8+25] = 0x7f // The length of the second chunk passes the end of the file.
	size := write(t, at("size.png"), long)
	animated := write(t, at("animated.png"), with(raw, "acTL", make([]byte, 8)))
	fifo := filepath.Join(t.TempDir(), "fifo") // The helper cannot protect a folder that holds a FIFO.
	if err := errors.Join(os.Mkdir(at("folder"), 0o700), os.Symlink("old.png", at("link.png")), syscall.Mkfifo(fifo, 0o600)); err != nil {
		t.Fatal(err)
	}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	image := contract.Verdict{Lead: "PNGQUANT_INVALID_IMAGE", Exit: contract.ExitUsage}
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	force := map[string]string{"force": "true"}
	good := small(t, 3, 4)
	for _, tc := range []struct {
		name, script string
		made         []byte
		flags        map[string]string
		args         []string
		want         contract.Verdict
	}{
		{"missing input", save, good, nil, []string{at("none.png"), out}, usage},
		{"folder input", save, good, nil, []string{dir, out}, usage},
		{"fifo input", save, good, nil, []string{fifo, out}, usage},
		{"same path", save, good, force, []string{in, in}, usage},
		{"missing parent", save, good, nil, []string{in, dir + "/none/../out.png"}, usage},
		{"folder output", save, good, force, []string{in, at("folder")}, usage},
		{"link output", save, good, force, []string{in, at("link.png")}, usage},
		{"output of another type", save, good, nil, []string{in, at("out.jpg")}, usage},
		{"few colors", save, good, map[string]string{"colors": "1"}, []string{in, out}, usage},
		{"many colors", save, good, map[string]string{"colors": "257"}, []string{in, out}, usage},
		{"low quality", save, good, map[string]string{"min-quality": "-1"}, []string{in, out}, usage},
		{"high quality", save, good, map[string]string{"max-quality": "101"}, []string{in, out}, usage},
		{"crossed quality", save, good, map[string]string{"min-quality": "60", "max-quality": "50"}, []string{in, out}, usage},
		{"low speed", save, good, map[string]string{"speed": "0"}, []string{in, out}, usage},
		{"high speed", save, good, map[string]string{"speed": "12"}, []string{in, out}, usage},
		{"low dither", save, good, map[string]string{"dither": "-0.1"}, []string{in, out}, usage},
		{"high dither", save, good, map[string]string{"dither": "1.1"}, []string{in, out}, usage},
		{"no dither number", save, good, map[string]string{"dither": "NaN"}, []string{in, out}, usage},
		{"high posterize", save, good, map[string]string{"posterize": "5"}, []string{in, out}, usage},
		{"text", save, good, nil, []string{text, out}, image},
		{"empty", save, good, nil, []string{empty, out}, image},
		{"truncated", save, good, nil, []string{cut, out}, image},
		{"wrong chunk size", save, good, nil, []string{size, out}, image},
		{"pngquant cannot decode", "exit 25\n", good, nil, []string{in, out}, image},
		{"animated", save, good, nil, []string{animated, out}, contract.Verdict{Lead: "PNGQUANT_ANIMATED", Exit: contract.ExitUsage}},
		{"quality too low", "exit 99\n", good, nil, []string{in, out}, contract.Verdict{Lead: "PNGQUANT_QUALITY_TOO_LOW", Exit: contract.ExitUsage}},
		{"not smaller", "exit 98\n", good, nil, []string{in, out}, contract.Verdict{Lead: "PNGQUANT_NOT_SMALLER", Exit: contract.ExitUsage}},
		{"occupied", save, good, nil, []string{in, occupied}, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
		{"no pngquant", "", good, nil, []string{in, out}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}},
		{"unknown failure", "echo 'Not a PNG file' >&2; exit 3\n", good, force, []string{in, occupied}, runtime},
		{"no output", "exit 0\n", good, force, []string{in, occupied}, runtime},
		{"truncated output", save, good[:len(good)-6], force, []string{in, occupied}, runtime},
		{"damaged pixels", save, bytes.Replace(good, []byte("IDAT"), []byte("IDAT\xff"), 1), force, []string{in, occupied}, runtime},
		{"trailing data", save, append(bytes.Clone(good), "more"...), force, []string{in, occupied}, runtime},
		{"other size", save, small(t, 4, 4), force, []string{in, occupied}, runtime},
		{"no palette", save, raw, force, []string{in, occupied}, runtime},
		{"too many colors", save, good, map[string]string{"force": "true", "colors": "3"}, []string{in, occupied}, runtime},
		{"metadata after strip", save, with(good, "tEXt", []byte("a\x00b")), map[string]string{"force": "true", "strip": "true"}, []string{in, occupied}, runtime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool(t, tc.script, tc.made)
			c := provider.Call{Path: "pngquant compress", Args: tc.args, Flags: tc.flags, Printer: printer(t)}
			providertest.Refuses(t, Provider, c, tc.want, dir)
		})
	}
}

func TestConflictKeepsTheOtherFile(t *testing.T) {
	dir := t.TempDir()
	in, target := write(t, filepath.Join(dir, "in.png"), source(t, 3)), filepath.Join(dir, "old.png")
	for name, tc := range map[string]struct {
		flags map[string]string
		old   bool
		want  contract.Verdict
	}{
		"replace": {map[string]string{"force": "true"}, true, contract.Verdict{Lead: "PNGQUANT_OUTPUT_CONFLICT", Exit: contract.ExitRuntime}},
		"create":  {nil, false, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
	} {
		t.Run(name, func(t *testing.T) {
			_ = os.Remove(target)
			if tc.old {
				write(t, target, []byte("keep"))
			}
			tool(t, save+"/bin/rm -f '"+target+"'; echo raced > '"+target+"'\n", small(t, 3, 4))
			if v, _ := run(t, call(t, tc.flags, in, target)); v != tc.want {
				t.Fatalf("got %+v", v)
			}
			if got, _ := os.ReadFile(target); string(got) != "raced\n" {
				t.Fatalf("output holds %q", got)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 2 {
				t.Fatalf("left %v", entries)
			}
		})
	}
}
