package gifsicle

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	// A frame name stands in an extension before its frame, and the first frame starts after the color table and the loop.
	named := func(names ...string) string {
		data, at := bytes.Clone(raw[:len(raw)-1]), 0
		for _, name := range names {
			at += bytes.Index(data[at:], []byte("\x21\xf9"))
			block := append([]byte{0x21, 0xce, byte(len(name))}, name+"\x00"...)
			data = append(data[:at:at], append(block, data[at:]...)...)
			at += len(block) + 2
		}
		return put(t, filepath.Join(dir, strings.ReplaceAll(strings.Join(names, "+"), " ", "_")+" named.gif"), append(data, 0x3b))
	}
	rows = append(rows,
		row{name: "used frame name", verb: "name", flags: flags{"frame": "0", "name": "b"}, args: []string{named("a", "b"), out}, want: usage},
		row{name: "unsafe frame name", verb: "explode", flags: flags{"by-name": "true"}, args: []string{named("a b"), out}, want: usage},
		row{name: "same frame names", verb: "explode", flags: flags{"by-name": "true"}, args: []string{named("a", "a"), out}, want: usage},
		row{name: "too many pixels", args: []string{put(t, at("wide.gif"), narrowed(raw)), out}, want: own("GIFSICLE_INVALID_IMAGE")},
	)
	for name, path := range bad {
		rows = append(rows, row{name: "damaged, " + name, args: []string{path, out}, want: own("GIFSICLE_INVALID_IMAGE")})
	}
	for _, tc := range wrongUses(three, words, at("none.txt")) {
		r := row{name: tc.verb + " usage", verb: tc.verb, flags: tc.flags, args: []string{in, out}, want: usage}
		if tc.verb == "merge" {
			r.args = []string{out, in}
		}
		if tc.list != "" {
			r.lists = map[string][]string{"change": strings.Fields(tc.list)}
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
	for _, tc := range []flags{{"fit": "60000x60000"}, {"geometry": "60000x60000>"}, {"geometry": "60000x10"}, {"geometry": "320x>"}, {"geometry": "x4"}, {"geometry": "5x4!"}} {
		tc["force"] = "true"
		if v, _ := run(t, call(t, "resize", tc, in, at("sized.gif"))); v.Exit != 0 {
			t.Errorf("%v: got %+v", tc, v)
		}
	}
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
