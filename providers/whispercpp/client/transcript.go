package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type transcript struct {
	Model         struct{ Multilingual *bool }
	Params        struct{ Translate *bool }
	Result        struct{ Language string }
	Transcription []segment
}
type segment struct {
	Text       string
	Offsets    struct{ From, To *int64 }
	Timestamps struct{ From, To string }
}

var (
	language     = regexp.MustCompile("^[a-z]{2,3}$")
	errMalformed = errors.New("incomplete whisper-cli output")
)

func timestamp(ms int64) string {
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

func decode(data []byte, job string) (transcript, error) {
	var d transcript
	if !utf8.Valid(data) || json.Unmarshal(data, &d) != nil || d.Model.Multilingual == nil || d.Params.Translate == nil ||
		!language.MatchString(d.Result.Language) || d.Transcription == nil {
		return d, errMalformed
	}
	if (job == "detect" || job == "translate") && !*d.Model.Multilingual {
		return d, ErrInput
	}
	if *d.Params.Translate != (job == "translate") || (len(d.Transcription) == 0) != (job == "detect") {
		return d, errMalformed
	}
	for _, s := range d.Transcription {
		a, b := s.Offsets.From, s.Offsets.To
		if a == nil || b == nil || *a < 0 || *b < *a || s.Timestamps.From != timestamp(*a) || s.Timestamps.To != timestamp(*b) || s.Text == "" {
			return d, errMalformed
		}
	}
	return d, nil
}

// Compare every cue to the JSON emitted by the same inference pass.
func (d transcript) verify(ext string, b, raw []byte) error {
	if ext == "json" {
		if !bytes.Equal(b, raw) {
			return errMalformed
		}
		return nil
	}
	if ext == "csv" {
		return d.verifyCSV(b)
	}
	var want strings.Builder
	switch ext {
	case "vtt":
		want.WriteString("WEBVTT\n\n")
	case "lrc":
		want.WriteString("[by:whisper.cpp]\n")
	}
	for i, s := range d.Transcription {
		from, to := s.Timestamps.From, s.Timestamps.To
		switch ext {
		case "txt":
			fmt.Fprintln(&want, strings.TrimSpace(s.Text))
		case "srt":
			fmt.Fprintf(&want, "%d\n%s --> %s\n%s\n\n", i+1, from, to, s.Text)
		case "vtt":
			fmt.Fprintf(&want, "%s --> %s\n%s\n\n", strings.ReplaceAll(from, ",", "."), strings.ReplaceAll(to, ",", "."), s.Text)
		case "lrc":
			ms := *s.Offsets.From
			fmt.Fprintf(&want, "[%02d:%02d.%02d]%s\n", ms/60000, ms/1000%60, ms/10%100, s.Text)
		default:
			return errMalformed
		}
	}
	if want.String() != string(b) {
		return errMalformed
	}
	return nil
}

func (d transcript) verifyCSV(b []byte) error {
	rows, err := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if !bytes.HasSuffix(b, []byte("\n")) || err != nil || len(rows) != len(d.Transcription)+1 || len(rows[0]) != 3 || strings.Join(rows[0], ",") != "start,end,text" {
		return errMalformed
	}
	for i, s := range d.Transcription {
		row := rows[i+1]
		if row[0] != strconv.FormatInt(*s.Offsets.From, 10) || row[1] != strconv.FormatInt(*s.Offsets.To, 10) || row[2] != s.Text {
			return errMalformed
		}
	}
	return nil
}
