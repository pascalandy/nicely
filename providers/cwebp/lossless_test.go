package cwebp

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func writeNRGBAPNG(t *testing.T, path string, p0, p1 color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, p0)
	img.SetNRGBA(1, 0, p1)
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
	return path
}

func TestLosslessPixelVerification(t *testing.T) {
	dir := t.TempDir()
	opaque := writeNRGBAPNG(t, filepath.Join(dir, "opaque.png"), color.NRGBA{10, 20, 30, 255}, color.NRGBA{40, 50, 60, 255})
	alphaIn := writeNRGBAPNG(t, filepath.Join(dir, "alpha.png"), color.NRGBA{123, 45, 67, 0}, color.NRGBA{40, 50, 60, 255})
	alphaZeroed := writeNRGBAPNG(t, filepath.Join(dir, "zeroed.png"), color.NRGBA{0, 0, 0, 0}, color.NRGBA{40, 50, 60, 255})
	alteredRGB := writeNRGBAPNG(t, filepath.Join(dir, "altered-rgb.png"), color.NRGBA{11, 20, 30, 255}, color.NRGBA{40, 50, 60, 255})
	alteredAlpha := writeNRGBAPNG(t, filepath.Join(dir, "altered-alpha.png"), color.NRGBA{0, 0, 0, 1}, color.NRGBA{40, 50, 60, 255})
	jpgIn := writeImage(t, filepath.Join(dir, "in.jpg"))
	validWebP := writeFile(t, filepath.Join(dir, "valid.webp"), string(minimalWebP()))

	encScript := `echo 'Dimension: 2 x 1' >&2
out=""
prev=""
for a in "$@"; do
  if [ "$prev" = -o ]; then out="$a"; fi
  prev="$a"
done
if [ -n "$out" ]; then /bin/cp '` + validWebP + `' "$out"; fi
`
	decFor := func(decodedPNG string) string {
		return `if [ "$2" = -o ]; then
  /bin/cp '` + decodedPNG + `' "$3"
  exit 0
fi
echo 'can be decoded (dimensions: 2 x 1 )' >&2
`
	}

	t.Run("matching opaque pixels publish", func(t *testing.T) {
		tools(t, encScript, decFor(opaque))
		dest := filepath.Join(dir, "ok-opaque.webp")
		if v, _ := run(t, call(t, "encode", map[string]string{"lossless": "true"}, opaque, dest)); v.Exit != 0 {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("zeroed transparent RGB publishes", func(t *testing.T) {
		tools(t, encScript, decFor(alphaZeroed))
		dest := filepath.Join(dir, "ok-alpha.webp")
		if v, _ := run(t, call(t, "encode", map[string]string{"lossless": "true"}, alphaIn, dest)); v.Exit != 0 {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("non-PNG lossless skips PNG pixel check", func(t *testing.T) {
		tools(t, encScript, "echo 'can be decoded (dimensions: 2 x 1 )' >&2\n")
		dest := filepath.Join(dir, "ok-jpg.webp")
		if v, _ := run(t, call(t, "encode", map[string]string{"lossless": "true"}, jpgIn, dest)); v.Exit != 0 {
			t.Fatalf("got %+v", v)
		}
	})

	for _, tc := range []struct {
		name, in, dwebp string
	}{
		{"altered opaque pixel", opaque, decFor(alteredRGB)},
		{"altered alpha pixel", alphaIn, decFor(alteredAlpha)},
		{"dwebp decode failure", opaque, "if [ \"$2\" = -o ]; then exit 1; fi\necho 'can be decoded (dimensions: 2 x 1 )' >&2\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tools(t, encScript, tc.dwebp)
			target := writeFile(t, filepath.Join(dir, strings.ReplaceAll(tc.name, " ", "_")+".webp"), "kept")
			mustRefuse(t, call(t, "encode", map[string]string{"lossless": "true", "force": "true"}, tc.in, target), contract.Runtime, contract.ExitRuntime)
			if got, _ := os.ReadFile(target); string(got) != "kept" {
				t.Fatalf("target overwritten: %q", got)
			}
		})
	}
}

func TestHumanAndJSONOutputSeparation(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	validWebP := writeFile(t, filepath.Join(dir, "valid.webp"), string(minimalWebP()))

	for _, tc := range []struct {
		name, verb string
		flags      map[string]string
		args       []string
		cwebp      string
		wantHuman  string
	}{
		{
			"encode-dry", "encode",
			map[string]string{"dry-run": "true"},
			[]string{in, filepath.Join(dir, "dry.webp")},
			"echo 'Dimension: 2 x 1' >&2\n", "Would encode",
		},
		{
			"encode-run", "encode", nil,
			[]string{in, filepath.Join(dir, "run.webp")},
			"echo 'Dimension: 2 x 1' >&2\nif [ \"$1\" = -o ]; then /bin/cp '" + validWebP + "' \"$2\"; fi\n", "Wrote",
		},
		{
			"dump-dry", "dump",
			map[string]string{"dry-run": "true"},
			[]string{in, filepath.Join(dir, "dry.pgm")},
			"echo 'Dimension: 2 x 1' >&2\n", "Would dump",
		},
		{
			"dump-run", "dump", nil,
			[]string{in, filepath.Join(dir, "run.pgm")},
			"echo 'Dimension: 2 x 1' >&2\nif [ \"$1\" = -d ]; then printf 'P5\\n2 2\\n255\\n1234' > \"$2\"; fi\n", "Wrote",
		},
		{
			"estimate", "estimate", nil,
			[]string{in},
			"echo '46 44.95' >&2\n", "44.95 dB",
		},
		{
			"map", "map", nil,
			[]string{in, "1"},
			"printf 'Dimension: 2 x 1\\n.\\n' >&2\n", "Block map:",
		},
		{
			"psnr", "psnr", nil,
			[]string{in},
			"printf 'Dimension: 2 x 1\\nPSNR: B:35.70 G:33.51 R:31.23 A:99.00  Total:34.35\\n' >&2\n", "PSNR total:",
		},
		{
			"ssim", "ssim", nil,
			[]string{in},
			"printf 'Dimension: 2 x 1\\nSSIM: B:8.06 G:7.53 R:7.51 A:99.00  Total:8.94\\n' >&2\n", "SSIM total:",
		},
		{
			"lsim", "lsim", nil,
			[]string{in},
			"printf 'Dimension: 2 x 1\\nLSIM: B:35.70 G:33.51 R:31.23 A:99.00  Total:34.35\\n' >&2\n", "LSIM total:",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tools(t, tc.cwebp, "echo 'can be decoded (dimensions: 2 x 1 )' >&2\n")

			// JSON mode must keep stdout completely silent.
			cJSON := call(t, tc.verb, tc.flags, tc.args...)
			var jsonBuf strings.Builder
			cJSON.JSON = true
			cJSON.Stdout = &jsonBuf
			if v, data := run(t, cJSON); v.Exit != 0 || len(data) == 0 {
				t.Fatalf("JSON mode failed: %+v %v", v, data)
			}
			if jsonBuf.Len() != 0 {
				t.Fatalf("JSON mode wrote to stdout: %q", jsonBuf.String())
			}

			// Human mode prints localized text and no JSON envelope.
			humanArgs := append([]string(nil), tc.args...)
			if len(humanArgs) == 2 && (tc.verb == "encode" || tc.verb == "dump") {
				humanArgs[1] = humanArgs[1] + ".human"
			}
			cHuman := call(t, tc.verb, tc.flags, humanArgs...)
			var humanBuf strings.Builder
			cHuman.JSON = false
			cHuman.Stdout = &humanBuf
			if v, _ := run(t, cHuman); v.Exit != 0 {
				t.Fatalf("human mode failed: %+v", v)
			}
			got := humanBuf.String()
			if !strings.Contains(got, tc.wantHuman) || strings.HasPrefix(strings.TrimSpace(got), "{") {
				t.Fatalf("unexpected human stdout: %q", got)
			}
		})
	}
}
