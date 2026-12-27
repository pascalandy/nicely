package cwebp

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestEncoderRefusals(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	out := filepath.Join(dir, "out.webp")
	tools(t, "exit 0", "")
	refuse := func(name, input string, flags map[string]string, code contract.Code, exit contract.ExitCode) {
		t.Run(name, func(t *testing.T) {
			providertest.Refuses(t, Provider, call(t, "encode", flags, input, out), contract.Verdict{Lead: code, Exit: exit}, dir)
		})
	}
	refuse("missing decoder", in, nil, contract.PrereqMissing, contract.ExitHuman)
	for name, flags := range map[string]map[string]string{
		"negative near-lossless": {"near-lossless": "-1"},
		"large near-lossless":    {"near-lossless": "101"},
		"lossless conflict":      {"near-lossless": "50", "lossless": "true"},
		"alpha conflict":         {"no-alpha": "true", "blend": "00ff00"},
		"blend":                  {"blend": "ff00gg"},
		"metadata":               {"metadata": "unknown"},
		"zero width":             {"resize": "0,1"},
		"large height":           {"resize": "1,16384"},
	} {
		refuse(name, in, flags, contract.UsageInvalid, contract.ExitUsage)
	}
	for _, mode := range []string{"0", "7"} {
		t.Run("map "+mode, func(t *testing.T) {
			refuseRead(t, call(t, "map", nil, in, mode), contract.UsageInvalid, contract.ExitUsage)
		})
	}
	raw, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	// Insert an animation control chunk after IHDR with a valid PNG checksum.
	chunk := []byte("\x00\x00\x00\x08acTL\x00\x00\x00\x02\x00\x00\x00\x00")
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	png := writeFile(t, filepath.Join(dir, "animated.png"), string(raw[:33])+string(chunk)+string(raw[33:]))
	webp := writeFile(t, filepath.Join(dir, "animated.webp"), "RIFF\x20\x00\x00\x00WEBPANIM\x06\x00\x00\x00"+strings.Repeat("\x00", 6)+"VP8L\x06\x00\x00\x00"+strings.Repeat("\x00", 6))
	yuv := writeFile(t, filepath.Join(dir, "short.yuv"), "12345")
	refuse("acTL", png, nil, "CWEBP_INVALID_MEDIA", contract.ExitUsage)
	refuse("ANIM", webp, nil, "CWEBP_INVALID_MEDIA", contract.ExitUsage)
	refuse("short YUV", yuv, map[string]string{"yuv": "2,2"}, "CWEBP_INVALID_MEDIA", contract.ExitUsage)
}

func TestMalformedReports(t *testing.T) {
	dir := t.TempDir()
	in := writeImage(t, filepath.Join(dir, "in.png"))
	for _, tc := range []struct{ verb, mode, line string }{
		{"estimate", "", "12 bad"},
		{"map", "1", "?"},
		{"map", "2", "+"},
		{"map", "3", "128"},
		{"map", "4", "0x04"},
		{"map", "5", "0xff"},
		{"map", "6", "256"},
		{"psnr", "", "PSNR: B:1..2 G:1.00 R:1.00 A:99.00  Total:1.00"},
		{"ssim", "", "SSIM: B:1.00 G:1.00 R:1.00 A:99.00  Total:bad"},
		{"lsim", "", "PSNR: B:1.00 G:1.00 R:1.00 A:99.00  Total:1.00"},
	} {
		t.Run(tc.verb+tc.mode, func(t *testing.T) {
			args := []string{in}
			if tc.mode != "" {
				args = append(args, tc.mode)
			}
			report := tc.line
			if tc.verb != "estimate" {
				report = "Dimension: 2 x 1\n" + report
			}
			tools(t, "echo '"+report+"' >&2\nexit 0\n", "")
			refuseRead(t, call(t, tc.verb, nil, args...), contract.Runtime, contract.ExitRuntime)
		})
	}
}

// Refuses requires a dry run. Read-only commands have only the execution mode.
func refuseRead(t *testing.T, c provider.Call, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	input := c.Args[0]
	before, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	mustRefuse(t, c, code, exit)
	after, err := os.ReadFile(input)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("input changed: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(input))
	if err != nil || len(entries) != 1 {
		t.Fatalf("unexpected files: %v %v", entries, err)
	}
}
