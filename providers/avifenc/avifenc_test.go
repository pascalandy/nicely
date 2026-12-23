package avifenc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/avifenc/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func printer(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func writeTestPNG(t *testing.T, path string, w, h int, c color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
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

func makeBox(kind string, payload []byte) []byte {
	b := make([]byte, 8, 8+len(payload))
	binary.BigEndian.PutUint32(b[:4], uint32(8+len(payload)))
	copy(b[4:8], kind)
	return append(b, payload...)
}

func minimalValidAVIFBytes() []byte {
	ftyp := makeBox("ftyp", []byte("avif\x00\x00\x00\x00avifmif1"))
	meta := makeBox("meta", make([]byte, 16))
	mdat := makeBox("mdat", []byte("encoded-av1-frame"))
	return bytes.Join([][]byte{ftyp, meta, mdat}, nil)
}

func installFakeBin(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func installFakeAVIFENC(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	installFakeBin(t, bin, "avifenc", script)
	t.Setenv("PATH", bin)
	return bin
}

func TestRefusesAndMissingPrerequisite(t *testing.T) {
	dir := t.TempDir()
	missing := provider.Call{Path: "avifenc encode", Args: []string{filepath.Join(dir, "missing.png"), filepath.Join(dir, "out.avif")}, Printer: printer(t)}
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)

	in := filepath.Join(dir, "sample.png")
	writeTestPNG(t, in, 8, 8, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
	t.Setenv("PATH", t.TempDir())
	call := provider.Call{Path: "avifenc encode", Args: []string{in, filepath.Join(dir, "out.avif")}, Printer: printer(t)}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestDeclaredOwnCodesOffline(t *testing.T) {
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	p := printer(t)
	dir := t.TempDir()
	sample := filepath.Join(dir, "sample.png")
	writeTestPNG(t, sample, 8, 8, color.NRGBA{R: 10, G: 20, B: 30, A: 255})

	t.Run("AVIFENC_INVALID_MEDIA end-to-end", func(t *testing.T) {
		bin := installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
echo "Couldn't read unknown file $2" >&2; exit 1`)
		installFakeBin(t, bin, "avifdec", `echo "Version: 1.4.2"`)
		out := encode(t.Context(), provider.Call{
			Path: "avifenc encode", Args: []string{sample, filepath.Join(dir, "bad.avif")}, JSON: true, Printer: p,
		})
		if v := reg.Decide(out); v.Lead != "AVIFENC_INVALID_MEDIA" || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("AVIFENC_INVALID_GRID end-to-end", func(t *testing.T) {
		bin := installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
echo "ERROR: There are too many cells horizontally" >&2; exit 1`)
		installFakeBin(t, bin, "avifdec", `echo "Version: 1.4.2"`)
		out := grid(t.Context(), provider.Call{
			Path: "avifenc grid", Args: []string{sample, filepath.Join(dir, "grid.avif")}, Flags: map[string]string{"grid": "4x4"}, JSON: true, Printer: p,
		})
		if v := reg.Decide(out); v.Lead != "AVIFENC_INVALID_GRID" || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})

	t.Run("AVIFENC_OUTPUT_CONFLICT end-to-end", func(t *testing.T) {
		payload := filepath.Join(dir, "valid.avif")
		if err := os.WriteFile(payload, minimalValidAVIFBytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "raced.avif")
		bin := installFakeAVIFENC(t, `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
out=""
for a in "$@"; do out="$a"; done
/bin/cp '`+payload+`' "$out"
printf 'raced' > '`+target+`'
exit 0`)
		installFakeBin(t, bin, "avifdec", `if [ "$1" = "--version" ]; then echo "Version: 1.4.2"; exit 0; fi
printf ' * Resolution : 8x8\n * Bit Depth : 8\n * Decoded frame [0] [8x8]\n'`)
		out := encode(t.Context(), provider.Call{
			Path: "avifenc encode", Args: []string{sample, target}, Flags: map[string]string{"force": "true"}, JSON: true, Printer: p,
		})
		if v := reg.Decide(out); v.Lead != "AVIFENC_OUTPUT_CONFLICT" || v.Exit != contract.ExitRuntime {
			t.Fatalf("got %+v", v)
		}
	})
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sample.png")
	writeTestPNG(t, in, 8, 8, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
	marker := filepath.Join(dir, "started")
	bin := installFakeAVIFENC(t, "if [ \"$1\" = \"--version\" ]; then echo 'Version: 1.4.2'; exit 0; fi\n: > '"+marker+"'\nexec /bin/sleep 10\n")
	installFakeBin(t, bin, "avifdec", `echo "Version: 1.4.2"`)
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   contract.Verdict
	}{{"interrupt", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}}, {"terminate", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}}} {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.Remove(marker)
			providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{in}}, func(ctx context.Context) contract.Outcome {
				call := provider.Call{Path: "avifenc encode", JSON: true, Printer: printer(t)}
				_, err := (client.Client{Manifest: Provider.Manifest}).Convert(ctx, call, client.Request{Mode: client.Still, Inputs: []string{in}, Output: filepath.Join(dir, "out-"+tc.name+".avif")})
				var wrapped *client.WrapError
				if errors.As(err, &wrapped) {
					return wrapped.Outcome
				}
				return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: "unexpected"}}}
			})
		})
	}
}
