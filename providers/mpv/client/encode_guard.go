package client

import (
	"path/filepath"
	"slices"
	"strings"
)

var (
	multiFileMuxers = []string{
		"dash", "fifo", "hds", "hls", "image2", "segment", "smoothstreaming",
		"ssegment", "stream_segment", "tee", "webm_chunk", "webm_dash_manifest",
	}
	// Extensions FFmpeg autodetects to the multi-file muxers above (dash, hds, hls, image2, webm_chunk, webm_dash_manifest).
	multiFileExts = []string{
		".avif", ".bmp", ".chk", ".dpx", ".exr", ".f4m", ".hdr", ".im1", ".im8", ".im24",
		".j2c", ".j2k", ".jls", ".jp2", ".jpeg", ".jpg", ".jxl", ".jxs", ".ljpg", ".m3u8",
		".mpd", ".pam", ".pbm", ".pcx", ".pfm", ".pgm", ".pgmyuv", ".phm", ".pix", ".png",
		".ppm", ".qoi", ".ras", ".rs", ".sgi", ".sun", ".sunras", ".tga", ".tif", ".tiff",
		".vbn", ".wbmp", ".xbm", ".xface", ".xml", ".xwd", ".y",
	}
	sideFileOptKeys = []string{
		"2pass", "analysis-load", "analysis-reuse-file", "analysis-save",
		"analysis_load", "analysis_reuse_file", "analysis_save",
		"chunk_start_index", "cqmfile", "csv", "dump", "dumpfile",
		"fifo_format", "file", "filename", "first-pass", "first_pass", "fpf",
		"header", "log", "logfile", "mbtree", "nalu-file", "nalu_file",
		"pass", "passlog", "passlogfile", "path", "qpfile", "recon", "reconfile",
		"sdp_file", "second-pass", "second_pass", "stat-file", "stat_file",
		"stats", "tcfile", "var_stream_map", "vstats", "vstats_file",
		"x265-stats", "x265_stats",
	}
	sideFileOptPrefixes = []string{
		"analysis-save", "analysis_save", "csv-", "csv_", "dash_", "dump-", "dump_",
		"fifo_", "hds_", "hls_", "passlog", "segment_", "stats-", "stats_", "tee_",
	}
	sideFileOptSuffixes = []string{
		"-dir", "_dir", "-file", "_file", "-filename", "_filename",
		"-list", "_list", "-log", "_log", "-name", "_name",
		"-path", "_path", "-stats", "_stats", "-template", "_template",
	}
	fileWritingFilters = []string{
		"ametadata", "libvmaf", "metadata", "psnr", "showspectrumpic",
		"showwavespic", "signature", "ssim", "vidstabdetect", "vmafmotion",
	}
	pathValuePrefixes = []string{"/", "./", "../", "~/", "file:"}
)

func validateSingleFileMuxer(format, output, resolved string) error {
	if format != "" {
		if slices.Contains(multiFileMuxers, strings.ToLower(strings.TrimSpace(format))) {
			return &UsageError{Name: "format", HintKey: "single_file_muxer", Reason: "multi-file muxers cannot be staged safely"}
		}
		return nil
	}
	for _, path := range []string{output, resolved} {
		if slices.Contains(multiFileExts, strings.ToLower(filepath.Ext(path))) {
			return &UsageError{Name: "output", HintKey: "single_file_muxer", Reason: "multi-file muxers cannot be staged safely"}
		}
	}
	return nil
}

func validateSingleFileAVOpts(flagName string, opts []string) error {
	for _, kv := range opts {
		key, val, found := strings.Cut(kv, "=")
		if !found {
			continue
		}
		if err := checkAVOptPair(flagName, key, val); err != nil {
			return err
		}
	}
	return nil
}

func validateSingleFileFilters(flagName string, filters []string) error {
	for _, expr := range filters {
		if hasMPVLengthQuote(expr) {
			return &UsageError{Name: flagName, HintKey: "single_file_muxer", Reason: "filter options that write additional files cannot be staged safely"}
		}
		for _, tok := range splitFilterTokens(expr) {
			trimmed := strings.Trim(strings.TrimSpace(tok), `"'`)
			if trimmed == "" {
				continue
			}
			if looksLikeFilePath(trimmed) {
				return &UsageError{Name: flagName, HintKey: "single_file_muxer", Reason: "filter options that write additional files cannot be staged safely"}
			}
			for _, seg := range strings.Split(trimmed, "=") {
				s := strings.Trim(strings.TrimSpace(seg), `"'`)
				if s == "" {
					continue
				}
				if looksLikeFilePath(s) {
					return &UsageError{Name: flagName, HintKey: "single_file_muxer", Reason: "filter options that write additional files cannot be staged safely"}
				}
				base, _, _ := strings.Cut(strings.ToLower(s), "@")
				if slices.Contains(fileWritingFilters, base) || isSideFileOptKey(base) {
					return &UsageError{Name: flagName, HintKey: "single_file_muxer", Reason: "filter options that write additional files cannot be staged safely"}
				}
			}
		}
	}
	return nil
}

// hasMPVLengthQuote reports whether s contains mpv's %<digits>% length-prefixed quoting syntax.
func hasMPVLengthQuote(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			continue
		}
		j := i + 1
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > i+1 && j < len(s) && s[j] == '%' {
			return true
		}
	}
	return false
}

func checkAVOptPair(flagName, key, val string) error {
	k := strings.ToLower(strings.TrimSpace(key))
	v := strings.TrimSpace(val)
	if isSideFileOptKey(k) || isDisallowedCodecFlags(k, v) || looksLikeFilePath(v) {
		return &UsageError{Name: flagName, HintKey: "single_file_muxer", Reason: "options that write additional files cannot be staged safely"}
	}
	// Inspect nested colon/comma/semicolon-separated codec param lists such as x264-params or x265-params.
	if hasNestedParams(k, v) {
		for _, part := range splitParamTokens(v) {
			trimmed := strings.TrimSpace(part)
			if looksLikeFilePath(trimmed) {
				return &UsageError{Name: flagName, HintKey: "single_file_muxer", Reason: "options that write additional files cannot be staged safely"}
			}
			if subKey, subVal, ok := strings.Cut(trimmed, "="); ok {
				if err := checkAVOptPair(flagName, subKey, subVal); err != nil {
					return err
				}
				continue
			}
			bare := strings.ToLower(trimmed)
			if bare == "pass1" || bare == "pass2" || isSideFileOptKey(bare) {
				return &UsageError{Name: flagName, HintKey: "single_file_muxer", Reason: "options that write additional files cannot be staged safely"}
			}
		}
	}
	return nil
}

func isSideFileOptKey(k string) bool {
	if slices.Contains(sideFileOptKeys, k) {
		return true
	}
	for _, p := range sideFileOptPrefixes {
		if _, ok := strings.CutPrefix(k, p); ok {
			return true
		}
	}
	for _, s := range sideFileOptSuffixes {
		if _, ok := strings.CutSuffix(k, s); ok {
			return true
		}
	}
	return false
}

// isDisallowedCodecFlags allows only symbolic flag names (excluding pass1 and pass2),
// blocking numeric bitmasks and arithmetic expressions such as 512 or 256+256.
func isDisallowedCodecFlags(k, v string) bool {
	if k != "flags" && k != "flags2" && k != "fflags" {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(v))
	if lower == "" {
		return false
	}
	for _, r := range lower {
		isLetter := r >= 'a' && r <= 'z'
		isDigit := r >= '0' && r <= '9'
		if !isLetter && !isDigit && r != '_' && r != '+' && r != '-' {
			return true
		}
	}
	tokens := strings.FieldsFunc(lower, func(r rune) bool { return r == '+' || r == '-' })
	if len(tokens) == 0 {
		return true
	}
	for _, tok := range tokens {
		if tok == "" || tok == "pass1" || tok == "pass2" {
			return true
		}
		if tok[0] < 'a' || tok[0] > 'z' {
			return true
		}
	}
	return false
}

func looksLikeFilePath(v string) bool {
	lower := strings.ToLower(strings.Trim(v, `"'`))
	for _, p := range pathValuePrefixes {
		if _, ok := strings.CutPrefix(lower, p); ok {
			return true
		}
	}
	return false
}

func hasNestedParams(k, v string) bool {
	for _, s := range []string{"-params", "_params", "opts"} {
		if _, ok := strings.CutSuffix(k, s); ok {
			return true
		}
	}
	return (strings.IndexByte(v, ':') >= 0 || strings.IndexByte(v, ',') >= 0 || strings.IndexByte(v, ';') >= 0) &&
		strings.IndexByte(v, '=') >= 0
}

func splitParamTokens(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool {
		return r == ':' || r == ',' || r == ';'
	})
}

func splitFilterTokens(expr string) []string {
	return strings.FieldsFunc(expr, func(r rune) bool {
		return r == ':' || r == ',' || r == ';' || r == '[' || r == ']' || r == '"' || r == '\''
	})
}
