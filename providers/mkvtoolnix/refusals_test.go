package mkvtoolnix

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/mkvtoolnix/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

var failed = contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}

func refusal(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func TestRefusals(t *testing.T) {
	s := tool(t, "")
	whole := film("matroska", 1, 2)
	two := described("Matroska", "video", "audio")
	s.input(t, "cut.mkv", whole[:len(whole)-1], two)
	s.input(t, "empty.mkv", film("matroska")[:30], two)
	s.input(t, "bare.mkv", element("\x1a\x45\xdf\xa3", element("\x42\x82", "matroska"))+element("\x18\x53\x80\x67", ""), two)
	s.input(t, "cut.wav", "RIFF\xff\x00\x00\x00WAVE", described("WAV", "audio"))
	s.input(t, "none.srt", "x", described("SRT subtitles"))
	s.input(t, "odd.txt", "x", `{"container":{"recognized":false},"identification_format_version":20}`)
	s.input(t, "head.mkv", "x", `{"errors":["The demultiplexer for the file 'a' failed to initialize:\nThe file"],"warnings":[]}`)
	s.input(t, "video.mkv", film("matroska", 1), described("Matroska", "video"))
	s.input(t, "a.ts", "x", described("MPEG transport stream", "video", "audio"))
	s.input(t, "song.mp3", "x", described("MP3", "audio"))
	s.input(t, "a.flac", "x", `{"container":{"type":"FLAC","recognized":true,"supported":true},"tracks":[{"id":0,"type":"audio","codec":"FLAC"}],"identification_format_version":20}`)
	s.input(t, "box.mp4", "x", `{"errors":["Quicktime/MP4 reader: Have not found any header atoms.\n"],"warnings":[]}`)
	put(t, s.dir+"/late.xml", "x<Tags><Tag><Simple><Binary>@/etc/passwd</Binary></Simple></Tag></Tags>")
	put(t, s.dir+"/old", "old")
	put(t, s.dir+"/old-001", "old")
	put(t, s.dir+"/leak.xml", `<Tags><Tag><Simple><Binary> <!-- c -->@/etc/passwd</Binary></Simple></Tag></Tags>`)
	put(t, s.dir+"/wide.xml", "\xff\xfe<\x00T\x00")
	put(t, s.dir+"/open.xml", "<Tags><Tag>")
	if err := os.Symlink(s.dir+"/a.mkv", s.dir+"/alias"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"/%d", "/dir-002"} {
		if err := os.Mkdir(s.dir+name, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	usage := contract.UsageInvalid
	for name, tc := range map[string]struct {
		call  string
		flags flags
		code  contract.Code
	}{
		"missing input":      {"merge x gone.mkv", nil, usage},
		"folder input":       {"merge x .", nil, usage},
		"no folder":          {"merge none/x a.mkv", nil, usage},
		"parent of none":     {"merge none/../x a.mkv", nil, usage},
		"input as output":    {"merge a.mkv a.mkv", flags{"force": "true"}, usage},
		"link to input":      {"merge alias a.mkv", flags{"force": "true"}, usage},
		"attached as output": {"merge old a.mkv", flags{"force": "true", "attach": s.dir + "/old"}, usage},
		"tags as output":     {"merge old a.mkv", flags{"force": "true", "track-tags": "0:0:" + s.dir + "/old"}, usage},
		"times as output":    {"merge old a.mkv", flags{"force": "true", "timestamps": "0:0:" + s.dir + "/old"}, usage},
		"bad name":           {"merge x a.mkv", flags{"track-name": "0:0:\xff"}, usage},
		"zero in a name":     {"merge x a.mkv", flags{"track-name": "0:0:a\x00"}, usage},
		"long name":          {"merge x a.mkv", flags{"track-name": "0:0:" + strings.Repeat("a", 1024)}, usage},
		"no boxes":           {"merge x box.mp4", nil, client.CodeDamagedInput},
		"file in late tags":  {"merge x a.mkv", flags{"global-tags": s.dir + "/late.xml"}, usage},
		"split sound":        {"split a.flac x", flags{"size": "1k"}, client.CodeIncompatible},
		"split late frame":   {"split a.mkv x", flags{"frame-parts": "2-9"}, client.CodeNoContent},
		"occupied":           {"merge old a.mkv", nil, contract.ConfirmationRequired},
		"cut":                {"merge x cut.mkv", nil, client.CodeDamagedInput},
		"cut head":           {"merge x empty.mkv", nil, client.CodeDamagedInput},
		"cut sound":          {"merge x cut.wav", nil, client.CodeDamagedInput},
		"no head":            {"merge x head.mkv", nil, client.CodeDamagedInput},
		"no cluster":         {"merge x bare.mkv", nil, client.CodeNoContent},
		"no track":           {"merge x none.srt", nil, client.CodeNoContent},
		"unknown":            {"merge x odd.txt", nil, client.CodeNotRecognized},
		"nothing kept":       {"merge x video.mkv", flags{"video-tracks": "0:none"}, client.CodeNoContent},
		"other file":         {"merge x a.mkv", flags{"audio-tracks": "1:none"}, usage},
		"tracks twice":       {"merge x a.mkv", flags{"audio-tracks": "0:none;0:1"}, usage},
		"tracks without":     {"merge x a.mkv", flags{"audio-tracks": "0"}, usage},
		"track of no type":   {"merge x a.mkv", flags{"audio-tracks": "0:0"}, client.CodeTrackNotFound},
		"language not there": {"merge x a.mkv", flags{"audio-tracks": "0:de"}, client.CodeTrackNotFound},
		"drop other":         {"merge x a.mkv", flags{"drop-chapters": "1"}, usage},
		"order":              {"merge x a.mkv", flags{"track-order": "0"}, usage},
		"order other":        {"merge x a.mkv", flags{"track-order": "0:0,0:0"}, client.CodeTrackNotFound},
		"value short":        {"merge x a.mkv", flags{"language": "0:fr"}, usage},
		"value unknown":      {"merge x a.mkv", flags{"cues": "0:0:some"}, usage},
		"zero frames":        {"merge x a.mkv", flags{"default-duration": "0:0:0fps"}, usage},
		"zero divisor":       {"merge x a.mkv", flags{"aspect-ratio": "0:0:16/0"}, usage},
		"flag unknown":       {"merge x a.mkv", flags{"track-flag": "0:0:loud"}, usage},
		"flag value":         {"merge x a.mkv", flags{"track-flag": "0:0:forced=2"}, usage},
		"emphasis unknown":   {"merge x a.mkv", flags{"audio-emphasis": "0:1:loud"}, usage},
		"stereo unknown":     {"merge x a.mkv", flags{"stereo-mode": "0:0:flat"}, usage},
		"wrong type":         {"merge x a.mkv", flags{"cropping": "0:1:1,1,1,1"}, client.CodeTrackNotFound},
		"dropped track":      {"merge x a.mkv", flags{"audio-tracks": "0:none", "language": "0:1:fr"}, client.CodeTrackNotFound},
		"setting other file": {"merge x a.mkv", flags{"language": "3:0:fr"}, client.CodeTrackNotFound},
		"file in tags":       {"merge x a.mkv", flags{"global-tags": s.dir + "/leak.xml"}, client.CodeFileReference},
		"file in track tags": {"merge x a.mkv", flags{"track-tags": "0:0:" + s.dir + "/leak.xml"}, client.CodeFileReference},
		"file in chapters":   {"merge x a.mkv", flags{"chapters": s.dir + "/leak.xml"}, client.CodeFileReference},
		"tags in UTF-16":     {"merge x a.mkv", flags{"global-tags": s.dir + "/wide.xml"}, usage},
		"open tags":          {"merge x a.mkv", flags{"global-tags": s.dir + "/open.xml"}, usage},
		"no timestamps":      {"merge x a.mkv", flags{"timestamps": "0:0:" + s.dir + "/gone"}, usage},
		"two chapters":       {"merge x a.mkv", flags{"chapters": s.dir + "/old", "chapter-every": "1s"}, usage},
		"no interval":        {"merge x a.mkv", flags{"chapter-every": "0s"}, usage},
		"lone name":          {"merge x a.mkv", flags{"chapter-name": "A"}, usage},
		"long title":         {"merge x a.mkv", flags{"title": strings.Repeat("a", 1025)}, usage},
		"bad title":          {"merge x a.mkv", flags{"title": "\xff"}, usage},
		"append one":         {"append x a.mkv", nil, usage},
		"append other":       {"append x a.mkv video.mkv", nil, client.CodeIncompatible},
		"append cut":         {"append x a.mkv cut.mkv", nil, client.CodeDamagedInput},
		"append unknown":     {"append x a.mkv odd.txt", nil, client.CodeNotRecognized},
		"join headers":       {"join x a.mkv a.mkv", nil, client.CodeIncompatible},
		"join mixed":         {"join x a.ts a.mkv", nil, client.CodeIncompatible},
		"split over folder":  {"split a.mkv dir", flags{"duration": "1s", "force": "true"}, usage},
		"split occupied":     {"split a.mkv old", flags{"duration": "1s"}, contract.ConfirmationRequired},
		"split nowhere":      {"split a.mkv x", nil, usage},
		"split two ways":     {"split a.mkv x", flags{"duration": "1s", "size": "1k"}, usage},
		"split folder":       {"split a.mkv %d/x", flags{"duration": "1s"}, usage},
		"split no folder":    {"split a.mkv none/x", flags{"duration": "1s"}, usage},
		"split zero":         {"split a.mkv x", flags{"duration": "0s"}, usage},
		"split no size":      {"split a.mkv x", flags{"size": "0"}, usage},
		"split back":         {"split a.mkv x", flags{"at": "1.5s,1s"}, usage},
		"split empty range":  {"split a.mkv x", flags{"parts": "1s-1s"}, usage},
		"split open range":   {"split a.mkv x", flags{"parts": "0s-,1s-"}, usage},
		"split late":         {"split a.mkv x", flags{"at": "2s"}, client.CodeNoContent},
		"split no video":     {"split song.mp3 x", flags{"frames": "2"}, client.CodeNoContent},
		"split at start":     {"split a.mkv x", flags{"chapters": "1"}, client.CodeNoContent},
		"split chapter":      {"split a.mkv x", flags{"chapters": "3"}, client.CodeNoContent},
		"split cut":          {"split cut.mkv x", flags{"size": "1k"}, client.CodeDamagedInput},
	} {
		t.Run(name, func(t *testing.T) {
			words := strings.Fields(tc.call)
			for i := range words[1:] {
				words[i+1] = s.dir + "/" + words[i+1]
			}
			providertest.Refuses(t, Provider, newCall(t, words[0], tc.flags, words[1:]...), refusal(tc.code), s.dir)
		})
	}
}

func TestSplitKeepsItsInput(t *testing.T) {
	s := tool(t, "")
	path := s.input(t, "x-001.mkv", film("matroska", 1, 2), described("Matroska", "video", "audio"))
	call := newCall(t, "split", flags{"duration": "1s", "force": "true"}, path, s.dir+"/x.mkv")
	providertest.Refuses(t, Provider, call, refusal(contract.UsageInvalid), s.dir)
}
