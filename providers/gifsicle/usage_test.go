package gifsicle

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// wrongUse is one call with a flag or a value that the command refuses.
type wrongUse struct {
	verb  string
	flags flags
	list  string
}

// wrongUses lists the refusals of the values. three holds three colors, words is no palette, and none does not exist.
func wrongUses(three, words, none string) []wrongUse {
	return []wrongUse{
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
		{"palette", flags{"from": none}, ""},
		{"colormap", flags{"from": three}, ""},
		{"recolor", nil, "red=#000"},
		{"recolor", nil, "#F00"},
		{"recolor", nil, "256,0,0=#000"},
		{"recolor", nil, "#F00=#000 #FF0000=#FFF"},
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
		{"replace", flags{"frames": "0,0,2"}, ""},
		{"replace", flags{"frames": "0,2,1,2"}, ""},
		{"resize", flags{"geometry": "x"}, ""},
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
		{"extension", flags{"number": "-1", "data": "x"}, ""},
		{"extension", flags{"number": "1", "data": "x"}, ""},
		{"extension", flags{"number": "206", "data": "x"}, ""},
		{"extension", flags{"number": "249", "data": "x"}, ""},
		{"extension", flags{"number": "254", "data": "x"}, ""},
		{"extension", flags{"number": "255", "data": "x"}, ""},
		{"extension", flags{"number": "7", "data": ""}, ""},
		{"strip", nil, ""},
	}
}

// TestRefusesBeforeTheConfirmation tells what is wrong with a call before it asks to replace a file.
func TestRefusesBeforeTheConfirmation(t *testing.T) {
	dir := t.TempDir()
	raw := animation(t, 5, 1)
	in, old := put(t, filepath.Join(dir, "in.gif"), raw), put(t, filepath.Join(dir, "old.gif"), []byte("keep"))
	cut := put(t, filepath.Join(dir, "cut.gif"), raw[:len(raw)-4])
	bad := put(t, filepath.Join(dir, "bad.gif"), narrowed(raw))
	tool(t, save, raw)
	for _, tc := range []struct {
		input string
		flags flags
		want  contract.Code
	}{{in, flags{"level": "9"}, contract.UsageInvalid}, {cut, nil, "GIFSICLE_INVALID_IMAGE"}, {bad, nil, "GIFSICLE_INVALID_IMAGE"}, {in, nil, contract.ConfirmationRequired}} {
		if v, _ := run(t, call(t, "optimize", tc.flags, tc.input, old)); v.Lead != tc.want {
			t.Errorf("%+v: got %+v", tc, v)
		}
	}
}
