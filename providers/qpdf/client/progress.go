package client

import (
	"strconv"
	"strings"
)

// ProgressUpdate records one parsed qpdf write-progress event for display rendering.
type ProgressUpdate struct {
	Output  string
	Percent int
}

func writeProgress(opts CommonOpts, output string, stdout []byte) ([]string, []ProgressUpdate) {
	if !opts.Progress {
		return nil, nil
	}
	const marker = ": write progress: "
	var progress []string
	var updates []ProgressUpdate
	for line := range strings.SplitSeq(string(stdout), "\n") {
		if _, qpdf := strings.CutPrefix(line, "qpdf: "); !qpdf {
			continue
		}
		index := strings.LastIndex(line, marker)
		if index < 0 {
			continue
		}
		percent, found := strings.CutSuffix(line[index+len(marker):], "%")
		n, err := strconv.Atoi(percent)
		if found && err == nil && n >= 0 && n <= 100 {
			progress = append(progress, "qpdf: "+output+marker+percent+"%")
			updates = append(updates, ProgressUpdate{Output: output, Percent: n})
		}
	}
	return progress, updates
}
