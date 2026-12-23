package client

import (
	"slices"
	"strconv"
	"strings"
)

type SubtitleMatch struct {
	Score    float64  `json:"score"`
	Language string   `json:"language"`
	Provider string   `json:"provider"`
	Matches  []string `json:"matches"`
}

type VideoDownload struct {
	VideoName string
	Count     int
	Subtitles []SubtitleMatch
}

type IgnoredVideo struct {
	VideoName string
	Detail    string
}

type ParsedDownload struct {
	Collected          int
	Ignored            int
	Errors             int
	SawSummary         bool
	NoProviders        bool
	ErroredPaths       []string
	IgnoredVideos      []IgnoredVideo
	FailedProviders    []string
	DiscardedProviders []string
	Downloads          []VideoDownload
}

// ParseCacheClearOutput validates the stdout of subliminal cache --clear-subliminal.
func ParseCacheClearOutput(stdout []byte) error {
	lines := nonEmptyLines(string(stdout))
	if len(lines) != 1 || lines[0] != "Subliminal's cache cleared." {
		return &RuntimeError{MsgKey: "runtime_cache_output", Reason: "subliminal returned unexpected cache clear output"}
	}
	return nil
}

// ParseDownloadOutput parses subliminal download -vv stdout into typed records.
func ParseDownloadOutput(stdout []byte) (ParsedDownload, error) {
	var parsed ParsedDownload
	for rawLine := range strings.SplitSeq(string(stdout), "\n") {
		line := strings.TrimRight(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if err := parseDownloadLine(&parsed, line, trimmed); err != nil {
			return ParsedDownload{}, err
		}
	}
	if !parsed.SawSummary {
		return ParsedDownload{}, &RuntimeError{MsgKey: "runtime_collection_summary", Reason: "subliminal output lacked collection summary"}
	}
	return parsed, nil
}

func parseDownloadLine(parsed *ParsedDownload, line, trimmed string) error {
	if trimmed == "Collecting videos" || trimmed == "Downloading subtitles" {
		return nil
	}
	if trimmed == "No provider was selected to download subtitles." {
		parsed.NoProviders = true
		return nil
	}
	if _, ok := strings.CutPrefix(trimmed, "All ignored from "); ok {
		return nil
	}
	if _, ok := strings.CutPrefix(trimmed, "Insufficient data to process the guess for "); ok {
		return nil
	}
	if trimmed == "The guess must be an episode or a movie guess" {
		return nil
	}
	if match, ok := parseSubtitleMatchLine(line); ok {
		if len(parsed.Downloads) == 0 {
			return &RuntimeError{MsgKey: "runtime_subtitle_before_video", Reason: "subliminal printed a subtitle line before its video header"}
		}
		last := &parsed.Downloads[len(parsed.Downloads)-1]
		last.Subtitles = append(last.Subtitles, match)
		return nil
	}
	if collected, ignored, errCount, ok := parseSummaryLine(trimmed); ok {
		parsed.Collected = collected
		parsed.Ignored = ignored
		parsed.Errors = errCount
		parsed.SawSummary = true
		return nil
	}
	if path, ok := strings.CutSuffix(trimmed, " errored"); ok && path != "" {
		parsed.ErroredPaths = append(parsed.ErroredPaths, path)
		return nil
	}
	if name, detail, ok := parseIgnoredLine(trimmed); ok {
		parsed.IgnoredVideos = append(parsed.IgnoredVideos, IgnoredVideo{VideoName: name, Detail: detail})
		return nil
	}
	if failed, discarded, ok := parseProviderErrorsLine(trimmed); ok {
		for _, p := range failed {
			if !slices.Contains(parsed.FailedProviders, p) {
				parsed.FailedProviders = append(parsed.FailedProviders, p)
			}
		}
		for _, p := range discarded {
			if !slices.Contains(parsed.DiscardedProviders, p) {
				parsed.DiscardedProviders = append(parsed.DiscardedProviders, p)
			}
		}
		return nil
	}
	if count, videoName, ok := parseVideoDownloadHeader(trimmed); ok {
		parsed.Downloads = append(parsed.Downloads, VideoDownload{
			VideoName: videoName,
			Count:     count,
			Subtitles: []SubtitleMatch{},
		})
		return nil
	}
	return &RuntimeError{MsgKey: "runtime_unexpected_download", Outside: trimmed, Reason: "subliminal returned unexpected download output: " + trimmed}
}

func parseSummaryLine(line string) (collected, ignored, errs int, ok bool) {
	part1, rest, found := strings.Cut(line, " / ")
	if !found {
		return 0, 0, 0, false
	}
	part2, part3, found := strings.Cut(rest, " / ")
	if !found {
		return 0, 0, 0, false
	}
	c, ok1 := parseCountUnit(part1, "video", "collected")
	ig, ok2 := parseCountUnit(part2, "video", "ignored")
	er, ok3 := parseCountUnit(part3, "error", "")
	if !ok1 || !ok2 || !ok3 {
		return 0, 0, 0, false
	}
	return c, ig, er, true
}

func parseCountUnit(segment, noun, tail string) (int, bool) {
	fields := strings.Fields(segment)
	wantFields := 2
	if tail != "" {
		wantFields = 3
	}
	if len(fields) != wantFields {
		return 0, false
	}
	n, err := strconv.Atoi(fields[0])
	if err != nil || n < 0 {
		return 0, false
	}
	if fields[1] != noun && fields[1] != noun+"s" {
		return 0, false
	}
	if tail != "" && fields[2] != tail {
		return 0, false
	}
	return n, true
}

func parseIgnoredLine(line string) (string, string, bool) {
	if len(line) < 2 || (line[0] != '\'' && line[0] != '"') {
		return "", "", false
	}
	quote := line[0]
	sep := string(quote) + " ignored - "
	rawName, detail, found := strings.Cut(line[1:], sep)
	if !found || rawName == "" {
		return "", "", false
	}
	return unescapePythonRepr(rawName), detail, true
}

func unescapePythonRepr(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '\\', '\'', '"':
				b.WriteByte(s[i+1])
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 'r':
				b.WriteByte('\r')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case 'x':
				if r, ok := parseHexRune(s, i+2, 2); ok {
					b.WriteRune(r)
					i += 3
					continue
				}
			case 'u':
				if r, ok := parseHexRune(s, i+2, 4); ok {
					writePythonReprRune(&b, r)
					i += 5
					continue
				}
			case 'U':
				if r, ok := parseHexRune(s, i+2, 8); ok {
					writePythonReprRune(&b, r)
					i += 9
					continue
				}
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func writePythonReprRune(b *strings.Builder, r rune) {
	// Python PEP 383 surrogateescape encodes raw non-UTF-8 path bytes as U+DC80..U+DCFF.
	if r >= 0xdc80 && r <= 0xdcff {
		b.WriteByte(byte(r - 0xdc00))
		return
	}
	b.WriteRune(r)
}

func parseHexRune(s string, start, width int) (rune, bool) {
	if start+width > len(s) {
		return 0, false
	}
	n, err := strconv.ParseUint(s[start:start+width], 16, 32)
	if err != nil {
		return 0, false
	}
	return rune(n), true
}

func parseProviderErrorsLine(line string) (failed, discarded []string, ok bool) {
	const singlePrefix = "These providers had an error and found no subtitles: "
	if rest, found := strings.CutPrefix(line, singlePrefix); found {
		names := splitProviderNames(rest)
		return names, nil, len(names) > 0
	}
	const skippedPrefix = "These providers had an error and were skipped for the rest of the download: "
	const somePrefix = "These providers had an error on some videos: "
	const suffix = " Some subtitles can be missing."
	body, found := strings.CutSuffix(line, suffix)
	if !found {
		return nil, nil, false
	}
	matched := false
	for body != "" {
		body = strings.TrimSpace(body)
		if rest, okSkip := strings.CutPrefix(body, skippedPrefix); okSkip {
			seg, next, hasDot := strings.Cut(rest, ".")
			if !hasDot {
				return nil, nil, false
			}
			names := splitProviderNames(seg)
			discarded = append(discarded, names...)
			failed = append(failed, names...)
			body = next
			matched = true
			continue
		}
		if rest, okSome := strings.CutPrefix(body, somePrefix); okSome {
			seg, next, hasDot := strings.Cut(rest, ".")
			if !hasDot {
				return nil, nil, false
			}
			failed = append(failed, splitProviderNames(seg)...)
			body = next
			matched = true
			continue
		}
		return nil, nil, false
	}
	return failed, discarded, matched && len(failed) > 0
}

func splitProviderNames(segment string) []string {
	segment = strings.TrimSuffix(strings.TrimSpace(segment), ".")
	var names []string
	for item := range strings.SplitSeq(segment, ",") {
		if name := strings.TrimSpace(item); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func parseVideoDownloadHeader(line string) (int, string, bool) {
	left, videoName, found := strings.Cut(line, " downloaded for ")
	if !found || videoName == "" {
		return 0, "", false
	}
	count, ok := parseCountUnit(left, "subtitle", "")
	if !ok {
		return 0, "", false
	}
	return count, videoName, true
}

func parseSubtitleMatchLine(line string) (SubtitleMatch, bool) {
	rest, ok := strings.CutPrefix(line, "  - [")
	if !ok {
		return SubtitleMatch{}, false
	}
	scoreText, afterScore, found := strings.Cut(rest, "] ")
	if !found {
		return SubtitleMatch{}, false
	}
	score, err := strconv.ParseFloat(strings.TrimSpace(scoreText), 64)
	if err != nil {
		return SubtitleMatch{}, false
	}
	lang, afterLang, found := strings.Cut(afterScore, " subtitle from ")
	if !found || lang == "" {
		return SubtitleMatch{}, false
	}
	providerName, afterProvider, found := strings.Cut(afterLang, " (match on ")
	if !found || providerName == "" {
		return SubtitleMatch{}, false
	}
	matchesText, closed := strings.CutSuffix(afterProvider, ")")
	if !closed {
		return SubtitleMatch{}, false
	}
	matches := []string{}
	for item := range strings.SplitSeq(matchesText, ",") {
		if m := strings.TrimSpace(item); m != "" {
			matches = append(matches, m)
		}
	}
	return SubtitleMatch{Score: score, Language: lang, Provider: providerName, Matches: matches}, true
}
