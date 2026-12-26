package gifsicle

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

type flags = map[string]string

func TestRefusesInBothModes(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	raw := animation(t, 5, 0, 1, 2)
	in, out, old := put(t, at("in.gif"), raw), at("out.gif"), put(t, at("old.gif"), []byte("keep"))
	bad := map[string]string{}
	small := bytes.Clone(raw)
	small[6] = 0 // The screen has no width, but the first frame gives one.
	long := bytes.Clone(raw)
	for i := range long {
		if int(long[i]) == len(long)-3-i {
			long[i] = 0x7f // The last data block passes the end of the file.
		}
	}
	for name, data := range map[string][]byte{
		"empty": nil, "text": []byte("hello"), "cut": raw[:len(raw)-9], "no trailer": raw[:len(raw)-1], "long block": long,
		"trailing": append(bytes.Clone(raw), "junk"...), "two": append(bytes.Clone(raw), raw...), "no frame": append(bytes.Clone(raw[:25]), 0x3b),
	} {
		bad[name] = put(t, at("bad "+name+".gif"), data)
	}
	huge := bytes.Clone(raw)
	huge[6], huge[7], huge[8], huge[9] = 0xff, 0xff, 0xff, 0xff
	big := put(t, at("big.gif"), huge)
	fifo := filepath.Join(t.TempDir(), "fifo") // The helper cannot protect a folder that holds a FIFO.
	if err := errors.Join(os.Mkdir(at("folder"), 0o700), os.Symlink("old.gif", at("link.gif")), os.Symlink("in.gif", at("alias.gif")), syscall.Mkfifo(fifo, 0o600)); err != nil {
		t.Fatal(err)
	}
	words := put(t, at("words.txt"), []byte("#ff0000\nfoo\n"))
	three := put(t, at("three.txt"), []byte("1 2 3\n#fff ; white\n\n9 9 9\n"))
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	own := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	type row struct {
		name, script, verb string
		made               []byte
		flags              flags
		lists              map[string][]string
		args               []string
		want               contract.Verdict
	}
	rows := []row{
		{name: "missing input", args: []string{at("none.gif"), out}, want: usage},
		{name: "folder input", args: []string{dir, out}, want: usage},
		{name: "fifo input", args: []string{fifo, out}, want: usage},
		{name: "same path", flags: flags{"force": "true"}, args: []string{in, in}, want: usage},
		{name: "alias of the input", flags: flags{"force": "true"}, args: []string{in, at("alias.gif")}, want: usage},
		{name: "missing parent", args: []string{in, dir + "/none/../out.gif"}, want: usage},
		{name: "folder output", flags: flags{"force": "true"}, args: []string{in, at("folder")}, want: usage},
		{name: "link output", flags: flags{"force": "true"}, args: []string{in, at("link.gif")}, want: usage},
		{name: "output of another type", args: []string{in, at("out.png")}, want: usage},
		{name: "occupied", args: []string{in, old}, want: own(contract.ConfirmationRequired)},
		{name: "too large", args: []string{big, out}, want: own("GIFSICLE_TOO_LARGE")},
		{name: "result too large", verb: "resize", flags: flags{"scale": "9999"}, args: []string{in, out}, want: own("GIFSICLE_TOO_LARGE")},
		{name: "gifsicle finds it too large", script: "echo 'gifsicle:x: frame size 8x6 too large' >&2; exit 1\n", args: []string{in, out}, want: own("GIFSICLE_TOO_LARGE")},
		{name: "too complex", script: "echo 'gifsicle:x: warning: GIF too complex to unoptimize' >&2\n" + save, verb: "unoptimize", args: []string{in, out}, want: own("GIFSICLE_TOO_COMPLEX")},
		{name: "missing frame", verb: "select", flags: flags{"frames": "3"}, args: []string{in, out}, want: own("GIFSICLE_FRAME_NOT_FOUND")},
		{name: "missing frame from the end", verb: "delete", flags: flags{"frames": "-4"}, args: []string{in, out}, want: own("GIFSICLE_FRAME_NOT_FOUND")},
		{name: "missing frame name", verb: "delay", flags: flags{"time": "5", "frames": "intro"}, args: []string{in, out}, want: own("GIFSICLE_FRAME_NOT_FOUND")},
		{name: "missing color", verb: "recolor", lists: map[string][]string{"change": {"#123456=#000"}}, args: []string{in, out}, want: own("GIFSICLE_COLOR_NOT_FOUND")},
		{name: "missing transparent color", verb: "transparent", flags: flags{"color": "1,2,3"}, args: []string{in, out}, want: own("GIFSICLE_COLOR_NOT_FOUND")},
		{name: "unused background color", script: "echo 'gifsicle:x: warning: background color not in colormap' >&2\n" + save, verb: "background", flags: flags{"color": "#F00"}, args: []string{in, out}, want: own("GIFSICLE_COLOR_NOT_FOUND")},
		{name: "no gifsicle", script: "none", args: []string{in, out}, want: contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}},
		{name: "unknown failure", script: "exit 1\n", flags: flags{"force": "true"}, args: []string{in, old}, want: runtime},
		{name: "no output", script: "exit 0\n", flags: flags{"force": "true"}, args: []string{in, old}, want: runtime},
		{name: "truncated output", made: raw[:len(raw)-6], flags: flags{"force": "true"}, args: []string{in, old}, want: runtime},
		{name: "other size", made: animation(t, 6, 0, 1, 2), flags: flags{"force": "true"}, args: []string{in, old}, want: runtime},
		{name: "lost time", made: animation(t, 5, 0, 1), flags: flags{"force": "true"}, args: []string{in, old}, want: runtime},
		{name: "lost frame", verb: "rotate", made: animation(t, 5, 0), flags: flags{"force": "true", "degrees": "180"}, args: []string{in, old}, want: runtime},
		{name: "too many colors", verb: "colors", flags: flags{"force": "true", "count": "2"}, args: []string{in, old}, want: runtime},
		{name: "color outside the palette", verb: "palette", flags: flags{"force": "true", "palette": "gray"}, args: []string{in, old}, want: runtime},
	}
	for name, path := range bad {
		rows = append(rows, row{name: "damaged, " + name, args: []string{path, out}, want: own("GIFSICLE_INVALID_IMAGE")})
	}
	for _, tc := range []struct {
		verb  string
		flags flags
		list  string
	}{
		{"merge", nil, ""},
		{"optimize", flags{"level": "4"}, ""},
		{"optimize", flags{"lossy": "0"}, ""},
		{"optimize", flags{"gamma": "0"}, ""},
		{"colors", flags{"count": "1"}, ""},
		{"colors", flags{"count": "257"}, ""},
		{"colors", flags{"count": "8", "dither": "foo"}, ""},
		{"palette", nil, ""},
		{"palette", flags{"palette": "web", "from": three}, ""},
		{"palette", flags{"from": words}, ""},
		{"palette", flags{"from": at("none.txt")}, ""},
		{"colormap", flags{"from": three}, ""},
		{"recolor", nil, "red=#000"},
		{"recolor", nil, "#F00"},
		{"recolor", nil, "256,0,0=#000"},
		{"transparent", nil, ""},
		{"background", flags{"color": "#F00", "off": "true"}, ""},
		{"resize", nil, ""},
		{"resize", flags{"width": "0"}, ""},
		{"resize", flags{"width": "5", "scale": "2"}, ""},
		{"resize", flags{"fit": "_x_"}, ""},
		{"resize", flags{"scale": "0"}, ""},
		{"resize", flags{"geometry": "big"}, ""},
		{"resize", flags{"width": "5", "max-colors": "1"}, ""},
		{"crop", nil, ""},
		{"crop", flags{"area": "0,0+6x1"}, ""},
		{"crop", flags{"area": "3,3-3,4"}, ""},
		{"crop", flags{"area": "all"}, ""},
		{"rotate", flags{"degrees": "45"}, ""},
		{"flip", nil, ""},
		{"screen", nil, ""},
		{"screen", flags{"size": "4x4"}, ""},
		{"screen", flags{"size": "9"}, ""},
		{"position", flags{"at": "-1,0"}, ""},
		{"select", flags{"frames": "0,,1"}, ""},
		{"select", flags{"frames": "0-2,2-0-1"}, ""},
		{"delete", flags{"frames": "0-"}, ""},
		{"replace", flags{"frames": "0,2"}, ""},
		{"insert", flags{"before": "0-1"}, ""},
		{"delay", flags{"time": "65536"}, ""},
		{"delay", nil, ""},
		{"disposal", flags{"method": "7"}, ""},
		{"loop", nil, ""},
		{"loop", flags{"count": "-1"}, ""},
		{"comment", flags{"text": ""}, ""},
		{"name", flags{"frame": "0", "name": "a/b"}, ""},
		{"name", flags{"frame": "0,1", "name": "a"}, ""},
		{"app-extension", flags{"app": "TOOLONGNAME1", "data": "x"}, ""},
		{"app-extension", flags{"app": "NETSCAPE2.0", "data": "x"}, ""},
		{"extension", flags{"number": "254", "data": "x"}, ""},
		{"extension", flags{"number": "7", "data": ""}, ""},
		{"strip", nil, ""},
	} {
		r := row{name: tc.verb + " usage", verb: tc.verb, flags: tc.flags, args: []string{in, out}, want: usage}
		if tc.verb == "merge" {
			r.args = []string{out, in}
		}
		if tc.list != "" {
			r.lists = map[string][]string{"change": {tc.list}}
		}
		rows = append(rows, r)
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			switch tc.script {
			case "none":
				tc.script = ""
			case "":
				tc.script = save
			}
			if tc.made == nil {
				tc.made = raw
			}
			if tc.verb == "" {
				tc.verb = "optimize"
			}
			tool(t, tc.script, tc.made)
			c := provider.Call{Path: "gifsicle " + tc.verb, Args: tc.args, Flags: tc.flags, Lists: tc.lists, Printer: printer(t)}
			providertest.Refuses(t, Provider, c, tc.want, dir)
		})
	}
	tool(t, save, raw)
	if v, _ := run(t, call(t, "optimize", nil, put(t, at("small.gif"), small), out)); v.Exit != 0 {
		t.Fatalf("a GIF without a screen width: got %+v", v)
	}
}

func TestInfoRefuses(t *testing.T) {
	dir := t.TempDir()
	tool(t, "", nil)
	in := put(t, filepath.Join(dir, "in.gif"), animation(t, 5, 0))
	if v, _ := run(t, call(t, "info", nil, in)); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
		t.Fatalf("got %+v", v)
	}
	if v, _ := run(t, call(t, "info", nil, put(t, filepath.Join(dir, "bad.gif"), []byte("GIF89a")))); v.Lead != "GIFSICLE_INVALID_IMAGE" || v.Exit != contract.ExitUsage {
		t.Fatalf("got %+v", v)
	}
}
