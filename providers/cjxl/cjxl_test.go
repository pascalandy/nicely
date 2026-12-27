package cjxl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesInBothModes(t *testing.T) {
	dir := t.TempDir()
	in, photo := writeImage(t, filepath.Join(dir, "in.png")), writeImage(t, filepath.Join(dir, "in.jpg"))
	occupied := writeFile(t, filepath.Join(dir, "old.jxl"), "keep")
	raw, _ := os.ReadFile(in)
	cut := writeFile(t, filepath.Join(dir, "cut.png"), string(raw[:len(raw)-4]))
	out, folder, link := filepath.Join(dir, "out.jxl"), filepath.Join(dir, "folder"), filepath.Join(dir, "link.jxl")
	if err := errors.Join(os.Mkdir(folder, 0o700), os.Symlink("old.jxl", link)); err != nil {
		t.Fatal(err)
	}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	media := contract.Verdict{Lead: "CJXL_INVALID_MEDIA", Exit: contract.ExitUsage}
	missing := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, tc := range []struct {
		name, cjxl, djxl, verb string
		flags                  map[string]string
		args                   []string
		want                   contract.Verdict
	}{
		{"missing input", saves, gray, "encode", nil, []string{filepath.Join(dir, "none.png"), out}, usage},
		{"folder input", saves, gray, "encode", nil, []string{dir, out}, usage},
		{"same path", saves, gray, "encode", nil, []string{in, in}, usage},
		{"missing parent", saves, gray, "encode", nil, []string{in, dir + "/none/../out.jxl"}, usage},
		{"both scales", saves, gray, "encode", map[string]string{"distance": "1", "quality": "90"}, []string{in, out}, usage},
		{"low distance", saves, gray, "encode", map[string]string{"distance": "-0.1"}, []string{in, out}, usage},
		{"high distance", saves, gray, "encode", map[string]string{"distance": "25.1"}, []string{in, out}, usage},
		{"high quality", saves, gray, "encode", map[string]string{"quality": "101"}, []string{in, out}, usage},
		{"high effort", saves, gray, "encode", map[string]string{"effort": "11"}, []string{in, out}, usage},
		{"low alpha distance", saves, gray, "encode", map[string]string{"alpha-distance": "-1"}, []string{in, out}, usage},
		{"folder output", saves, gray, "encode", map[string]string{"force": "true"}, []string{in, folder}, usage},
		{"link output", saves, gray, "transcode", map[string]string{"force": "true"}, []string{photo, link}, usage},
		{"damaged input", "echo 'Getting pixel data failed.' >&2; exit 1\n", gray, "encode", nil, []string{in, out}, media},
		{"not reversible", "echo 'JPEG bitstream reconstruction data could not be created. X' >&2; exit 1\n", gray, "transcode", nil, []string{photo, out}, contract.Verdict{Lead: "CJXL_JPEG_NOT_REVERSIBLE", Exit: contract.ExitUsage}},
		{"truncated input", saves, gray, "encode", nil, []string{cut, out}, media},
		{"transcode takes JPEG", saves, gray, "transcode", nil, []string{in, out}, media},
		{"occupied", saves, gray, "encode", nil, []string{in, occupied}, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
		{"no cjxl", "", gray, "encode", nil, []string{in, out}, missing},
		{"no djxl", saves, "", "transcode", nil, []string{photo, out}, missing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tools(t, tc.cjxl, tc.djxl)
			providertest.Refuses(t, Provider, provider.Call{Path: "cjxl " + tc.verb, Args: tc.args, Flags: tc.flags, Printer: printer(t)}, tc.want, dir)
		})
	}
}

func TestDecoderOutsidePath(t *testing.T) {
	tools(t, saves, gray)
	bin := t.TempDir()
	if err := os.Symlink(filepath.Join(os.Getenv("PATH"), "cjxl"), filepath.Join(bin, "cjxl")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	providertest.Refuses(t, Provider, call(t, "encode", nil, in, filepath.Join(dir, "out.jxl")),
		contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestBenchmarkRefuses(t *testing.T) {
	in := writeImage(t, filepath.Join(t.TempDir(), "in.png"))
	tools(t, "", "")
	mustRefuse(t, call(t, "benchmark", nil, in), contract.PrereqMissing, contract.ExitHuman)
	for _, reps := range []string{"0", "1001"} {
		mustRefuse(t, call(t, "benchmark", map[string]string{"reps": reps}, in), contract.UsageInvalid, contract.ExitUsage)
	}
	tools(t, "exit 0\n", "")
	mustRefuse(t, call(t, "benchmark", nil, in), contract.Runtime, contract.ExitRuntime)
	tools(t, "echo 'Getting pixel data failed.' >&2; exit 1\n", "")
	mustRefuse(t, call(t, "benchmark", nil, in), "CJXL_INVALID_MEDIA", contract.ExitUsage)
}

func TestFailuresPublishNothing(t *testing.T) {
	dir := t.TempDir()
	in, photo := writeImage(t, filepath.Join(dir, "in.png")), writeImage(t, filepath.Join(dir, "in.jpg"))
	target := filepath.Join(dir, "old.jxl")
	lossless := map[string]string{"force": "true", "distance": "0"}
	force := map[string]string{"force": "true"}
	for _, tc := range []struct {
		name, cjxl, djxl, verb, input string
		flags                         map[string]string
		code                          contract.Code
		exit                          contract.ExitCode
	}{
		{"unknown failure", "echo odd >&2; exit 3\n", gray, "encode", in, force, contract.Runtime, contract.ExitRuntime},
		{"bad media", "echo 'Getting pixel data failed.' >&2; exit 1\n", gray, "encode", in, force, "CJXL_INVALID_MEDIA", contract.ExitUsage},
		{"not reversible", "echo 'JPEG bitstream reconstruction data could not be created. X' >&2; exit 1\n", gray, "transcode", photo, force, "CJXL_JPEG_NOT_REVERSIBLE", contract.ExitUsage},
		{"no output", "exit 0\n", gray, "encode", in, force, contract.Runtime, contract.ExitRuntime},
		{"decoder refuses", saves, "exit 1\n", "encode", in, force, contract.Runtime, contract.ExitRuntime},
		{"truncated decode", saves, "printf 'P7\\nWIDTH 2\\nHEIGHT 1\\nDEPTH 1\\nMAXVAL 255\\nENDHDR\\n\\007'\n", "encode", in, force, contract.Runtime, contract.ExitRuntime},
		{"other dimensions", saves, "printf 'P7\\nWIDTH 1\\nHEIGHT 1\\nDEPTH 1\\nMAXVAL 255\\nENDHDR\\n\\007'\n", "encode", in, force, contract.Runtime, contract.ExitRuntime},
		{"changed pixel", saves, strings.Replace(gray, `\007\007`, `\007\010`, 1), "encode", in, lossless, contract.Runtime, contract.ExitRuntime},
		{"no JPEG XL", stage + "echo text > \"$out\"\n", gray, "encode", in, force, contract.Runtime, contract.ExitRuntime},
		{"shorter JPEG", saves, "printf '\\377\\330'\n", "transcode", photo, force, contract.Runtime, contract.ExitRuntime},
		{"longer JPEG", saves, "/bin/cat '" + photo + "'; echo more\n", "transcode", photo, force, contract.Runtime, contract.ExitRuntime},
		{"raced", saves + "/bin/rm '" + target + "'; echo raced > '" + target + "'\n", gray, "encode", in, force, "CJXL_OUTPUT_CONFLICT", contract.ExitRuntime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFile(t, target, "keep")
			tools(t, tc.cjxl, tc.djxl)
			mustRefuse(t, call(t, tc.verb, tc.flags, tc.input, target), tc.code, tc.exit)
			want := "keep"
			if tc.name == "raced" {
				want = "raced\n"
			}
			if got, _ := os.ReadFile(target); string(got) != want {
				t.Fatalf("output holds %q", got)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 3 {
				t.Fatalf("left %v", entries)
			}
		})
	}
}

func TestPublishes(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeImage(t, "-in.png")
	photo := writeImage(t, "in.jpg")
	log := filepath.Join(dir, "log")
	tools(t, "echo \"$*\" > '"+log+"'\n"+saves, "case \"$*\" in *reconstruct*) /bin/cat in.jpg; exit 0;; esac\n"+gray)
	v, data := run(t, call(t, "encode", map[string]string{"distance": "0", "progressive": "true"}, "-in.png", "-out.jxl"))
	if v.Exit != 0 || data["lossless_verified"] != true || data["width"] != 2 || data["height"] != 1 || data["frames"] != 1 || data["bytes_written"] != int64(6) {
		t.Fatalf("got %+v, %v", v, data)
	}
	if args, _ := os.ReadFile(log); !strings.HasPrefix(string(args), "--distance=0 --progressive ./-in.png ") {
		t.Fatalf("got %q", args)
	}
	v, data = run(t, call(t, "transcode", nil, photo, "photo.jxl"))
	if info, _ := os.Stat(photo); v.Exit != 0 || data["lossless_verified"] != true || data["input_bytes"] != info.Size() {
		t.Fatalf("got %+v, %v", v, data)
	}
	if _, data = run(t, call(t, "encode", nil, "-in.png", "lossy.jxl")); data["lossless_verified"] != false {
		t.Fatalf("got %v", data)
	}
	writeFile(t, "in.gif", "GIF89a")
	if v, data = run(t, call(t, "encode", map[string]string{"distance": "0"}, "in.gif", "gif.jxl")); v.Exit != 0 || data["lossless_verified"] != false {
		t.Fatalf("got %+v, %v", v, data)
	}
	v, data = run(t, call(t, "encode", map[string]string{"dry-run": "true"}, "-in.png", "plan.jxl"))
	if _, err := os.Stat("plan.jxl"); v.Exit != 0 || data["dry_run"] != true || err == nil {
		t.Fatalf("got %+v, %v", v, data)
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in, marker := writeImage(t, filepath.Join(dir, "in.png")), filepath.Join(dir, "started")
	tools(t, ": > '"+marker+"'\nexec /bin/sleep 10\n", gray)
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
			return encode(ctx, call(t, "encode", nil, in, filepath.Join(dir, "out.jxl")))
		})
	}
}
