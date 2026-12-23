package avifenc

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestMalformedExitZeroPreservesOccupiedTarget(t *testing.T) {
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	p := printer(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.png")
	writeTestPNG(t, in, 16, 16, color.NRGBA{R: 50, G: 100, B: 150, A: 255})
	altered := filepath.Join(dir, "altered.png")
	writeTestPNG(t, altered, 16, 16, color.NRGBA{R: 51, G: 100, B: 150, A: 255})

	validBytes := minimalValidAVIFBytes()
	cases := []struct {
		name      string
		payload   []byte
		decScript string
		lossless  bool
	}{
		{
			name:    "ftyp and empty meta without mdat",
			payload: []byte("\x00\x00\x00\x10ftypavif\x00\x00\x00\x00\x00\x00\x00\x08meta"),
		},
		{
			name:    "truncated box",
			payload: validBytes[:len(validBytes)-4],
		},
		{
			name:      "corrupt metadata rejected by avifdec",
			payload:   validBytes,
			decScript: `echo "ERROR: Failed to parse image" >&2; exit 1`,
		},
		{
			name:      "corrupt payload rejected by avifdec",
			payload:   validBytes,
			decScript: `echo "ERROR: Failed to decode image" >&2; exit 1`,
		},
		{
			name:      "wrong decoded dimensions",
			payload:   validBytes,
			decScript: `printf ' * Resolution : 8x8\n * Bit Depth : 8\n * Decoded frame [0] [8x8]\n'`,
		},
		{
			name:    "missing avifdec fails closed",
			payload: validBytes,
		},
		{
			name:     "lossless altered pixel rejected",
			payload:  validBytes,
			lossless: true,
			decScript: `if [ "$1" = "--info" ]; then
  printf ' * Resolution : 16x16\n * Bit Depth : 8\n * Decoded frame [0] [16x16]\n'
  exit 0
fi
out=""
for a in "$@"; do out="$a"; done
/bin/cp '` + altered + `' "$out"
exit 0`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			caseDir := t.TempDir()
			stagedSrc := filepath.Join(caseDir, "stub.avif")
			if err := os.WriteFile(stagedSrc, tc.payload, 0o600); err != nil {
				t.Fatal(err)
			}
			dest := filepath.Join(caseDir, "existing.avif")
			const keep = "KEEP THIS VALID DESTINATION"
			if err := os.WriteFile(dest, []byte(keep), 0o600); err != nil {
				t.Fatal(err)
			}
			bin := installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
out=""
for a in "$@"; do out="$a"; done
/bin/cp '`+stagedSrc+`' "$out"
exit 0`)
			if tc.decScript != "" {
				installFakeBin(t, bin, "avifdec", tc.decScript)
			}
			flags := map[string]string{"force": "true"}
			if tc.lossless {
				flags["lossless"] = "true"
			}
			out := encode(t.Context(), provider.Call{
				Path: "avifenc encode", Args: []string{in, dest}, Flags: flags, JSON: true, Printer: p,
			})
			if v := reg.Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
				t.Fatalf("got %+v, want RUNTIME", v)
			}
			got, err := os.ReadFile(dest)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != keep {
				t.Fatalf("occupied target was overwritten: got %q", got)
			}
		})
	}
}

func TestLosslessMatchingPixelsPublishes(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.png")
	writeTestPNG(t, in, 16, 16, color.NRGBA{R: 50, G: 100, B: 150, A: 255})
	payload := filepath.Join(dir, "valid.avif")
	if err := os.WriteFile(payload, minimalValidAVIFBytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
out=""
for a in "$@"; do out="$a"; done
/bin/cp '`+payload+`' "$out"
exit 0`)
	installFakeBin(t, bin, "avifdec", `if [ "$1" = "--info" ]; then
  printf ' * Resolution : 16x16\n * Bit Depth : 8\n * Decoded frame [0] [16x16]\n'
  exit 0
fi
out=""
for a in "$@"; do out="$a"; done
/bin/cp '`+in+`' "$out"
exit 0`)
	dest := filepath.Join(dir, "lossless.avif")
	out := encode(t.Context(), provider.Call{
		Path: "avifenc encode", Args: []string{in, dest}, Flags: map[string]string{"lossless": "true"}, JSON: true, Printer: printer(t),
	})
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	data, ok := out.Data.(map[string]any)
	if !ok || data["lossless_verified"] != true || data["width"] != 16 || data["height"] != 16 {
		t.Fatalf("unexpected data: %#v", out.Data)
	}
}

func TestLeadingDashRelativePathShielded(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeTestPNG(t, "-dash.png", 8, 8, color.NRGBA{R: 2, G: 4, B: 6, A: 255})
	payload := filepath.Join(dir, "valid.avif")
	if err := os.WriteFile(payload, minimalValidAVIFBytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	argLog := filepath.Join(dir, "args.txt")
	bin := installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
printf '%s\n' "$@" > '`+argLog+`'
out=""
for a in "$@"; do out="$a"; done
/bin/cp '`+payload+`' "$out"
exit 0`)
	installFakeBin(t, bin, "avifdec", `printf ' * Resolution : 8x8\n * Bit Depth : 8\n * Decoded frame [0] [8x8]\n'`)
	out := encode(t.Context(), provider.Call{
		Path: "avifenc encode", Args: []string{"-dash.png", "-out.avif"}, JSON: true, Printer: printer(t),
	})
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected error: %+v", out.Errors)
	}
	raw, err := os.ReadFile(argLog)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "./-dash.png\n") {
		t.Fatalf("input path was not shielded: %q", raw)
	}
}
