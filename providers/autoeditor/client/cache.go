package client

import (
	"context"
	"math"
	"strconv"
	"strings"
)

// CacheEntry holds one cached analysis entry reported by `auto-editor cache`.
type CacheEntry struct {
	Key       string `json:"key"`
	SizeText  string `json:"size_text"`
	SizeBytes int64  `json:"size_bytes"`
}

// CacheListResult holds the parsed contents of `auto-editor cache`.
type CacheListResult struct {
	Entries    []CacheEntry `json:"entries"`
	TotalText  string       `json:"total_text"`
	TotalBytes int64        `json:"total_bytes"`
}

// CacheList lists auto-editor cache entries after stripping ANSI escape codes.
func (c *Client) CacheList(ctx context.Context) (CacheListResult, error) {
	raw, _, err := c.invoke(ctx, invokeOpts{output: smallOutput}, "cache")
	if err != nil {
		return CacheListResult{}, err
	}
	return parseCacheList(string(raw.stdout))
}

// CacheClear deletes all auto-editor cache entries using `auto-editor cache clean`.
func (c *Client) CacheClear(ctx context.Context) error {
	_, _, err := c.invoke(ctx, invokeOpts{output: discardOutput}, "cache", "clean")
	return err
}

func parseCacheList(text string) (CacheListResult, error) {
	clean := stripANSI(text)
	trimmed := strings.TrimSpace(clean)
	if trimmed == "Empty cache" {
		return CacheListResult{Entries: []CacheEntry{}, TotalText: "0B", TotalBytes: 0}, nil
	}
	if trimmed == "" {
		return CacheListResult{}, malformed("cache output")
	}
	res := CacheListResult{Entries: []CacheEntry{}}
	seenTotal := false
	for rawLine := range strings.SplitSeq(clean, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "entry:"); ok {
			keyPart, sizePart, ok := strings.Cut(rest, "size:")
			if !ok {
				return CacheListResult{}, malformed("cache entry")
			}
			key := strings.TrimSpace(keyPart)
			sizeText := strings.TrimSpace(sizePart)
			bytesVal, err := parseSizeBytes(sizeText)
			if key == "" || err != nil {
				return CacheListResult{}, malformed("cache entry")
			}
			res.Entries = append(res.Entries, CacheEntry{Key: key, SizeText: sizeText, SizeBytes: bytesVal})
			continue
		}
		if rest, ok := strings.CutPrefix(line, "total cache size:"); ok {
			sizeText := strings.TrimSpace(rest)
			bytesVal, err := parseSizeBytes(sizeText)
			if err != nil {
				return CacheListResult{}, malformed("cache total")
			}
			res.TotalText = sizeText
			res.TotalBytes = bytesVal
			seenTotal = true
			continue
		}
		return CacheListResult{}, malformed("cache output")
	}
	if !seenTotal {
		return CacheListResult{}, malformed("cache output")
	}
	return res, nil
}

func stripANSI(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for i := 0; i < len(text); {
		if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '[' {
			i += 2
			for i < len(text) && !isASCIIAlpha(text[i]) {
				i++
			}
			if i < len(text) {
				i++
			}
			continue
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func parseSizeBytes(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, malformed("cache size")
	}
	idx := 0
	for idx < len(raw) && ((raw[idx] >= '0' && raw[idx] <= '9') || raw[idx] == '.') {
		idx++
	}
	if idx == 0 {
		return 0, malformed("cache size")
	}
	val, err := strconv.ParseFloat(raw[:idx], 64)
	if err != nil || val < 0 || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, malformed("cache size")
	}
	unit := strings.TrimSpace(raw[idx:])
	mult := map[string]float64{
		"B":   1,
		"KB":  1e3,
		"KiB": 1024,
		"MB":  1e6,
		"MiB": 1024 * 1024,
		"GB":  1e9,
		"GiB": 1024 * 1024 * 1024,
		"TB":  1e12,
		"TiB": 1024 * 1024 * 1024 * 1024,
	}
	factor, ok := mult[unit]
	if !ok {
		return 0, malformed("cache size unit")
	}
	return int64(math.Round(val * factor)), nil
}
