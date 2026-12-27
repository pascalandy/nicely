package avifenc

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func writeTransparentPixelPNG(t *testing.T, path string, trans color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 50, G: 100, B: 150, A: 255})
		}
	}
	img.SetNRGBA(0, 0, trans)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMissingAVIFDecFailsDryRunAndRunWithPrereqMissing(t *testing.T) {
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	p := printer(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.png")
	writeTestPNG(t, in, 8, 8, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	encRan := filepath.Join(dir, "enc-ran")
	realBin := installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
: > '`+encRan+`'
exit 0`)

	// Only the encoder link is on PATH. Its sibling must remain unavailable.
	installFakeBin(t, realBin, "avifdec", `echo "Version: 1.4.2"`)
	bin := t.TempDir()
	if err := os.Symlink(filepath.Join(realBin, "avifenc"), filepath.Join(bin, "avifenc")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	for _, dryRun := range []bool{true, false} {
		dest := filepath.Join(dir, "out.avif")
		flags := map[string]string{}
		if dryRun {
			flags["dry-run"] = "true"
		}
		out := encode(t.Context(), provider.Call{
			Path: "avifenc encode", Args: []string{in, dest}, Flags: flags, JSON: true, Printer: p,
		})
		if v := reg.Decide(out); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
			t.Fatalf("dryRun=%v: got %+v, want PREREQ_MISSING exit 78", dryRun, v)
		}
		if _, err := os.Stat(encRan); err == nil {
			t.Fatalf("dryRun=%v: avifenc ran despite missing avifdec", dryRun)
		}
	}
}

func TestMalformedExitZeroPreservesOccupiedTarget(t *testing.T) {
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	p := printer(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.png")
	writeTransparentPixelPNG(t, in, color.NRGBA{R: 123, G: 45, B: 67, A: 0})
	alteredVisible := filepath.Join(dir, "altered-visible.png")
	writeTestPNG(t, alteredVisible, 16, 16, color.NRGBA{R: 51, G: 100, B: 150, A: 255})
	alteredTransparent := filepath.Join(dir, "altered-transparent.png")
	writeTransparentPixelPNG(t, alteredTransparent, color.NRGBA{R: 124, G: 45, B: 67, A: 0})

	validBytes := minimalValidAVIFBytes()
	const decVer = `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi` + "\n"
	cases := []struct {
		name      string
		payload   []byte
		decScript string
		lossless  bool
	}{
		{
			name:      "ftyp and empty meta without mdat",
			payload:   []byte("\x00\x00\x00\x10ftypavif\x00\x00\x00\x00\x00\x00\x00\x08meta"),
			decScript: decVer + `exit 0`,
		},
		{
			name:      "truncated box",
			payload:   validBytes[:len(validBytes)-4],
			decScript: decVer + `exit 0`,
		},
		{
			name:      "corrupt metadata rejected by avifdec",
			payload:   validBytes,
			decScript: decVer + `echo "ERROR: Failed to parse image" >&2; exit 1`,
		},
		{
			name:      "corrupt payload rejected by avifdec",
			payload:   validBytes,
			decScript: decVer + `echo "ERROR: Failed to decode image" >&2; exit 1`,
		},
		{
			name:      "wrong decoded dimensions",
			payload:   validBytes,
			decScript: decVer + `printf ' * Resolution : 8x8\n * Bit Depth : 8\n * Decoded frame [0] [8x8]\n'`,
		},
		{
			name:     "lossless altered visible pixel rejected",
			payload:  validBytes,
			lossless: true,
			decScript: decVer + `if [ "$1" = "--info" ]; then
  printf ' * Resolution : 16x16\n * Bit Depth : 8\n * Decoded frame [0] [16x16]\n'
  exit 0
fi
out=""
for a in "$@"; do out="$a"; done
/bin/cp '` + alteredVisible + `' "$out"
exit 0`,
		},
		{
			name:     "lossless altered transparent pixel rejected",
			payload:  validBytes,
			lossless: true,
			decScript: decVer + `if [ "$1" = "--info" ]; then
  printf ' * Resolution : 16x16\n * Bit Depth : 8\n * Decoded frame [0] [16x16]\n'
  exit 0
fi
out=""
for a in "$@"; do out="$a"; done
/bin/cp '` + alteredTransparent + `' "$out"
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
			installFakeBin(t, bin, "avifdec", tc.decScript)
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
	writeTransparentPixelPNG(t, in, color.NRGBA{R: 123, G: 45, B: 67, A: 0})
	payload := filepath.Join(dir, "valid.avif")
	if err := os.WriteFile(payload, minimalValidAVIFBytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
out=""
for a in "$@"; do out="$a"; done
/bin/cp '`+payload+`' "$out"
exit 0`)
	installFakeBin(t, bin, "avifdec", `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
if [ "$1" = "--info" ]; then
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
	installFakeBin(t, bin, "avifdec", `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
printf ' * Resolution : 8x8\n * Bit Depth : 8\n * Decoded frame [0] [8x8]\n'`)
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
