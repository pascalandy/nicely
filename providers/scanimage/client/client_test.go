package client

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestImages(t *testing.T) {
	for name, want := range map[string]Image{
		"color.png": {39, 19, 24}, "color.pnm": {39, 19, 24}, "color.tiff": {39, 19, 24}, "color.jpeg": {39, 19, 24},
		"gray16.png": {39, 19, 16}, "gray16.pnm": {39, 19, 16}, "gray16.tiff": {39, 19, 16},
		"line.png": {39, 19, 1}, "line.pnm": {39, 19, 1}, "line.tiff": {39, 19, 1},
	} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		format := strings.TrimPrefix(filepath.Ext(name), ".")
		if got, err := readImage(format, bytes.NewReader(raw)); err != nil || got != want {
			t.Errorf("%s: %+v %v", name, got, err)
		}
		if _, err := readImage(format, bytes.NewReader(append(slices.Clone(raw), 0))); err == nil {
			t.Errorf("%s: accepted a byte after the end", name)
		}
		for cut := range raw {
			if _, err := readImage(format, bytes.NewReader(raw[:cut])); err == nil {
				t.Errorf("%s: accepted %d of %d bytes", name, cut, len(raw))
				break
			}
		}
	}
	raw, _ := os.ReadFile("testdata/color.png")
	raw[len(raw)-20] ^= 1
	if _, err := readImage("png", bytes.NewReader(raw)); err == nil {
		t.Error("accepted a changed pixel")
	}
}

func TestParseOptions(t *testing.T) {
	raw, err := os.ReadFile("../sources/scanimage-test-options.txt")
	if err != nil {
		t.Fatal(err)
	}
	options, err := parseOptions(raw)
	if err != nil {
		t.Fatal(err)
	}
	find := func(name string) Option {
		i := slices.IndexFunc(options, func(o Option) bool { return o.Name == name })
		if i < 0 {
			t.Fatalf("no option %s", name)
		}
		return options[i]
	}
	if o := find("mode"); o.Group != "Scan Mode" || o.Value != "Gray" || o.State != "active" || strings.Join(o.Choices, ",") != "Gray,Color" ||
		o.Description != "Selects the scan mode (e.g., lineart, monochrome, or color)." {
		t.Errorf("mode: %+v", o)
	}
	if o := find("hand-scanner"); o.Value != "no" || strings.Join(o.Choices, ",") != "yes,no" {
		t.Errorf("hand-scanner: %+v", o)
	}
	if o := find("x"); o.Syntax != "0..200mm (in steps of 1)" || o.Value != "80" || o.Choices != nil {
		t.Errorf("x: %+v", o)
	}
	if o := find("int-constraint-word-list"); o.State != "inactive" || o.HasValue || o.Choices[8] != "1073741824" {
		t.Errorf("word list: %+v", o)
	}
	if o := find("button"); o.Syntax != "" || o.State != "inactive" {
		t.Errorf("button: %+v", o)
	}
	for _, text := range []string{"", "boom", "\nAll options specific to device `test':\nboom\n", "\nAll options specific to device `test':\n        text\n"} {
		if _, err := parseOptions([]byte(text)); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestLocalConfig(t *testing.T) {
	first, second, dir := t.TempDir(), t.TempDir(), t.TempDir()
	for path, text := range map[string]string{
		first + "/dll.conf": "# net\nnet\nepson2\nescl # web\ntest\nbrother9\n", second + "/dll.conf": "genesys\n",
		second + "/epson2.conf": "usb\nnet autodiscovery\n", second + "/pixma.conf": "bjnp://host-a\nauto_detection=no\n",
		second + "/dll.aliases": "alias \"Desk\" test:0\nalias Far net:host-a:test\n", second + "/genesys.conf": "usb 1 2\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(second+"/dll.d", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second+"/dll.d/hplip", []byte("hpaio\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SANE_CONFIG_DIR", first+":"+second)
	skipped, err := localConfig(dir, nil)
	if err != nil || strings.Join(skipped, " ") != "brother9 escl hpaio net" {
		t.Fatalf("%v %v", skipped, err)
	}
	for name, want := range map[string]string{
		"dll.conf": "epson2\ntest\n", "epson2.conf": "usb\n", "pixma.conf": "networking=no\nauto_detection=no\n",
		"dll.aliases": "alias \"Desk\" test:0\n", "genesys.conf": "usb 1 2\n",
	} {
		if raw, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(raw) != want {
			t.Errorf("%s: %q %v", name, raw, err)
		}
	}
}

func TestDeviceNames(t *testing.T) {
	for name, network := range map[string]bool{
		"test": false, "test:0": false, "epson2:libusb:001:004": false, "genesys:libusb:002:003": false, "v4l:/dev/video0": false,
		"hpaio:/usb/Deskjet?serial=1": false, "pixma:04A91912_1": false,
		"NET": true, "Escl": true, "net": true, "net:host-a:test": true, "escl:https://192.0.2.1": true, "epson2:net:192.0.2.1": true, "airscan:e0:Desk": true,
		"hpaio:/net/Deskjet?ip=192.0.2.1": true, "hpaio": true, "pixma:MFNP_host": true, "xerox_mfp:tcp host-a": true, "brother4:net1;dev0": true,
	} {
		if networkDevice(name) != network {
			t.Errorf("%s: network is not %v", name, network)
		}
	}
}

func TestAdjustments(t *testing.T) {
	settings := []Setting{{"x", "210", true}, {"l", "3", true}, {"resolution", "310", true}}
	got, err := adjustments([]byte("scanimage: rounded value of br-x from 213 to 200\nscanimage: rounded value of resolution from 310 to 300\n"), settings)
	if err != nil || len(got) != 2 || got[0] != (Adjustment{"x", "210", "200"}) || got[1] != (Adjustment{"resolution", "310", "300"}) {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := adjustments([]byte("scanimage: rounded value of br-x from -32765 to 0\n"), settings); err == nil {
		t.Error("accepted an overflow of x")
	}
	for _, value := range []string{"99999dpi", "99999", "1e9"} {
		if _, err := adjustments([]byte("scanimage: rounded value of resolution from -32768 to 1\n"), []Setting{{"resolution", value, true}}); err == nil {
			t.Errorf("accepted an overflow of %s", value)
		}
	}
	for value, read := range map[string]string{"99999cm": "-32768", "2000in": "-32768", "99999mm": "-32768"} {
		if _, err := adjustments([]byte("scanimage: rounded value of br-x from "+read+" to 0\n"), []Setting{{"x", value, true}}); err == nil {
			t.Errorf("accepted an overflow of %s", value)
		}
	}
	if got, err := adjustments([]byte("scanimage: rounded value of tl-x from 25.4 to 25\n"), []Setting{{"l", "1in", true}}); err != nil || got[0].Requested != "1in" {
		t.Errorf("one inch: %+v %v", got, err)
	}
}

func TestKnown(t *testing.T) {
	options := []Option{{Name: "mode", Syntax: "Gray|Color"}, {Name: "text", Syntax: "<string>"}, {Name: "flag", Syntax: "[=(yes|no)]"}, {Name: "button"}, {Name: "int", Syntax: "<int>"}, {Name: "fixed", Syntax: "<float>"}}
	for text, reason := range map[string]string{
		"mode=Gray": "", "flag": "", "flag=yes": "", "button": "", "text=": "", "int=2147483647": "", "fixed=-1.5": "",
		"text": "option_value", "mode": "option_value", "button=3": "option_button", "nope=1": "option_unknown", "int=3000000000": "option_overflow", "fixed=40000": "option_overflow",
	} {
		settings, err := ParseSettings([]string{text})
		if err != nil {
			t.Fatal(err)
		}
		var typed *Error
		if err := known(settings, options); errors.As(err, &typed) != (reason != "") || typed != nil && typed.Reason != reason {
			t.Errorf("%s: %v", text, err)
		}
	}
}
