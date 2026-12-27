package atomicparsley

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestUpdateRefusals(t *testing.T) {
	files := fixtures(t)
	for _, tc := range []struct{ op, flag, value, file, reason string }{
		{"ipod", "", "", "profile", "profile or level"},
		{"ipod", "", "", "level", "profile or level"},
		{"set", "bpm", "0", "M4A.mp4", "1 to 65535"},
		{"set", "advisory", "remove", "M4A.mp4", "Nothing to change"},
		{"set", "compilation", "false", "M4A.mp4", "Nothing to change"},
		{"set", "gapless", "false", "M4A.mp4", "Nothing to change"},
		{"set", "hdvideo", "0", "M4A.mp4", "Nothing to change"},
		{"set", "stik", "remove", "M4A.mp4", "Nothing to change"},
		{"set", "podcast-flag", "false", "M4A.mp4", "Nothing to change"},
		{"clear", "", "", "M4A.mp4", "Nothing to change"},
		{"clear-art", "", "", "M4A.mp4", "Nothing to change"},
		{"clean", "", "", "M4A.mp4", "Nothing to change"},
		{"remove", "", "", "M4A.mp4", "absent"},
		{"extract-files", "", "", "M4A.mp4", "no extractable UUID"},
		{"extract-art", "", "", "M4A.mp4", "no cover"},
		{"extract-picture", "", "", "M4A.mp4", "no extractable ID3"},
		{"dump", "", "", "bare.mp4", "no readable user data"},
		{"set", "title", "test", "destination", "Cannot write"},
	} {
		t.Run(tc.op+tc.file+tc.flag, func(t *testing.T) {
			c := setup(t, "exit 9")
			c.Path = "atomicparsley " + tc.op
			dir := filepath.Dir(c.Args[0])
			b := files[tc.file]
			switch tc.file {
			case "profile", "level":
				b = bytes.Clone(files["video.mp4"])
				i := bytes.Index(b, []byte("avcC"))
				if i < 0 {
					t.Fatal("missing AVC configuration")
				}
				if tc.file == "profile" {
					b[i+5] = 100
				} else {
					b[i+7] = 31
				}
			case "destination":
				b = files["M4A.mp4"]
				c.Args[1] = filepath.Join(dir, "missing", "out.mp4")
			}
			if tc.op == "remove" {
				c.Args = append(c.Args, "moov.udta.titl")
			}
			if err := os.WriteFile(c.Args[0], b, 0o600); err != nil {
				t.Fatal(err)
			}
			c.Flags = map[string]string{}
			if tc.flag != "" {
				c.Flags[tc.flag] = tc.value
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
			o := handle(t.Context(), c)
			if len(o.Errors) != 1 || !strings.Contains(o.Errors[0].Message+o.Errors[0].Hint, tc.reason) {
				t.Fatal(o)
			}
		})
	}
}

func TestReadDiagnostics(t *testing.T) {
	c := setup(t, `if [ "$2" = --brands ]; then echo 'Tagging schemes available: UUID';else exit 1;fi`)
	c.Args = c.Args[:1]
	c.Flags = nil
	c.Path = "atomicparsley show"
	if err := os.WriteFile(c.Args[0], fixtures(t)["embedded.mp4"], 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	c.Stdout = &buf
	if got := handle(t.Context(), c); len(got.Errors) != 0 || !strings.Contains(buf.String(), "uuid=abcd") {
		t.Fatal(got, buf.String())
	}
	c.Path = "atomicparsley list"
	c.Args = []string{"missing"}
	got := handle(t.Context(), c)
	if len(got.Errors) != 1 || got.Errors[0].Code != contract.UsageInvalid || !strings.Contains(got.Errors[0].Message, "Unknown list kind") {
		t.Fatal(got)
	}
}
