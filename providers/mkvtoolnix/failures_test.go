package mkvtoolnix

import (
	"testing"

	"github.com/pascalandy/nicely/providers/mkvtoolnix/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestToolRefusals gives each error line of mkvmerge to a run and to a dry run.
func TestToolRefusals(t *testing.T) {
	for line, code := range map[string]contract.Code{
		"The file 'a' could not be opened for reading: open file error.":                                               contract.UsageInvalid,
		"The demultiplexer for the file 'a' failed to initialize:":                                                     client.CodeDamagedInput,
		"The type of file 'a' could not be recognized.":                                                                client.CodeNotRecognized,
		"Quicktime/MP4 reader: Invalid chunk size 12 at 684.":                                                          client.CodeDamagedInput,
		"The track ID 0 from the file 'a' cannot be split. Splitting tracks of this type is not supported.":            client.CodeIncompatible,
		"The codec type 'MP3' cannot be used in a WebM compliant file.":                                                client.CodeIncompatible,
		"The track number 0 from the file 'b' cannot be appended to the track number 0 from the file 'a'. The formats": client.CodeIncompatible,
		"Unknown chapter file format in 'a'. It does not contain a supported chapter format.":                          contract.UsageInvalid,
		"The XML chapter file 'a' contains an error: The root element must be <Chapters>.":                             contract.UsageInvalid,
		"The XML tag file 'a' contains an error at position 10: No document element found":                             contract.UsageInvalid,
		"The timestamp file 'a' contains an unsupported/unrecognized format line.":                                     contract.UsageInvalid,
		"'qqzz' is not a valid IETF BCP 47/RFC 5646 language tag in '--language 0:qqzz'.":                              contract.UsageInvalid,
		"An exception occurred when writing the destination file. The drive may be full.":                              contract.Runtime,
	} {
		s := tool(t, "")
		t.Setenv("SAYS", "#GUI#error "+line)
		t.Setenv("ENDS", "2")
		want := refusal(code)
		if code == contract.Runtime {
			want = failed
		}
		providertest.Refuses(t, Provider, newCall(t, "merge", nil, s.dir+"/x", s.dir+"/a.mkv"), want, s.dir)
	}
}

// TestLies gives an output that lacks what the call asked, while mkvmerge exits 0.
func TestLies(t *testing.T) {
	whole := film("matroska", 1, 2)
	noContent := refusal(client.CodeNoContent)
	for name, tc := range map[string]struct {
		copy, made string
		flags      flags
		want       contract.Verdict
	}{
		"cut output":      {whole[:len(whole)-1], "", nil, failed},
		"more after it":   {whole + "x", "", nil, failed},
		"no output":       {"", "", nil, failed},
		"other type":      {film("webm", 1, 2), "", nil, failed},
		"empty track":     {film("matroska", 1), "", nil, noContent},
		"no frame":        {film("matroska"), described("Matroska", "subtitles", "subtitles"), nil, failed},
		"track is gone":   {whole, described("Matroska", "video"), nil, failed},
		"other order":     {whole, described("Matroska", "audio", "video"), nil, failed},
		"other count":     {whole, described("Matroska", `video "tag_number_of_frames":"2"`, "audio"), nil, failed},
		"no answer":       {whole, "{}", nil, failed},
		"no title":        {whole, "", flags{"title": "A"}, failed},
		"no language":     {whole, "", flags{"language": "0:0:fr"}, failed},
		"no name":         {whole, "", flags{"track-name": "0:1:A"}, failed},
		"no flag":         {whole, "", flags{"track-flag": "0:0:forced"}, failed},
		"no compression":  {whole, "", flags{"compression": "0:0:zlib"}, failed},
		"no index":        {whole, "", flags{"cues": "0:0:all"}, failed},
		"no delay":        {whole, "", flags{"sync": "0:0:100"}, failed},
		"no chapter name": {whole, "", flags{"chapter-every": "1s", "chapter-name": "A <NUM>"}, failed},
		"no attachment":   {whole, "", flags{"attach": "a.mkv"}, failed},
	} {
		t.Run(name, func(t *testing.T) {
			s := tool(t, "")
			t.Chdir(s.dir)
			put(t, s.copy, tc.copy)
			if tc.made != "" {
				put(t, s.made, tc.made)
			}
			if v, _ := run(t, newCall(t, "merge", tc.flags, "x", "a.mkv")); v != tc.want || names(t, s.dir) != "a.mkv" {
				t.Errorf("%+v %s", v, names(t, s.dir))
			}
		})
	}
}

// TestShortSound refuses a FLAC file that ends before the length that it declares.
func TestShortSound(t *testing.T) {
	head := "fLaC\x00\x00\x00\x22\x10\x00\x10\x00\x00\x00\x00\x00\x00\x00\x0a\xc4\x40\xf0\x00\x04\x09\x98"
	for length, want := range map[string]contract.Verdict{"00:00:05.999993880": {}, "00:00:05.944306536": refusal(client.CodeDamagedInput)} {
		s := tool(t, "")
		input := s.input(t, "a.flac", head, described("FLAC", "audio"))
		put(t, s.copy, film("matroska", 1))
		put(t, s.made, described("Matroska", `audio "tag_duration":"`+length+`"`))
		if v, _ := run(t, newCall(t, "merge", nil, s.dir+"/x", input)); v != want {
			t.Errorf("%s: %+v", length, v)
		}
	}
}

// TestEmptyPart refuses a split whose last part is empty, and publishes none of the parts.
func TestEmptyPart(t *testing.T) {
	s := tool(t, `case "$1" in -J) ;; *) out="${3%.mkv}"; /bin/cp "$COPY" "$out-001.mkv"; printf cut > "$out-002.mkv"; exit 0;; esac`)
	v, _ := run(t, newCall(t, "split", flags{"size": "1k"}, s.dir+"/a.mkv", s.dir+"/x.mkv"))
	if v != failed || names(t, s.dir) != "a.mkv" {
		t.Errorf("%+v %s", v, names(t, s.dir))
	}
}
