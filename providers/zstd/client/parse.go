package client

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// ParseTestByteCount parses the exact decoded byte count reported by LC_ALL=C zstd -v --test.
func ParseTestByteCount(input string, stderr []byte) (int64, error) {
	text := strings.ReplaceAll(string(stderr), "\r", "")
	for _, prefix := range []string{platform.FileArg(input), input} {
		if prefix == "" {
			continue
		}
		idx := strings.LastIndex(text, prefix)
		if idx < 0 {
			continue
		}
		rest := strings.TrimLeft(text[idx+len(prefix):], " ")
		rest, hasColon := strings.CutPrefix(rest, ":")
		if !hasColon {
			continue
		}
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[:nl]
		}
		numStr, ok := strings.CutSuffix(strings.TrimSpace(rest), " bytes")
		if !ok {
			return 0, &RuntimeError{Err: fmt.Errorf("missing byte unit in zstd -v --test output")}
		}
		n, err := strconv.ParseInt(strings.TrimSpace(numStr), 10, 64)
		if err != nil || n < 0 {
			return 0, &RuntimeError{Err: fmt.Errorf("invalid byte count in zstd -v --test output")}
		}
		return n, nil
	}
	return 0, &RuntimeError{Err: fmt.Errorf("malformed zstd -v --test output")}
}

// ParseVerboseListing parses exact byte counts from LC_ALL=C zstd -l -v output.
// It strips the echoed filename prefix first so newlines in filenames cannot inject metadata lines.
func ParseVerboseListing(input string, stdout []byte) (ListResult, error) {
	text := stripListingFilename(input, string(stdout))
	var frames int64
	var comp int64
	var uncomp int64
	var started, hasFrames, hasComp, hasUncomp bool

	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !started {
			if !strings.HasPrefix(trimmed, "# Zstandard Frames:") {
				return ListResult{}, &RuntimeError{Err: fmt.Errorf("unexpected zstd -l -v header")}
			}
			started = true
		}
		switch {
		case strings.HasPrefix(trimmed, "# Zstandard Frames:"):
			if hasFrames {
				return ListResult{}, &RuntimeError{Err: fmt.Errorf("duplicate frame header in zstd -l -v")}
			}
			raw := strings.TrimSpace(strings.TrimPrefix(trimmed, "# Zstandard Frames:"))
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 1 {
				return ListResult{}, &RuntimeError{Err: fmt.Errorf("invalid frame count in zstd -l -v")}
			}
			frames, hasFrames = n, true
		case strings.HasPrefix(trimmed, "Compressed Size:"):
			n, err := parseParenBytes(trimmed)
			if err != nil {
				return ListResult{}, &RuntimeError{Err: err}
			}
			comp, hasComp = n, true
		case strings.HasPrefix(trimmed, "Decompressed Size:"):
			n, err := parseParenBytes(trimmed)
			if err != nil {
				return ListResult{}, &RuntimeError{Err: err}
			}
			uncomp, hasUncomp = n, true
		}
	}
	if !hasFrames || !hasComp {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("malformed zstd -l -v output")}
	}
	return ListResult{
		Input:                 input,
		Frames:                frames,
		CompressedBytes:       comp,
		UncompressedBytes:     uncomp,
		UncompressedSizeKnown: hasUncomp,
	}, nil
}

func stripListingFilename(input, text string) string {
	for _, prefix := range []string{platform.FileArg(input), input} {
		if prefix == "" || !strings.HasPrefix(text, prefix) {
			continue
		}
		rest := text[len(prefix):]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 && strings.TrimSpace(rest[:nl]) == "" {
			return rest[nl+1:]
		}
	}
	return text
}

func parseParenBytes(line string) (int64, error) {
	open := strings.LastIndex(line, "(")
	closeIdx := strings.LastIndex(line, ")")
	if open < 0 || closeIdx <= open {
		return 0, fmt.Errorf("missing byte count in %q", line)
	}
	inner := strings.TrimSpace(line[open+1 : closeIdx])
	numStr, ok := strings.CutSuffix(inner, " B")
	if !ok {
		return 0, fmt.Errorf("missing byte unit in %q", line)
	}
	n, err := strconv.ParseInt(strings.TrimSpace(numStr), 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid byte count in %q", line)
	}
	return n, nil
}
