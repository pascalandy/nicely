package client

import (
	"strconv"
	"strings"
)

func writeProgress(opts CommonOpts, output string, stdout []byte) []string {
	if !opts.Progress {
		return nil
	}
	const marker = ": write progress: "
	var progress []string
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
		}
	}
	return progress
}
