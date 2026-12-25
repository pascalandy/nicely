package mediainfo

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/mediainfo/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestReadRefusals(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.avi"), "x")
	video := flags{"section": "Video", "field": "Format"}
	list := `case "$all" in --Info*) `
	for name, tc := range map[string]struct {
		verb, script, template string
		flags                  flags
		want                   contract.Verdict
	}{
		"unknown field":      {"query", "", "", flags{"section": "Video", "field": "format"}, refusal(contract.UsageInvalid)},
		"no media":           {"query", `case "$all" in *JSON*) echo '{"media":{"track":[{"@type":"General","FileSize":"1"}]}}'; exit 0;; esac`, "", video, refusal(client.CodeNotRecognized)},
		"cut values":         {"query", `case "$all" in *Video*) printf 'AVC'; exit 0;; esac`, "", video, failed},
		"plain report":       {"query", `case "$all" in *Video*) echo General; exit 0;; esac`, "", video, failed},
		"template field":     {"template", "", "Video;%Nope%", nil, refusal(contract.UsageInvalid)},
		"template section":   {"template", "", "Chapter;x", nil, refusal(contract.UsageInvalid)},
		"template file":      {"template", "", "Video;file:///etc/hostname", nil, refusal(contract.UsageInvalid)},
		"empty template":     {"template", "", "\n", nil, refusal(contract.UsageInvalid)},
		"template return":    {"template", "", "General;a\rVideo;file:///etc/hostname\r", nil, refusal(contract.UsageInvalid)},
		"template quote":     {"template", "", "Video;fi\"\"le:///etc/hostname", nil, refusal(contract.UsageInvalid)},
		"template no stream": {"template", "", "Page_Begin;x\nGeneral_End;y", nil, refusal(contract.UsageInvalid)},
		"template no text":   {"template", "", "General;\nVideo;\n", nil, refusal(contract.UsageInvalid)},
		"binary template":    {"template", "", "Video;\xff", nil, refusal(contract.UsageInvalid)},
		"long template":      {"template", "", "Video;" + strings.Repeat("x", 64<<10), nil, refusal(contract.UsageInvalid)},
		"other parameters":   {"parameters", list + `echo Nope; exit 0;; esac`, "", nil, failed},
		"cut parameters":     {"parameters", list + `printf 'General\nCount\n'; exit 0;; esac`, "", nil, failed},
		"other formats":      {"formats", list + `echo Nope; exit 1;; esac`, "", nil, failed},
		"failed formats":     {"formats", list + `exit 2;; esac`, "", nil, failed},
		"failed parameters":  {"parameters", list + `exit 2;; esac`, "", nil, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			args := []string{input}
			if tc.verb == "template" {
				args = append(args, writeFile(t, filepath.Join(dir, "t"), tc.template))
			}
			if v, data := run(t, newCall(t, tc.verb, tc.flags, args...)); v != tc.want {
				t.Errorf("%+v %v", v, data)
			}
		})
	}
}
