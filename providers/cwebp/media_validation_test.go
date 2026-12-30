package cwebp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDumpAlphaFilenameAndGenuineAlpha(t *testing.T) {
	t.Run("opaque filename containing alpha marker", func(t *testing.T) {
		dir := t.TempDir()
		in := writeFile(t, filepath.Join(dir, "x (with alpha).ppm"), "P6\n2 2\n255\nabcdefghijkl")
		out := filepath.Join(dir, "planes.pgm")
		wantPGM := "P5\n2 3\n255\n123456"
		script := `echo "File:      ` + in + `" >&2
echo 'Dimension: 2 x 2' >&2
if [ "$1" = -d ]; then printf 'P5\n2 3\n255\n123456' > "$2"; fi
`
		tools(t, script, "")
		for _, dry := range []string{"true", "false"} {
			v, data := run(t, call(t, "dump", map[string]string{"dry-run": dry}, in, out))
			if v.Exit != 0 {
				t.Fatalf("dry=%s: unexpected refusal %+v", dry, v)
			}
			if dry == "true" {
				if _, err := os.Stat(out); !os.IsNotExist(err) {
					t.Fatal("dry-run created output file")
				}
				continue
			}
			got, err := os.ReadFile(out)
			if err != nil || string(got) != wantPGM {
				t.Fatalf("got %q (%v), want %q", got, err, wantPGM)
			}
			if data["bytes_written"] != int64(len(wantPGM)) {
				t.Fatalf("bytes_written=%v, want %d", data["bytes_written"], len(wantPGM))
			}
		}
	})

	t.Run("genuine alpha dimension validates alpha PGM", func(t *testing.T) {
		dir := t.TempDir()
		in := writeImage(t, filepath.Join(dir, "alpha.png"))
		out := filepath.Join(dir, "planes.pgm")
		wantPGM := "P5\n2 5\n255\n0123456789"
		tools(t, `echo 'Dimension: 2 x 2 (with alpha)' >&2
if [ "$1" = -d ]; then printf 'P5\n2 5\n255\n0123456789' > "$2"; fi
`, "")
		if v, _ := run(t, call(t, "dump", nil, in, out)); v.Exit != 0 {
			t.Fatalf("genuine alpha dump failed: %+v", v)
		}
		if got, err := os.ReadFile(out); err != nil || string(got) != wantPGM {
			t.Fatalf("got %q (%v), want %q", got, err, wantPGM)
		}

		occupied := writeFile(t, filepath.Join(dir, "kept.pgm"), "kept")
		tools(t, `echo 'Dimension: 2 x 2 (with alpha)' >&2
if [ "$1" = -d ]; then printf 'P5\n2 3\n255\n123456' > "$2"; fi
`, "")
		mustRefuse(t, call(t, "dump", map[string]string{"force": "true"}, in, occupied), contract.Runtime, contract.ExitRuntime)
		if got, _ := os.ReadFile(occupied); string(got) != "kept" {
			t.Fatalf("occupied destination altered: %q", got)
		}
	})
}

func TestPNMAndPNGMediaRefusals(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.webp")
	old := writeFile(t, filepath.Join(dir, "old.webp"), "kept")
	tools(t, "echo 'Dimension: 2 x 2' >&2\n", "echo 'can be decoded (dimensions: 2 x 2 )' >&2\n")

	ppm := "P6\n2 2\n255\nabcdefghijkl"
	pgm := "P5\n2 2\n255\n1234"
	pam := "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\nabcdefghijkl"
	validPNG := writeImage(t, filepath.Join(dir, "base.png"))
	rawPNG, err := os.ReadFile(validPNG)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		data string
	}{
		{"concat-ppm", ppm + ppm},
		{"inconsistent-1x1-ppm", "P6\n1 1\n255\nabcdefghijkl"},
		{"concat-pgm", pgm + pgm},
		{"trailing-pgm", pgm + "x"},
		{"concat-pam", pam + pam},
		{"trailing-pam", pam + "x"},
		{"pam-ws-short-raster", "P7\nWIDTH  2\nHEIGHT\t2\nDEPTH 3 \nMAXVAL 255 \nTUPLTYPE RGB\nENDHDR\nabcdefghijk"},
		{"pam-ws-extra-raster", "P7\nWIDTH  2\nHEIGHT\t2\nDEPTH 3 \nMAXVAL 255 \nTUPLTYPE RGB\nENDHDR\nabcdefghijklx"},
		{"pam-tupltype-multi-space", "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE  RGB\nENDHDR\nabcdefghijkl"},
		{"pam-tupltype-trailing-space", "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB \nENDHDR\nabcdefghijkl"},
		{"pam-tupltype-tab", "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE\tRGB\nENDHDR\nabcdefghijkl"},
		{"trailing-png", string(rawPNG) + "extra"},
		{"concat-png", string(rawPNG) + string(rawPNG)},
	}
	want := contract.Verdict{Lead: "CWEBP_INVALID_MEDIA", Exit: contract.ExitUsage}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := writeFile(t, filepath.Join(dir, tc.name+".bin"), tc.data)
			providertest.Refuses(t, Provider, call(t, "encode", nil, in, out), want, dir)
			providertest.Refuses(t, Provider, call(t, "encode", map[string]string{"force": "true"}, in, old), want, dir)
			if got, _ := os.ReadFile(old); string(got) != "kept" {
				t.Fatalf("occupied destination altered: %q", got)
			}
		})
	}
}

func TestValidPNMFormatsAccepted(t *testing.T) {
	dir := t.TempDir()
	validWebP := writeFile(t, filepath.Join(dir, "valid.webp"), string(minimalWebP()))
	script := `echo 'Dimension: 2 x 2' >&2
if [ "$1" = -o ]; then /bin/cp '` + validWebP + `' "$2"; fi
`
	tools(t, script, "echo 'can be decoded (dimensions: 2 x 2 )' >&2\n")

	for _, tc := range []struct {
		name string
		data string
	}{
		{"p5-comment-16bit", "P5\n# 16-bit gray\n2 2\n65535\n" + strings.Repeat("a", 8)},
		{"p6-valid", "P6\n2 2\n255\nabcdefghijkl"},
		{"p7-grayscale", "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 1\nMAXVAL 255\nTUPLTYPE GRAYSCALE\nENDHDR\n1234"},
		{"p7-grayscale-alpha", "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 2\nMAXVAL 255\nTUPLTYPE GRAYSCALE_ALPHA\nENDHDR\n12345678"},
		{"p7-rgb", "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\nabcdefghijkl"},
		{"p7-rgb-alpha", "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n" + strings.Repeat("a", 16)},
		{"p7-width-multi-space", "P7\nWIDTH  2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\nabcdefghijkl"},
		{"p7-width-tab", "P7\nWIDTH\t2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\nabcdefghijkl"},
		{"p7-width-trailing-space", "P7\nWIDTH 2 \nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\nabcdefghijkl"},
		{"p7-mixed-field-whitespace", "P7\nWIDTH  2\nHEIGHT\t2\nDEPTH 3 \nMAXVAL 255 \nTUPLTYPE RGB\nENDHDR\nabcdefghijkl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := writeFile(t, filepath.Join(dir, tc.name+".pnm"), tc.data)
			out := filepath.Join(dir, tc.name+".webp")
			for _, dry := range []string{"true", "false"} {
				if v, _ := run(t, call(t, "encode", map[string]string{"dry-run": dry}, in, out)); v.Exit != 0 {
					t.Fatalf("%s dry=%s failed: %+v", tc.name, dry, v)
				}
			}
		})
	}
}
