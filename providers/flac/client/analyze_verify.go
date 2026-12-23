package client

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// VerifyAnalysisReport strictly validates flac --analyze output against FLAC STREAMINFO
// and returns the summed sample count across all analyzed frames.
func VerifyAnalysisReport(path string, si StreamInfo) (uint64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var (
		frameCount     int
		totalSamples   uint64
		subframesInCur int
	)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "frame=") {
			if frameCount > 0 && subframesInCur < si.Channels {
				return 0, fmt.Errorf("analysis frame %d missing subframes", frameCount-1)
			}
			fields := map[string]string{}
			for part := range strings.SplitSeq(line, "\t") {
				if k, v, ok := strings.Cut(part, "="); ok {
					fields[k] = v
				}
			}
			idx, e0 := strconv.Atoi(fields["frame"])
			bits, e1 := strconv.Atoi(fields["bits"])
			bs, e2 := strconv.ParseUint(fields["blocksize"], 10, 64)
			sr, e3 := strconv.Atoi(fields["sample_rate"])
			ch, e4 := strconv.Atoi(fields["channels"])
			if e0 != nil || e1 != nil || e2 != nil || e3 != nil || e4 != nil ||
				idx != frameCount || bits <= 0 || bs == 0 || sr != si.SampleRate || ch != si.Channels {
				return 0, fmt.Errorf("malformed analysis frame header: %q", line)
			}
			frameCount++
			totalSamples += bs
			subframesInCur = 0
		} else if strings.HasPrefix(line, "\tsubframe=") {
			subframesInCur++
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	if frameCount == 0 || subframesInCur < si.Channels {
		return 0, fmt.Errorf("incomplete analysis report: %d frames", frameCount)
	}
	if si.TotalSamples > 0 && totalSamples != si.TotalSamples {
		return 0, fmt.Errorf("analysis sample total %d does not match STREAMINFO %d", totalSamples, si.TotalSamples)
	}
	return totalSamples, nil
}
