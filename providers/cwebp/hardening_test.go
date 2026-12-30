package cwebp

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
	"github.com/spf13/cobra"
)

func minimalWebP() []byte {
	payload := []byte("VP8L\x06\x00\x00\x00\x2f\x00\x00\x00\x00\x00")
	buf := make([]byte, 12, 12+len(payload))
	copy(buf[:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(4+len(payload)))
	copy(buf[8:12], "WEBP")
	return append(buf, payload...)
}

func makeVP8XWebP(flags byte, vp8xLen uint32, extra []byte) []byte {
	vp8x := make([]byte, 8+vp8xLen+vp8xLen%2)
	copy(vp8x[:4], "VP8X")
	binary.LittleEndian.PutUint32(vp8x[4:8], vp8xLen)
	if vp8xLen > 0 {
		vp8x[8] = flags
	}
	vp8l := []byte("VP8L\x06\x00\x00\x00\x2f\x00\x00\x00\x00\x00")
	body := append(append(vp8x, extra...), vp8l...)
	buf := make([]byte, 12, 12+len(body))
	copy(buf[:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(4+len(body)))
	copy(buf[8:12], "WEBP")
	return append(buf, body...)
}

func TestManifestValidation(t *testing.T) {
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	outPath := filepath.Join(dir, "out.webp")
	tools(t, "echo 'Dimension: 2 x 1' >&2\nif [ \"$2\" = 6 ]; then echo 42 >&2; else echo . >&2; fi\n", "echo 'can be decoded (dimensions: 2 x 1 )' >&2\n")

	runCLI := func(args ...string) (contract.Outcome, error) {
		p := printer(t)
		var out contract.Outcome
		root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
		command.AddGlobalFlags(root, p)
		command.AddManifest(root, p, p, m, func(d contract.Command) func(*cobra.Command, []string) error {
			return func(c *cobra.Command, pos []string) error {
				flags := map[string]string{}
				for _, f := range append(append([]contract.Flag(nil), d.Flags...), d.ModeFlags()...) {
					if fl := c.Flags().Lookup(f.Name); fl != nil && fl.Changed {
						flags[f.Name] = fl.Value.String()
					}
				}
				out = handle(t.Context(), provider.Call{Path: strings.Join(d.Path, " "), Args: pos, Flags: flags, JSON: true, Printer: p})
				return nil
			}
		})
		root.SetArgs(append([]string{"cwebp"}, args...))
		return out, root.Execute()
	}

	for _, valid := range [][]string{
		{"encode", in, outPath, "--quality", "0", "--dry-run"},
		{"encode", in, outPath, "--quality", "100", "--dry-run"},
		{"encode", in, outPath, "--near-lossless", "0", "--dry-run"},
		{"encode", in, outPath, "--near-lossless", "100", "--dry-run"},
		{"encode", in, outPath, "--metadata", "exif", "--dry-run"},
		{"encode", in, outPath, "--lossless=false", "--near-lossless", "50", "--dry-run"},
		{"encode", in, outPath, "--no-alpha=false", "--blend", "ff0000", "--dry-run"},
		{"map", in, "1"},
		{"map", in, "6"},
	} {
		out, err := runCLI(valid...)
		if err != nil || len(out.Errors) != 0 {
			t.Fatalf("valid %v failed: err=%v out=%+v", valid, err, out.Errors)
		}
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"encode", in, outPath, "--quality", "-1"}, "between 0 and 100"},
		{[]string{"encode", in, outPath, "--quality", "101"}, "between 0 and 100"},
		{[]string{"encode", in, outPath, "--quality", "high"}, "Expected type integer"},
		{[]string{"encode", in, outPath, "--near-lossless", "-1"}, "between 0 and 100"},
		{[]string{"encode", in, outPath, "--near-lossless", "101"}, "between 0 and 100"},
		{[]string{"encode", in, outPath, "--near-lossless", "low"}, "Expected type integer"},
		{[]string{"encode", in, outPath, "--metadata", "bad"}, "none, all, exif, icc, xmp"},
		{[]string{"map", in, "0"}, "between 1 and 6"},
		{[]string{"map", in, "7"}, "between 1 and 6"},
		{[]string{"map", in, "abc"}, "Expected type integer"},
		{[]string{"encode", in, outPath, "--lossless", "--near-lossless", "50", "--dry-run"}, ""},
		{[]string{"encode", in, outPath, "--lossless=true", "--near-lossless", "50", "--dry-run"}, ""},
		{[]string{"encode", in, outPath, "--no-alpha", "--blend", "ff0000", "--dry-run"}, ""},
		{[]string{"encode", in, outPath, "--no-alpha=true", "--blend", "ff0000", "--dry-run"}, ""},
	} {
		out, err := runCLI(tc.args...)
		var fail *command.Failure
		if errors.As(err, &fail) {
			out = fail.Outcome
		} else if err != nil {
			t.Fatalf("args %v: unexpected CLI error: %v", tc.args, err)
		}
		if v := m.Registry().Decide(out); v.Lead != contract.UsageInvalid || v.Exit != contract.ExitUsage {
			t.Fatalf("args %v: got %+v, want USAGE_INVALID exit 2", tc.args, v)
		}
		if tc.want != "" && !strings.Contains(out.Errors[0].Message, tc.want) {
			t.Fatalf("args %v: got %q, want %q", tc.args, out.Errors[0].Message, tc.want)
		}
	}
}

func TestAnimatedWebPRefusals(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.webp")
	tools(t, "echo 'Dimension: 2 x 1' >&2\n", "echo 'can be decoded (dimensions: 2 x 1 )' >&2\n")

	anmf := []byte("ANMF\x06\x00\x00\x00\x00\x00\x00\x00\x00\x00")
	for name, data := range map[string][]byte{
		"vp8x-anim-bit": makeVP8XWebP(0x02, 10, nil),
		"anmf-chunk":    makeVP8XWebP(0x10, 10, anmf),
		"vp8x-bad-len":  makeVP8XWebP(0x10, 8, nil),
	} {
		t.Run(name, func(t *testing.T) {
			in := writeFile(t, filepath.Join(dir, name+".webp"), string(data))
			providertest.Refuses(t, Provider, call(t, "encode", nil, in, out), contract.Verdict{Lead: "CWEBP_INVALID_MEDIA", Exit: contract.ExitUsage}, dir)
		})
	}

	still := writeFile(t, filepath.Join(dir, "still.webp"), string(makeVP8XWebP(0x10, 10, nil)))
	if v, _ := run(t, call(t, "encode", map[string]string{"dry-run": "true"}, still, out)); v.Exit != 0 {
		t.Fatalf("still VP8X webp failed dry-run: %+v", v)
	}
}

func TestExitZeroMalformedOutputs(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	for _, tc := range []struct {
		name, verb, cwebpScript string
	}{
		{"encode-empty", "encode", "echo 'Dimension: 2 x 1' >&2\n: > \"$2\"\n"},
		{"encode-truncated", "encode", "echo 'Dimension: 2 x 1' >&2\nprintf 'RIFF\x20\x00\x00\x00WEBP' > \"$2\"\n"},
		{"encode-unexpected-stderr", "encode", "echo 'something went wrong' >&2\n"},
		{"dump-empty", "dump", "echo 'Dimension: 2 x 1' >&2\n: > \"$2\"\n"},
		{"dump-truncated", "dump", "echo 'Dimension: 2 x 1' >&2\nprintf 'P5\n2 2\n255\n12' > \"$2\"\n"},
		{"dump-unexpected-stderr", "dump", "echo 'something went wrong' >&2\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := writeFile(t, filepath.Join(dir, tc.name+".out"), "kept")
			tools(t, tc.cwebpScript, "echo 'can be decoded (dimensions: 2 x 1 )' >&2\n")
			mustRefuse(t, call(t, tc.verb, map[string]string{"force": "true"}, in, target), contract.Runtime, contract.ExitRuntime)
			if got, _ := os.ReadFile(target); string(got) != "kept" {
				t.Fatalf("occupied target altered: %q", got)
			}
		})
	}
}

func TestEncodePublicationPathsAndUmask(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	in := writeImage(t, "-input.png")
	if err := os.Chmod(in, 0o644); err != nil {
		t.Fatal(err)
	}
	validWebP := writeFile(t, filepath.Join(dir, "valid.webp"), string(minimalWebP()))
	argLog := filepath.Join(dir, "args.txt")
	script := `printf '%s\n' "$@" > '` + argLog + `'
echo 'Dimension: 2 x 1' >&2
case "$*" in
 *./-input.png) ;;
 *) exit 1 ;;
esac
if [ "$1" = -o ]; then /bin/cp '` + validWebP + `' "$2"; fi
`
	dwebpScript := "echo 'can be decoded (dimensions: 2 x 1 )' >&2\n"
	tools(t, script, dwebpScript)

	// Missing parent + ".." rejected in both modes for both encode and dump.
	for _, verb := range []string{"encode", "dump"} {
		providertest.Refuses(t, Provider, call(t, verb, nil, in, "none/../out.file"), contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}

	// Leading-dash output and symlink + ".." with umask 077.
	mask := syscall.Umask(0o077)
	defer syscall.Umask(mask)
	for _, dest := range []string{"link/../out.webp", "-out.webp"} {
		for _, dry := range []string{"true", "false"} {
			if v, _ := run(t, call(t, "encode", map[string]string{"dry-run": dry}, in, dest)); v.Exit != 0 {
				t.Fatalf("encode %s dry=%s: %+v", dest, dry, v)
			}
		}
	}
	for _, p := range []string{"real/out.webp", "-out.webp"} {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode: %v %v", p, info, err)
		}
	}

	// Competing writer during encode --force produces CWEBP_OUTPUT_CONFLICT.
	tools(t, script+"echo competing > real/out.webp\n", dwebpScript)
	mustRefuse(t, call(t, "encode", map[string]string{"force": "true"}, in, "real/out.webp"), "CWEBP_OUTPUT_CONFLICT", contract.ExitRuntime)
	if b, _ := os.ReadFile("real/out.webp"); string(b) != "competing\n" {
		t.Fatalf("lost competing write: %q", b)
	}

	// Dump ignores encode-only flags even in direct handler calls.
	dumpArgs := filepath.Join(dir, "dump-args.txt")
	dumpScript := `printf '%s\n' "$@" > '` + dumpArgs + `'
echo 'Dimension: 2 x 1' >&2
if [ "$1" = -d ]; then printf 'P5\n2 2\n255\n1234' > "$2"; fi
`
	tools(t, dumpScript, "")
	if v, _ := run(t, call(t, "dump", map[string]string{"quality": "101", "lossless": "true"}, in, "planes.pgm")); v.Exit != 0 {
		t.Fatalf("dump should ignore encode flags: %+v", v)
	}
	raw, _ := os.ReadFile(dumpArgs)
	if strings.Contains(string(raw), "-q") || strings.Contains(string(raw), "-lossless") {
		t.Fatalf("encode flags leaked into dump: %q", raw)
	}
}
