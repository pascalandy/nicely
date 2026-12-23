package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestExitZeroTruncationAndAlterationKeepOccupied(t *testing.T) {
	dir := t.TempDir()
	pcm := []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07}
	occupied := filepath.Join(dir, "occupied.out")
	if err := os.WriteFile(occupied, []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := Client{Manifest: testManifest}

	t.Run("decode truncated exit-0 WAV rejected", func(t *testing.T) {
		input := filepath.Join(dir, "in.flac")
		if err := os.WriteFile(input, buildFLACFixture(pcm, 4, 16, true), 0o600); err != nil {
			t.Fatal(err)
		}
		installFakeFLAC(t, `
if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi
out=""; while [ $# -gt 0 ]; do if [ "$1" = "-o" ]; then out="$2"; shift 2; continue; fi; shift; done
printf "RIFF\004\000\000\000WAVE" > "$out"; exit 0`)
		_, err := c.Decode(t.Context(), provider.Call{Path: "flac decode", JSON: true, Printer: testPrinter(t)}, DecodeRequest{
			Input: input, Output: occupied, Force: true,
		})
		var rt *RuntimeError
		if !errors.As(err, &rt) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})

	t.Run("encode 4-byte exit-0 FLAC rejected even when -t exits 0", func(t *testing.T) {
		input := filepath.Join(dir, "in.wav")
		if err := os.WriteFile(input, buildWAVFixture(pcm, 16, false), 0o600); err != nil {
			t.Fatal(err)
		}
		installFakeFLAC(t, `
if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi
if [ "$2" = "-t" ]; then exit 0; fi
out=""; while [ $# -gt 0 ]; do if [ "$1" = "-o" ]; then out="$2"; shift 2; continue; fi; shift; done
printf "fLaC" > "$out"; exit 0`)
		_, err := c.Encode(t.Context(), provider.Call{Path: "flac encode", JSON: true, Printer: testPrinter(t)}, EncodeRequest{
			Input: input, Output: occupied, Level: 5, Force: true,
		})
		var rt *RuntimeError
		if !errors.As(err, &rt) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})

	t.Run("analyze 6-byte exit-0 report rejected", func(t *testing.T) {
		input := filepath.Join(dir, "in-ana.flac")
		if err := os.WriteFile(input, buildFLACFixture(pcm, 4, 16, true), 0o600); err != nil {
			t.Fatal(err)
		}
		installFakeFLAC(t, `
if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi
out=""; while [ $# -gt 0 ]; do if [ "$1" = "-o" ]; then out="$2"; shift 2; continue; fi; shift; done
printf "frame=" > "$out"; exit 0`)
		_, err := c.Analyze(t.Context(), provider.Call{Path: "flac analyze", JSON: true, Printer: testPrinter(t)}, AnalyzeRequest{
			Input: input, Output: occupied, Force: true,
		})
		var rt *RuntimeError
		if !errors.As(err, &rt) {
			t.Fatalf("expected RuntimeError, got %v", err)
		}
	})

	t.Run("decode unknown-length zero-MD5 altered PCM rejected", func(t *testing.T) {
		input := filepath.Join(dir, "unk-zero.flac")
		refFLAC := filepath.Join(dir, "ref-md5.flac")
		badWAV := filepath.Join(dir, "bad-pcm.wav")
		if err := os.WriteFile(input, buildFLACFixture(pcm, 0, 16, false), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(refFLAC, buildFLACFixture(pcm, 4, 16, true), 0o600); err != nil {
			t.Fatal(err)
		}
		altered := append([]byte{}, pcm...)
		altered[0] ^= 0xff
		if err := os.WriteFile(badWAV, buildWAVFixture(altered, 16, false), 0o600); err != nil {
			t.Fatal(err)
		}
		installFakeFLAC(t, `
if [ "$1" = "--version" ]; then echo "flac 1.5.0"; exit 0; fi
mode=""; out=""
for a in "$@"; do
  case "$a" in -d) mode="d";; -a) mode="a";; -0) mode="r";; esac
done
while [ $# -gt 0 ]; do if [ "$1" = "-o" ]; then out="$2"; shift 2; continue; fi; shift; done
if [ "$mode" = "a" ]; then
  printf "frame=0\toffset=42\tbits=64\tblocksize=4\tsample_rate=8000\tchannels=1\n\tsubframe=0\ttype=FIXED\n" > "$out"
elif [ "$mode" = "r" ]; then
  cp "`+refFLAC+`" "$out"
else
  cp "`+badWAV+`" "$out"
fi
exit 0`)
		_, err := c.Decode(t.Context(), provider.Call{Path: "flac decode", JSON: true, Printer: testPrinter(t)}, DecodeRequest{
			Input: input, Output: occupied, Force: true,
		})
		var rt *RuntimeError
		if !errors.As(err, &rt) {
			t.Fatalf("expected RuntimeError on altered unknown-length zero-MD5 PCM, got %v", err)
		}
	})

	got, err := os.ReadFile(occupied)
	if err != nil || string(got) != "keep-me" {
		t.Fatalf("occupied destination altered: %q (%v)", string(got), err)
	}
}

func TestCancellationVerdicts(t *testing.T) {
	m, err := contract.ParseManifest(testManifest, "")
	if err != nil {
		t.Fatal(err)
	}
	reg := m.Registry()
	printer := testPrinter(t)

	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   contract.Verdict
	}{
		{"sigint", syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{"sigterm", syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			if err := os.Mkdir(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(dir, "started")
			script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 'flac 1.5.0'; exit 0; fi\n: > \"" + marker + "\"\nexec /bin/sleep 10\n"
			if err := os.WriteFile(filepath.Join(bin, "flac"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			input := filepath.Join(dir, "input.wav")
			if err := os.WriteFile(input, []byte("payload\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			c := Client{Manifest: testManifest}
			providertest.Cancels(t, reg, providertest.CancelCase{
				Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{input},
			}, func(ctx context.Context) contract.Outcome {
				_, err := c.Encode(ctx, provider.Call{Path: "flac encode", JSON: true, Printer: printer}, EncodeRequest{
					Input: input, Output: filepath.Join(dir, "out.flac"), Level: 5,
				})
				var wrapErr *WrapOutcomeError
				if errors.As(err, &wrapErr) {
					return wrapErr.Outcome
				}
				return contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime}}}
			})
		})
	}
}
