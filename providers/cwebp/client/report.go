package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	errMalformed  = errors.New("unexpected encoder report")
	dimensionLine = regexp.MustCompile(`(?m)^Dimension: (\d+) x (\d+)(?: \(with alpha\))?$`)
)

func dimensions(log []byte) (int, int, error) {
	m := dimensionLine.FindAllSubmatch(log, -1)
	if len(m) != 1 {
		return 0, 0, errMalformed
	}
	w, _ := strconv.Atoi(string(m[0][1]))
	h, _ := strconv.Atoi(string(m[0][2]))
	if w < 1 || h < 1 || w > 16383 || h > 16383 {
		return 0, 0, errMalformed
	}
	return w, h, nil
}

func decoded(end wrap.Ended, w, h int) error {
	if end.Exit != 0 || !strings.Contains(string(end.Stderr), fmt.Sprintf("can be decoded (dimensions: %d x %d ", w, h)) {
		return errMalformed
	}
	return nil
}

func checkPGM(r io.Reader, w, h int, alpha bool) error {
	w += w % 2
	height := h + (h+1)/2
	if alpha {
		height += h
	}
	header := fmt.Sprintf("P5\n%d %d\n255\n", w, height)
	buf := make([]byte, len(header))
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	n, err := io.Copy(io.Discard, r)
	if err != nil || string(buf) != header || n != int64(w*height) {
		return errMalformed
	}
	return nil
}

// MeasureResult holds one size estimate, distortion score or block map.
type MeasureResult struct {
	Bytes  int64
	Total  float64
	Rows   int
	Blocks string
}

// Measure encodes without writing a file.
func (c Client) Measure(ctx context.Context, call provider.Call, verb, input, mode string) (MeasureResult, error) {
	args, err := prepare(input, nil)
	if err != nil {
		return MeasureResult{}, err
	}
	switch verb {
	case "map":
		if len(mode) != 1 || mode < "1" || mode > "6" {
			return MeasureResult{}, invalid
		}
		args = append(args, "-map", mode)
	case "estimate":
		args = append(args, "-short")
	case "psnr", "ssim", "lsim":
		args = append(args, "-print_"+verb)
	default:
		return MeasureResult{}, invalid
	}
	log, err := c.run(ctx, call, input, args...)
	if err != nil {
		return MeasureResult{}, err
	}
	return parse(log, verb, mode)
}

func parse(log []byte, verb, mode string) (MeasureResult, error) {
	var result MeasureResult
	text := strings.TrimSpace(string(log))
	if verb == "estimate" {
		if !regexp.MustCompile(`^\d+ +\d+\.\d+$`).MatchString(text) {
			return result, errMalformed
		}
		if _, err := fmt.Sscan(text, &result.Bytes, &result.Total); err != nil || result.Bytes <= 0 {
			return result, errMalformed
		}
		return result, nil
	}
	w, h, err := dimensions(log)
	if err != nil {
		return result, err
	}
	lines := strings.Split(text, "\n")
	if verb == "map" {
		rows := (h + 15) / 16
		if len(lines) <= rows {
			return result, errMalformed
		}
		blocks := lines[len(lines)-rows:]
		for i, row := range blocks {
			blocks[i] = strings.TrimSpace(row)
			count := len(strings.Fields(row))
			if mode == "1" || mode == "2" {
				count = len(blocks[i])
			}
			if count != (w+15)/16 {
				return result, errMalformed
			}
		}
		return MeasureResult{Rows: rows, Blocks: strings.Join(blocks, "\n")}, nil
	}
	line := lines[len(lines)-1]
	m := regexp.MustCompile(`^([A-Z]+): B:[0-9.]+ G:[0-9.]+ R:[0-9.]+ A:[0-9.]+ +Total:(\d+\.\d+)$`).FindStringSubmatch(line)
	if len(m) != 3 || m[1] != strings.ToUpper(verb) {
		return result, errMalformed
	}
	result.Total, err = strconv.ParseFloat(m[2], 64)
	return result, err
}
