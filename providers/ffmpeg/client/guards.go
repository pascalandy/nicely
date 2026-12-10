package client

import (
	"path/filepath"
	"slices"
	"strings"
)

var blockedMultiFileMuxers = []string{
	"dash",
	"fifo",
	"fifo_test",
	"hds",
	"hls",
	"image2",
	"image2pipe",
	"segment",
	"smoothstreaming",
	"ssegment",
	"stream_segment",
	"tee",
	"webm_chunk",
}

var blockedMultiFileExts = []string{
	".avif", ".bmp", ".chk", ".dpx", ".exr", ".hdr", ".im1", ".im24", ".im8",
	".j2c", ".j2k", ".jls", ".jp2", ".jpeg", ".jpg", ".jxl", ".jxs", ".ljpg",
	".m3u8", ".mpd", ".pam", ".pbm", ".pcx", ".pfm", ".pgm", ".pgmyuv", ".phm",
	".pix", ".png", ".ppm", ".qoi", ".ras", ".rs", ".sgi", ".sun", ".sunras",
	".tga", ".tif", ".tiff", ".vbn", ".wbmp", ".xbm", ".xface", ".xwd", ".y",
}

var blockedFileWritingFilters = []string{
	"ametadata",
	"apsnr",
	"asendcmd",
	"curves",
	"deshake",
	"firequalizer",
	"libvmaf",
	"libvmaf_cuda",
	"loudnorm",
	"metadata",
	"paletteuse",
	"psnr",
	"sendcmd",
	"signature",
	"ssim",
	"ssim360",
	"vidstabdetect",
	"vmaf",
	"vmafmotion",
	"whisper",
	"xpsnr",
}

var blockedFilterOptionKeys = []string{
	"debug_kdtree",
	"destination",
	"dumpfile",
	"file",
	"filename",
	"log_path",
	"plot",
	"result",
	"stats_file",
}

// ValidateSingleFileOutputFormat rejects multi-file muxers and extensions on single-file outputs.
func ValidateSingleFileOutputFormat(format, output string) error {
	if format != "" {
		if slices.Contains(blockedMultiFileMuxers, strings.ToLower(strings.TrimSpace(format))) {
			return &UsageError{
				Name:    "format",
				HintKey: "single_file_format",
				Reason:  "multi-file muxers are not supported on single-file outputs",
			}
		}
		return nil
	}
	if output == "" {
		return nil
	}
	if extBlocked(output) {
		return &UsageError{
			Name:    "output",
			HintKey: "single_file_format",
			Reason:  "output extension selects a multi-file muxer",
		}
	}
	if resolved, err := resolveDestination(output); err == nil && resolved != output && extBlocked(resolved) {
		return &UsageError{
			Name:    "output",
			HintKey: "single_file_format",
			Reason:  "resolved output extension selects a multi-file muxer",
		}
	}
	return nil
}

func extBlocked(path string) bool {
	ext := strings.ToLower(filepath.Ext(filepath.Base(path)))
	return ext != "" && slices.Contains(blockedMultiFileExts, ext)
}

// ValidateFilterGraph rejects filters and options that write undeclared auxiliary files.
func ValidateFilterGraph(graph, field string) error {
	if graph == "" {
		return nil
	}
	for _, chain := range splitFilterTokens(graph, ';') {
		for _, node := range splitFilterTokens(chain, ',') {
			if err := validateFilterNode(node, field); err != nil {
				return err
			}
		}
	}
	return nil
}

// ValidateScaleArgs validates arguments passed to video frames --scale (single scale filter only).
func ValidateScaleArgs(scale, field string) error {
	if scale == "" {
		return nil
	}
	if len(splitFilterTokens(scale, ',')) > 1 || len(splitFilterTokens(scale, ';')) > 1 {
		return &UsageError{
			Name:    field,
			HintKey: "filter_side_effect",
			Reason:  "scale accepts only scale filter arguments, not chained filters",
		}
	}
	return ValidateFilterGraph("scale="+scale, field)
}

func validateFilterNode(raw, field string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	// Strip leading pad labels such as [0:v][1:v].
	for len(trimmed) > 0 && trimmed[0] == '[' {
		end := strings.IndexByte(trimmed, ']')
		if end < 0 {
			break
		}
		trimmed = strings.TrimSpace(trimmed[end+1:])
	}
	// Strip trailing pad labels such as [out].
	for len(trimmed) > 0 && trimmed[len(trimmed)-1] == ']' {
		start := strings.LastIndexByte(trimmed, '[')
		if start < 0 {
			break
		}
		trimmed = strings.TrimSpace(trimmed[:start])
	}
	if trimmed == "" {
		return nil
	}
	namePart, argPart, hasArgs := cutFilterEquals(trimmed)
	canonical := canonicalFilterName(namePart)
	if canonical == "" || canonical == "sws_flags" {
		return nil
	}
	if slices.Contains(blockedFileWritingFilters, canonical) {
		return &UsageError{
			Name:    field,
			HintKey: "filter_side_effect",
			Reason:  "filters that write auxiliary files are not allowed",
		}
	}
	if !hasArgs {
		return nil
	}
	for _, opt := range splitFilterTokens(argPart, ':') {
		k, _, ok := cutFilterEquals(opt)
		if !ok {
			continue
		}
		key := strings.ToLower(unquoteFilterToken(k))
		if slices.Contains(blockedFilterOptionKeys, key) {
			return &UsageError{
				Name:    field,
				HintKey: "filter_side_effect",
				Reason:  "filter options that write auxiliary files are not allowed",
			}
		}
	}
	return nil
}

func canonicalFilterName(raw string) string {
	clean := unquoteFilterToken(raw)
	if base, _, hasInstance := strings.Cut(clean, "@"); hasInstance {
		clean = base
	}
	return strings.ToLower(strings.TrimSpace(clean))
}

func unquoteFilterToken(raw string) string {
	var b strings.Builder
	inSingle := false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
				continue
			}
			b.WriteByte(ch)
			continue
		}
		switch ch {
		case '\'':
			inSingle = true
		case '\\':
			if i+1 < len(raw) {
				i++
				b.WriteByte(raw[i])
			}
		case '"':
			// Strip double quotes defensively in case callers wrap names.
		default:
			b.WriteByte(ch)
		}
	}
	return strings.TrimSpace(b.String())
}

func splitFilterTokens(s string, sep byte) []string {
	var parts []string
	start := 0
	inSingle := false
	bracketDepth := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		switch ch {
		case '\\':
			i++
		case '\'':
			inSingle = true
		case '[':
			bracketDepth++
		case ']':
			if bracketDepth > 0 {
				bracketDepth--
			}
		case sep:
			if bracketDepth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	return parts
}

func cutFilterEquals(s string) (string, string, bool) {
	inSingle := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		switch ch {
		case '\\':
			i++
		case '\'':
			inSingle = true
		case '=':
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// ValidateDuration validates FFmpeg duration syntax: [+-](HH:MM:SS[.frac] | S+[.frac][s|ms|us]).
func ValidateDuration(value, field string) error {
	if value == "" {
		return nil
	}
	s := value
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	if s == "" {
		return &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
	}
	if strings.IndexByte(s, ':') >= 0 {
		if !validSexagesimal(s) {
			return &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
		}
		return nil
	}
	if rest, ok := strings.CutSuffix(s, "ms"); ok {
		s = rest
	} else if rest, ok := strings.CutSuffix(s, "us"); ok {
		s = rest
	} else if rest, ok := strings.CutSuffix(s, "s"); ok {
		s = rest
	}
	if !validDecimal(s) {
		return &UsageError{Name: field, HintKey: "duration", Reason: "invalid ffmpeg duration"}
	}
	return nil
}

func validSexagesimal(s string) bool {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return false
	}
	for i := range len(parts) - 1 {
		if !allDigits(parts[i]) {
			return false
		}
	}
	return validDecimal(parts[len(parts)-1])
}

func validDecimal(s string) bool {
	if s == "" {
		return false
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if !hasDot {
		return allDigits(whole)
	}
	if whole == "" && frac == "" {
		return false
	}
	if whole != "" && !allDigits(whole) {
		return false
	}
	return frac == "" || allDigits(frac)
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
