package ffsubsync

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"
)

const shifted = "1\n00:00:02,000 --> 00:00:03,000\nCafé"

func TestDamageGuard(t *testing.T) {
	whole := []byte(cue)
	providertest.DamagedFile(t, Provider, "ffsubsync sync", whole, damaged("sync"))
	providertest.DamagedFile(t, Provider, "ffsubsync auto-detect", whole, damaged("auto-detect"))
	providertest.DamagedFile(t, Provider, "ffsubsync overwrite", whole, damaged("overwrite"))
	providertest.DamagedFile(t, Provider, "ffsubsync merge", []byte(cue+"\nCafé"), damaged("merge"))
	providertest.DamagedFile(t, Provider, "ffsubsync offset", []byte(shifted), damaged("offset"))
	providertest.DamagedFile(t, Provider, "ffsubsync extract", whole, damaged("extract"))
	providertest.DamagedFile(t, Provider, "ffsubsync serialize", decode(t, speech), damaged("serialize"))
	providertest.DamagedFile(t, Provider, "ffsubsync test-case", decode(t, archive), damaged("test-case"))
}

func damaged(kind string) func(*testing.T, []byte) providertest.FileCase {
	return func(t *testing.T, data []byte) providertest.FileCase {
		dir := t.TempDir()
		c := shift(t, dir)
		c.Path = "ffsubsync " + kind
		input, out := c.Args[0], c.Args[1]
		ref := put(t, dir+"/reference.srt", []byte(cue))
		media := put(t, dir+"/input.mkv", []byte("\x1aE\xdf\xa3synthetic media"))
		target := "aligned.srt"
		trailing := ""
		switch kind {
		case "auto-detect", "extract":
			if kind == "extract" {
				trailing = "Extract has no source SRT to compare with the final caption"
			}
			c.Args = []string{media, out}
		case "overwrite":
			c.Args = []string{ref, input}
			c.Flags["force"] = "true"
		case "serialize":
			c.Args = []string{ref, dir + "/out.npz"}
			target = "reference.npz"
		case "test-case":
			put(t, ref, []byte(strings.ReplaceAll(cue, "Café", "Sample 1")))
			put(t, input, []byte(strings.ReplaceAll(shifted, "Café", "Sample 2")))
			c.Args = []string{ref, input, dir + "/out.tar.gz"}
			target = "case.tar.gz"
		case "sync", "merge":
			c.Args = []string{ref, input, out}
		}
		result := put(t, t.TempDir()+"/bytes", data)
		fake(t, `if [ "$1" = "-i" ]; then shift; fi
/bin/cp "`+result+`" "${1%/*}/`+target+`"
`)
		return providertest.FileCase{Call: c, Protected: []string{dir}, AllowTrailing: trailing}
	}
}

func decode(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Real ffsubsync output from two single-cue synthetic subtitles.
const (
	speech  = "UEsDBC0AAAAIAAAAIQBDqG1l//////////8KABQAc3BlZWNoLm5weQEAEADQBgAAAAAAAFkAAAAAAAAAm+wX6hsQychQxlCtnpJanFykbqWgbpNmoa6joJ6WX1RSlJgXn1+UkgoSd0vMKU4FihdnJBakAvkaRgZGOpo6CrUKZAMuhlEwCkYBAfDBfpQepUdpXDQCAABQSwECLQMtAAAACAAAACEAQ6htZVkAAADQBgAACgAAAAAAAAAAAAAAgAEAAAAAc3BlZWNoLm5weVBLBQYAAAAAAQABADgAAACVAAAAAAA="
	archive = "H4sIAAAAAAAA/+yVTQrCMBCFs84pcgArL1OM4MJLeIKioxRqKWl7fwk2Kl1WIiXOe4EJD/Kz+WY8X9lze+Zt7weVRgDgAIWn5hXY0XsfcmudI2UQL0ipsR8qr/D1W6/PTzXmK5fVwCEsuwFgiuJopoBCoE/VvWvYWK3jCVFOqttuHBKyv5B/uFL4/yn/NOe//OSfhP88+a+a+tbyJWkHWMB/SXuZ/yua/8J/pvyLxeL/9WMAwL8x8wAQAAA="
)
