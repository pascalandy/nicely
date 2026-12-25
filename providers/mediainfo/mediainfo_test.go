package mediainfo

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake prints what the real mediainfo prints for a small file. An extra script can act before it.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then printf 'MediaInfo Command line, \nMediaInfoLib - v26.12\n'; exit 0; fi
[ "$LC_ALL$ALL_PROXY$http_proxy" = Cblocked://xblocked://x ] || exit 9
all="$*"; for in; do :; done
EXTRA
xml='<?xml version="1.0" encoding="UTF-8"?>'
case "$all" in
--Info-Parameters) for k in General Video Audio Text Other Image Menu; do printf '%s \nFormat \nWidth/String \nCodec     : Deprecated\n \n' $k; done;;
--Info_OutputFormats) printf 'Text   : Text text/plain\nEBUCore+ : EBUCore+ 2.0 application/ld+json\n'; exit 1;;
*Graph_Dot*) printf 'graph {\n    a [\n    ]\n    b [\n    ]\n}\n';;
*Graph_Svg*) printf '%s\n<svg><g/></svg>\n\n' "$xml";;
*--Details=1*XML*) printf '%s\n<MediaTrace><creatingLibrary/><media><block/></media></MediaTrace>\n\n' "$xml";;
*--Details=1*) printf '000 Wave (4 bytes)\n\n';;
*Cover_Data%*) printf 'iVBORw0KGgox / /9j/AAAA\n';;
*File_Duplicate*) out="${all#*file://}"; /bin/cp "$COPY" "${out%%;program_number=*}";;
*--Output=file://*) t="${all#*--Output=file://}"; t="${t%% *}"; [ -f "$t" ] || exit 7; printf 'filled\n';;
*'--Output=Video;'*) printf 'AVC\0379\036VP9\037\036\n';;
*--Output=JSON*) printf '{\n"creatingLibrary":{},\n"media":{"track":[{"@type":"General","Format":"%s","FileSize":"4","Duration":"0.250"},{"@type":"Video","Format":"AVC"}]}\n}\n\n' "${KIND:-AVI}";;
*--Output=CSV*) printf 'General\nFormat,AVI\n\n\n';;
*--Output=HTML*) printf '<!DOCTYPE html>\n<html></html>\n\n';;
*--Output=XML*) printf '%s\n<MediaInfo><media/></MediaInfo>\n\n' "$xml";;
*--Output=NISO*) printf '%s\n<mix:mix xmlns:mix="x"/>\n\n' "$xml";;
*) printf 'General\nFormat : AVI\n\n\n';;
esac
`

type flags = map[string]string

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "mediainfo"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("KIND", "")
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, verb string, f flags, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	c := provider.Call{Path: "mediainfo " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
	if verb == "query" {
		c.Lists = map[string][]string{"field": strings.Split(f["field"], ",")}
	}
	return c
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return strings.Join(list, " ")
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestReads(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.avi"), "x")
	template := writeFile(t, filepath.Join(dir, "t"), "\ufeffGeneral;\nVideo;%Format%\\n see http://a.b\r\n\nPage_End;100%\n")
	for _, tc := range []struct {
		verb  string
		flags flags
		args  []string
		key   string
		want  any
		text  string
	}{
		{"inspect", nil, []string{input}, "duration_ms", int64(250), "General: AVI\nVideo: AVC\n"},
		{"inspect", flags{"full": "true", "parse-speed": "1"}, []string{input}, "video_count", 1, "General: AVI\nVideo: AVC\n"},
		{"query", flags{"section": "Video", "field": "Format,Width/String"}, []string{input}, "value_count", 3, "1. Format: AVC\n1. Width/String: 9\n2. Format: VP9\n2. Width/String: \n"},
		{"template", nil, []string{input, template}, "bytes", 6, "filled\n"},
		{"parameters", flags{"section": "Menu"}, nil, "count", 3, "Menu: Format\nMenu: Width/String\nMenu: Codec\n"},
		{"parameters", nil, nil, "count", 21, ""},
		{"formats", nil, nil, "count", 2, "Text: Text\nEBUCore+: EBUCore+ 2.0\n"},
	} {
		call := newCall(t, tc.verb, tc.flags, tc.args...)
		v, data := run(t, call)
		if v.Exit != 0 || data[tc.key] != tc.want {
			t.Errorf("%s: %+v %v", tc.verb, v, data)
		}
		var stdout bytes.Buffer
		call.JSON, call.Stdout = false, &stdout
		if run(t, call); tc.text != "" && stdout.String() != tc.text {
			t.Errorf("%s: %q", tc.verb, stdout.String())
		}
	}
}

func TestOptions(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	tool(t, `echo "$all" >> '`+log+`'`)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.avi"), "x")
	for _, tc := range []struct {
		verb, want string
		flags      flags
	}{
		{"inspect", "--ParseSpeed=0.25 --Full --Output=JSON", flags{"full": "true", "parse-speed": "0.25"}},
		{"report", "--ParseSpeed=1 --Output=CSV", flags{"format": "csv", "parse-speed": "1"}},
	} {
		args := []string{input}
		if tc.verb == "report" {
			args = append(args, dir+"/out")
		}
		v, _ := run(t, newCall(t, tc.verb, tc.flags, args...))
		calls, err := os.ReadFile(log)
		if v.Exit != 0 || err != nil || !strings.HasSuffix(string(calls), "--File_TestContinuousFileNames=0 "+tc.want+" "+input+"\n") {
			t.Errorf("%s: %+v %s", tc.verb, v, calls)
		}
	}
}

func TestOutputs(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	tool(t, "")
	input := writeFile(t, filepath.Join(t.TempDir(), "a.avi"), "x")
	for _, tc := range []struct{ verb, format, start string }{
		{"report", "", "General\n"},
		{"report", "csv", "General\nFormat,"},
		{"report", "html", "<!DOCTYPE"},
		{"report", "xml", "<?xml"},
		{"report", "json", "{\n"},
		{"graph", "", "<?xml"},
		{"graph", "dot", "graph {"},
		{"trace", "", "000 "},
		{"trace", "xml", "<?xml"},
		{"cover", "", "\x89PNG\r\n\x1a\n1"},
	} {
		dir := t.TempDir()
		output := filepath.Join(dir, "x")
		f := flags{"dry-run": "true"}
		if tc.format != "" {
			f["format"] = tc.format
		}
		v, data := run(t, newCall(t, tc.verb, f, input, output))
		if v.Exit != 0 || data["overwrite"] != false || names(t, dir) != "" {
			t.Errorf("dry run of %s %s: %+v %v", tc.verb, tc.format, v, data)
		}
		delete(f, "dry-run")
		var stdout bytes.Buffer
		call := newCall(t, tc.verb, f, input, output)
		call.JSON, call.Stdout = false, &stdout
		v, data = run(t, call)
		raw, err := os.ReadFile(output)
		if err != nil {
			t.Fatalf("%s %s: %+v %v", tc.verb, tc.format, v, err)
		}
		info, err := os.Stat(output)
		if err != nil || info.Mode().Perm() != 0o600 || names(t, dir) != "x" || data["bytes_written"] != int64(len(raw)) {
			t.Errorf("%s %s: %v %v %v", tc.verb, tc.format, data, info, err)
		}
		if tc.verb == "graph" && data["node_count"] != 2 {
			t.Errorf("graph %s: %v", tc.format, data)
		}
		if !strings.HasPrefix(string(raw), tc.start) || !strings.HasPrefix(stdout.String(), `Wrote "`+output) {
			t.Errorf("%s %s: %q %q", tc.verb, tc.format, raw, stdout.String())
		}
	}
}

func TestMissingTemplate(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.avi"), "x")
	for _, path := range []string{dir + "/none", dir} {
		if v, _ := run(t, newCall(t, "template", nil, input, path)); v != refusal(contract.UsageInvalid) {
			t.Errorf("%s: %+v", path, v)
		}
	}
}

func TestCoverIndex(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.mp3"), "x")
	v, data := run(t, newCall(t, "cover", flags{"index": "2"}, input, dir+"/x"))
	if v.Exit != 0 || data["media_type"] != "image/jpeg" || data["cover_count"] != 2 {
		t.Errorf("%+v %v", v, data)
	}
}

func TestPaths(t *testing.T) {
	tool(t, `case "$in" in --*) ;; *) [ -f "$in" ] || exit 7;; esac`)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, output, file string }{
		{"--Full", "-x", "-x"},
		{"a $(b);*.avi", "c d", "c d"},
		{"link/../a.avi", "link/../y", "real/y"},
	} {
		writeFile(t, tc.input, "x")
		if v, _ := run(t, newCall(t, "report", flags{"dry-run": "true"}, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("dry run of %s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err == nil {
			t.Errorf("the dry run wrote %s", tc.file)
		}
		if v, _ := run(t, newCall(t, "report", nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
}
