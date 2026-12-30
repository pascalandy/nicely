package client

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strconv"
)

func mediaArgs(ref, kind string) []string {
	args := []string{"-nostdin", "-hide_banner", "-nostats", "-stats_period", "3600", "-progress", "pipe:1", "-v", "level+info", "-xerror", "-protocol_whitelist", "file", "-i", ref}
	if kind == "extract" {
		args = append(args, "-map", "0:s:0", "-c:s", "srt")
	} else {
		// Decode audio and keep reading packets even for subtitle-only references.
		args = append(args, "-map", "0:a?", "-map", "0:s?", "-c:s", "copy")
	}
	return append(args, "-f", "null", "-")
}

var (
	duration = regexp.MustCompile(`(?m)^\[info\]\s+Duration: (\d+):(\d+):(\d+)\.(\d\d),`)
	elapsed  = regexp.MustCompile(`(?m)^out_time_us=(\d+)`)
)

func completeMedia(ref string, diagnostics, progress []byte) bool {
	// The demuxer can report errors even when FFmpeg exits successfully.
	if bytes.Contains(diagnostics, []byte("[error]")) || !bytes.Contains(progress, []byte("progress=end")) {
		return false
	}
	// A movie can legitimately have shorter audio or sparse subtitles.
	switch filepath.Ext(ref) {
	case ".flac", ".mp3", ".wav", ".m4a":
	default:
		return true
	}
	fields := duration.FindSubmatch(diagnostics)
	if fields == nil || bytes.Contains(diagnostics, []byte("Estimating duration from bitrate")) {
		return true
	}
	times := elapsed.FindAllSubmatch(progress, -1)
	if len(times) == 0 {
		return false
	}
	var centis int64
	for i, base := range []int64{1, 60, 60, 100} {
		v, _ := strconv.ParseInt(string(fields[i+1]), 10, 64)
		centis = centis*base + v
	}
	us, err := strconv.ParseInt(string(times[len(times)-1][1]), 10, 64)
	// Allow codec padding and rounding of the displayed duration.
	return err == nil && us+100_000 >= centis*10_000
}
