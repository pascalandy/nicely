package client

import (
	"encoding/xml"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

type cellCheck struct {
	col                     int
	ref, value, kind, style string
}

func column(n int) string {
	var name string
	for n > 0 {
		n--
		name = string(rune('A'+n%26)) + name
		n /= 26
	}
	return name
}

// xlsx2csv 0.8.8 literal and padding rules: sources/number-formats.tsv.
var plain = regexp.MustCompile(`"[^"]*"|[\\_*].|\[(?:[^hms\]][^\]]*|[hms]+[^hms\]][^\]]*)\]`)

func readStyles(b []byte) []string {
	var styles struct {
		Formats []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		Cells []struct {
			ID int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if xml.Unmarshal(b, &styles) != nil {
		return nil
	}
	custom := map[int]string{}
	for _, f := range styles.Formats {
		custom[f.ID] = plain.ReplaceAllString(strings.ToLower(f.Code), "")
	}
	result := make([]string, len(styles.Cells))
	for i, f := range styles.Cells {
		code := custom[f.ID]
		switch {
		case f.ID == 46 || strings.Contains(code, "[h") || strings.Contains(code, "[m") || strings.Contains(code, "[s"):
			result[i] = "duration"
		case f.ID >= 14 && f.ID <= 22 || f.ID == 45 || f.ID == 47 || strings.ContainsAny(code, "ymdhs"):
			result[i] = "date"
		}
	}
	return result
}

// Losses counts only selected rows. Examples identify the first five cells
// in each category without returning workbook values.
type Losses struct {
	Rounded, Durations, Uncached, Changed, Hidden int
	Examples                                      []string
}

func (l *Losses) note(count *int, kind, name, ref string) {
	*count++
	if *count <= 5 {
		l.Examples = append(l.Examples, kind+" '"+strings.ReplaceAll(name, "'", "''")+"'!"+ref)
	}
}

func (l *Losses) compare(o options, name string, c cellCheck, got string) {
	if o.on("hyperlinks") && strings.HasPrefix(got, "<a href=") && strings.HasSuffix(got, "</a>") {
		if _, body, ok := strings.Cut(got, "'>"); ok {
			got = strings.TrimSuffix(body, "</a>")
		}
	}
	switch c.kind {
	case "uncached":
		l.note(&l.Uncached, "uncached", name, c.ref)
		return
	case "", "n":
		if c.value == "" || got == c.value {
			return
		}
		printed, numeric := new(big.Rat).SetString(strings.TrimSuffix(got, "%"))
		if !numeric || strings.Contains(got, "/") {
			days, _ := strconv.ParseFloat(c.value, 64)
			if c.style == "duration" && (days < 0 || days >= 1) {
				l.note(&l.Durations, "duration", name, c.ref)
			}
			return
		}
		if o["float"] != "" || c.style == "date" && strings.Trim(got, "0123456789") == "" {
			return
		}
		if strings.HasSuffix(got, "%") {
			printed.Quo(printed, big.NewRat(100, 1))
		}
		if stored, ok := new(big.Rat).SetString(c.value); ok && stored.Cmp(printed) != 0 {
			l.note(&l.Rounded, "rounded", name, c.ref)
		}
		return
	}
	if o.on("merge") && c.value == "" {
		return
	}
	if got != c.value || strings.Contains(got, "_x000D_") {
		l.note(&l.Changed, "changed", name, c.ref)
	}
}
