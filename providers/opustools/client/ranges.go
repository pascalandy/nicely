package client

import (
	"bufio"
	"fmt"
	"io"
)

// readRanges checks the lines of --save-range: one for each packet, which starts with its samples and its bytes.
func readRanges(r io.Reader, packets, size int64) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var samples, bytes int64
		if n, _ := fmt.Sscanf(lines.Text(), "%d, %d, [[", &samples, &bytes); n != 2 || samples < 1 || bytes < 1 {
			return errDrift
		}
		packets--
		size -= bytes
	}
	if lines.Err() != nil || packets != 0 || size != 0 {
		return errDrift
	}
	return nil
}
