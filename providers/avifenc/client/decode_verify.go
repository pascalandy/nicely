package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/runner"
)

// DecodedInfo holds verified metadata decoded from a staged AVIF file.
type DecodedInfo struct {
	Width            int
	Height           int
	BitDepth         int
	Frames           int
	Progressive      bool
	LosslessVerified bool
}

var (
	decodedFramePattern = regexp.MustCompile(`^\*\s+Decoded frame \[(\d+)\].*\[(\d+)x(\d+)\]$`)
	pngSignature        = []byte("\x89PNG\r\n\x1a\n")
)

func resolveAVIFDec(encPath string) (string, error) {
	if encPath != "" {
		resolved := encPath
		if realPath, err := filepath.EvalSymlinks(encPath); err == nil {
			resolved = realPath
		}
		sibling := filepath.Join(filepath.Dir(resolved), "avifdec")
		if isExecutableFile(sibling) {
			return sibling, nil
		}
	}
	if path, err := exec.LookPath("avifdec"); err == nil && isExecutableFile(path) {
		return path, nil
	}
	return "", errors.New("avifdec is required to verify staged AVIF output")
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func verifyDecoded(ctx context.Context, encPath, stage string, r Request) (DecodedInfo, error) {
	decPath, err := resolveAVIFDec(encPath)
	if err != nil {
		return DecodedInfo{}, err
	}
	args := []string{"--info"}
	if r.Mode == Progressive || r.Mode == Layered {
		args = append(args, "--progressive")
	}
	args = append(args, "--", platform.FileArg(stage))
	env := runner.Environ(os.Environ(), map[string]string{"LC_ALL": "C"})
	var stdout, stderr runner.Capture
	stdout.Limit, stderr.Limit = 1_000_000, 1_000_000
	res, err := runner.Run(ctx, runner.Program{
		Path:   decPath,
		Args:   args,
		Env:    env,
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if err != nil {
		return DecodedInfo{}, fmt.Errorf("avifdec could not start: %w", err)
	}
	if res.Signal != nil {
		return DecodedInfo{}, &WrapError{Outcome: contract.Outcome{Signal: contract.StopSignal(res.Signal)}}
	}
	if res.Exit != 0 {
		return DecodedInfo{}, fmt.Errorf("avifdec rejected staged output (exit %d)", res.Exit)
	}
	info, err := parseAVIFInfo(stdout.Bytes())
	if err != nil {
		return DecodedInfo{}, err
	}
	if err := checkDecodedExpectations(info, r); err != nil {
		return DecodedInfo{}, err
	}
	if shouldVerifyLosslessPNG(r) {
		verified, err := verifyLosslessPNG(ctx, decPath, r.Inputs[0], stage, env)
		if err != nil {
			return DecodedInfo{}, err
		}
		info.LosslessVerified = verified
	}
	return info, nil
}

func checkDecodedExpectations(info DecodedInfo, r Request) error {
	if inW, inH, ok := readInputDimensions(r.Inputs[0]); ok {
		if info.Width != inW || info.Height != inH {
			return fmt.Errorf("decoded dimensions %dx%d do not match input %dx%d", info.Width, info.Height, inW, inH)
		}
	}
	switch r.Mode {
	case Progressive:
		if !info.Progressive || info.Frames < 2 {
			return errors.New("progressive AVIF output did not decode progressive frames")
		}
	case Layered:
		if !info.Progressive || info.Frames != len(r.Inputs) {
			return fmt.Errorf("layered AVIF decoded %d frames, expected %d", info.Frames, len(r.Inputs))
		}
	case Still:
		if r.Depth != "" && strconv.Itoa(info.BitDepth) != r.Depth {
			return fmt.Errorf("decoded bit depth %d does not match requested %s", info.BitDepth, r.Depth)
		}
	}
	return nil
}

// parseAVIFInfo parses strict avifdec --info output and verifies decoded frame records.
func parseAVIFInfo(out []byte) (DecodedInfo, error) {
	var info DecodedInfo
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if m := decodedFramePattern.FindStringSubmatch(line); m != nil {
			idx, _ := strconv.Atoi(m[1])
			fw, _ := strconv.Atoi(m[2])
			fh, _ := strconv.Atoi(m[3])
			if idx != info.Frames || fw != info.Width || fh != info.Height {
				return DecodedInfo{}, errors.New("decoded frame dimensions or order mismatch")
			}
			info.Frames++
			continue
		}
		if !strings.HasPrefix(line, "*") {
			continue
		}
		key, val, ok := strings.Cut(strings.TrimPrefix(line, "*"), ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Resolution":
			w, h, valid := parseWxH(strings.TrimSpace(val))
			if !valid {
				return DecodedInfo{}, errors.New("invalid avifdec resolution line")
			}
			info.Width, info.Height = w, h
		case "Bit Depth":
			depth, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil || (depth != 8 && depth != 10 && depth != 12) {
				return DecodedInfo{}, errors.New("invalid avifdec bit depth line")
			}
			info.BitDepth = depth
		case "Progressive":
			info.Progressive = strings.TrimSpace(val) == "Active"
		}
	}
	if info.Width <= 0 || info.Height <= 0 || info.BitDepth == 0 || info.Frames < 1 {
		return DecodedInfo{}, errors.New("incomplete avifdec info output")
	}
	return info, nil
}

func parseWxH(value string) (int, int, bool) {
	left, right, ok := strings.Cut(value, "x")
	if !ok {
		return 0, 0, false
	}
	w, errW := strconv.Atoi(strings.TrimSpace(left))
	h, errH := strconv.Atoi(strings.TrimSpace(right))
	return w, h, errW == nil && errH == nil && w > 0 && h > 0
}

func shouldVerifyLosslessPNG(r Request) bool {
	if r.Mode != Still || !r.Lossless {
		return false
	}
	if r.AlphaQuality != "" && r.AlphaQuality != "100" {
		return false
	}
	return r.YUV == "" || r.YUV == "auto" || r.YUV == "444"
}

func verifyLosslessPNG(ctx context.Context, decPath, inputPath, stagePath string, env []string) (bool, error) {
	srcImg, ok, err := read8BitPNG(inputPath)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	tmpDir, err := os.MkdirTemp("", "avifenc-verify-*")
	if err != nil {
		return false, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	decPNG := filepath.Join(tmpDir, "decoded.png")
	var stdout, stderr runner.Capture
	stdout.Limit, stderr.Limit = 1_000_000, 1_000_000
	res, err := runner.Run(ctx, runner.Program{
		Path:   decPath,
		Args:   []string{"-d", "8", "--", platform.FileArg(stagePath), decPNG},
		Env:    env,
		Stdout: &stdout,
		Stderr: &stderr,
	})
	if err != nil {
		return false, fmt.Errorf("avifdec lossless decode failed: %w", err)
	}
	if res.Signal != nil {
		return false, &WrapError{Outcome: contract.Outcome{Signal: contract.StopSignal(res.Signal)}}
	}
	if res.Exit != 0 {
		return false, fmt.Errorf("avifdec lossless decode exited %d", res.Exit)
	}
	dstImg, _, err := read8BitPNG(decPNG)
	if err != nil {
		return false, fmt.Errorf("decoded lossless PNG unreadable: %w", err)
	}
	if !pixelsEqual(srcImg, dstImg) {
		return false, errors.New("lossless output pixels do not match input PNG")
	}
	return true, nil
}

func read8BitPNG(path string) (image.Image, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	if !bytes.HasPrefix(raw, pngSignature) {
		return nil, false, nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false, err
	}
	switch img.(type) {
	case *image.RGBA64, *image.NRGBA64, *image.Gray16:
		return nil, false, nil
	}
	return img, true, nil
}

func pixelsEqual(a, b image.Image) bool {
	ba, bb := a.Bounds(), b.Bounds()
	if ba.Dx() != bb.Dx() || ba.Dy() != bb.Dy() {
		return false
	}
	for y := 0; y < ba.Dy(); y++ {
		for x := 0; x < ba.Dx(); x++ {
			r1, g1, b1, a1 := a.At(ba.Min.X+x, ba.Min.Y+y).RGBA()
			r2, g2, b2, a2 := b.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}
	return true
}
