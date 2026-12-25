package jpegoptim

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestFailuresNeverPublish(t *testing.T) {
	half, err := filepath.Abs("testdata/truncated.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{
		"unknown exit in the probe": "echo 'jpegoptim: unknown' >&2\nexit 3\n",
		"empty report":              "exit 0\n",
		"unknown report":            "echo 'all good'\n",
		"failure of the run":        accept + "exit 1\n",
		"no output":                 accept + "echo \"x,96x64,24bit,N,$size,3537,10.27,optimized\" >&2\n",
		"truncated output":          accept + "echo \"x,96x64,24bit,N,$size,3537,10.27,optimized\" >&2\n/bin/cat '" + half + "'\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := place(t, "photo.jpg", "optimal.jpg")
			before, _ := os.ReadFile(dir + "/optimal.jpg")
			fake(t, script)
			got, _ := run(t, call(t, "optimize", map[string]string{"force": "true"}, dir+"/photo.jpg", dir+"/optimal.jpg"))
			if got.Lead != contract.Runtime || got.Exit != contract.ExitRuntime {
				t.Fatalf("got %+v", got)
			}
			after, _ := os.ReadFile(dir + "/optimal.jpg")
			entries, _ := os.ReadDir(dir)
			if !bytes.Equal(before, after) || len(entries) != 2 {
				t.Fatalf("the folder changed: %v", entries)
			}
		})
	}
}

func TestCompetingWriter(t *testing.T) {
	for name, tc := range map[string]struct {
		force string
		want  contract.Verdict
	}{
		"replacement": {"true", contract.Verdict{Lead: "JPEGOPTIM_OUTPUT_CONFLICT", Exit: contract.ExitRuntime}},
		"creation":    {"false", contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := place(t, "photo.jpg")
			fake(t, answers(t, "testdata/optimal.jpg")+"printf raced > '"+dir+"/new.jpg'\n")
			if got, _ := run(t, call(t, "optimize", map[string]string{"force": tc.force}, dir+"/photo.jpg", dir+"/new.jpg")); got != tc.want {
				t.Fatalf("got %+v", got)
			}
			if raw, _ := os.ReadFile(dir + "/new.jpg"); string(raw) != "raced" {
				t.Fatalf("the other file was replaced: %q", raw)
			}
		})
	}
}

func TestOptionsReachJpegoptim(t *testing.T) {
	keepAll := "--strip-none --save-extra"
	for _, tc := range []struct {
		command, in, payload string
		flags                map[string]string
		keep                 []string
		want                 string
	}{
		{"optimize", "photo.jpg", "optimal.jpg", map[string]string{"threshold": "5", "auto-mode": "true"}, nil, keepAll + " --threshold=5 --auto-mode"},
		{"compress", "photo.jpg", "optimal.jpg", map[string]string{"quality": "70", "retry": "true"}, nil, keepAll + " --max=70 --retry"},
		{"compress", "photo.jpg", "optimal.jpg", map[string]string{"size": "50%"}, nil, keepAll + " --size=50%"},
		{"strip", "tagged.jpg", "tagged.jpg", nil, []string{"com", "exif", "icc", "iptc", "xmp"}, "--force --strip-all --keep-com --keep-exif --keep-icc --keep-iptc --keep-xmp"},
		{"convert", "photo.jpg", "progressive.jpg", map[string]string{"to": "progressive"}, nil, keepAll + " --force --all-progressive"},
		{"convert", "progressive.jpg", "optimal.jpg", map[string]string{"to": "baseline"}, nil, keepAll + " --force --all-normal"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			dir := place(t, tc.in)
			log := fake(t, answers(t, "testdata/"+tc.payload))
			c := call(t, tc.command, tc.flags, dir+"/"+tc.in, dir+"/new.jpg")
			c.Lists = map[string][]string{"keep": tc.keep}
			if got, _ := run(t, c); got.Exit != 0 {
				t.Fatalf("got %+v", got)
			}
			raw, _ := os.ReadFile(log)
			in, _ := filepath.EvalSymlinks(dir + "/" + tc.in)
			want := "--csv --noaction --nofix " + tc.want + " " + in + "\n"
			if tc.command == "compress" {
				want = "--csv --noaction --nofix " + keepAll + " " + in + "\n--csv --noaction " + tc.want + " " + in + "\n"
			}
			want += "--csv --stdout " + tc.want + " " + in + "\n"
			if string(raw) != want {
				t.Fatalf("got %q, want %q", raw, want)
			}
		})
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	for command, flags := range writers {
		dir := place(t, "photo.jpg")
		fake(t, answers(t, "testdata/optimal.jpg"))
		dry := map[string]string{"dry-run": "true"}
		maps.Copy(dry, flags)
		got, data := run(t, call(t, command, dry, dir+"/photo.jpg", dir+"/new.jpg"))
		entries, _ := os.ReadDir(dir)
		if got.Exit != 0 || len(entries) != 1 || data["dry_run"] != true || data["bytes_estimated"] != int64(3537) || data["pending_checks"] == nil {
			t.Fatalf("%s: got %+v, %v, %v", command, got, data, entries)
		}
	}
}

// TestStripWarnsAboutAppearance loses the rotation, the colors and the second image one by one.
func TestStripWarnsAboutAppearance(t *testing.T) {
	dir := place(t, "tagged.jpg", "photo.jpg", "hdr.jpg")
	raw, _ := os.ReadFile(dir + "/tagged.jpg")
	upright := bytes.Clone(raw)
	at := bytes.Index(raw, []byte("\x01\x12\x00\x03\x00\x00\x00\x01\x00"))
	if at < 0 {
		t.Fatal("the fixture has no orientation")
	}
	upright[at+9] = 1
	if err := os.WriteFile(dir+"/upright.jpg", upright, 0o600); err != nil {
		t.Fatal(err)
	}
	fake(t, answers(t, "testdata/optimal.jpg"))
	for _, tc := range []struct {
		in                     string
		keep                   []string
		rotation, color, extra bool
	}{
		{"tagged.jpg", nil, true, true, false},
		{"tagged.jpg", []string{"icc"}, true, false, false},
		{"tagged.jpg", []string{"exif"}, false, true, false},
		{"tagged.jpg", []string{"exif", "icc"}, false, false, false},
		{"upright.jpg", []string{"icc"}, false, false, false},
		{"hdr.jpg", nil, false, false, true},
		{"photo.jpg", nil, false, false, false},
	} {
		c := call(t, "strip", map[string]string{"dry-run": "true"}, dir+"/"+tc.in, dir+"/new.jpg")
		c.Lists = map[string][]string{"keep": tc.keep}
		out := strip(t.Context(), c)
		data, _ := out.Data.(map[string]any)
		warned := len(out.Warnings) == 1 && out.Warnings[0].Code == "JPEGOPTIM_APPEARANCE_CHANGED"
		if len(out.Errors) != 0 || warned != (tc.rotation || tc.color || tc.extra) || data["rotation_lost"] != tc.rotation || data["color_profile_lost"] != tc.color || data["extra_data_lost"] != tc.extra {
			t.Errorf("%s, keep %v: got %+v", tc.in, tc.keep, out)
		}
	}
	c := call(t, "strip", nil, dir+"/tagged.jpg", dir+"/new.jpg")
	if out := strip(t.Context(), c); len(out.Errors) != 0 || len(out.Warnings) != 1 {
		t.Errorf("run: got %+v", out)
	}
}

// TestNoGain writes a copy when jpegoptim skips the photo.
func TestNoGain(t *testing.T) {
	for command, flags := range map[string]map[string]string{"optimize": nil, "compress": {"quality": "100"}} {
		dir := place(t, "optimal.jpg")
		fake(t, strings.ReplaceAll(answers(t, "testdata/optimal.jpg"), "optimized", "skipped"))
		got, data := run(t, call(t, command, flags, dir+"/optimal.jpg", dir+"/new.jpg"))
		before, _ := os.ReadFile(dir + "/optimal.jpg")
		if after, err := os.ReadFile(dir + "/new.jpg"); got.Exit != 0 || data["optimized"] != false || err != nil || !bytes.Equal(before, after) {
			t.Errorf("%s: got %+v, %v, %v", command, got, data, err)
		}
	}
}

// TestEarlyChange lets another program write the output while jpegoptim still reads the input.
func TestEarlyChange(t *testing.T) {
	for command, flags := range writers {
		dir := place(t, "photo.jpg")
		if err := os.WriteFile(dir+"/new.jpg", []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		fake(t, "[ -e '"+dir+"/done' ] || { printf raced > '"+dir+"/new.jpg'; : > '"+dir+"/done'; }\n"+answers(t, "testdata/optimal.jpg"))
		force := map[string]string{"force": "true"}
		maps.Copy(force, flags)
		got, _ := run(t, call(t, command, force, dir+"/photo.jpg", dir+"/new.jpg"))
		if raw, _ := os.ReadFile(dir + "/new.jpg"); got.Lead != "JPEGOPTIM_OUTPUT_CONFLICT" || string(raw) != "raced" {
			t.Errorf("%s: got %+v, %q", command, got, raw)
		}
	}
}

// TestMessages names the part of the call that is wrong.
func TestMessages(t *testing.T) {
	dir := place(t, "photo.jpg")
	fake(t, answers(t, "testdata/optimal.jpg"))
	for want, c := range map[string]provider.Call{
		"The input is not a readable file": call(t, "optimize", nil, dir+"/none.jpg", dir+"/new.jpg"),
		"The output path cannot be used":   call(t, "optimize", nil, dir+"/photo.jpg", dir+"/none/new.jpg"),
		"An option is out of its range":    call(t, "compress", map[string]string{"quality": "101"}, dir+"/photo.jpg", dir+"/new.jpg"),
	} {
		if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) != 1 || !strings.HasPrefix(out.Errors[0].Message, want) {
			t.Errorf("got %+v, want %q", out.Errors, want)
		}
	}
}

func TestPathsAndPermissions(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	dir := place(t, "photo.jpg")
	t.Chdir(dir)
	for _, err := range []error{os.Rename("photo.jpg", "-photo.jpg"), os.MkdirAll("real/deep", 0o700), os.Symlink("real/deep", "link"), os.Link("-photo.jpg", "real/photo.jpg")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	payload := filepath.Join(dir, "payload")
	raw, _ := os.ReadFile("-photo.jpg")
	if err := os.WriteFile(payload, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][2]string{{"-photo.jpg", "-new.jpg"}, {"link/../photo.jpg", "link/../new.jpg"}} {
		log := fake(t, answers(t, payload))
		if got, _ := run(t, call(t, "optimize", nil, tc[0], tc[1])); got.Exit != 0 {
			t.Fatalf("%v: got %+v", tc, got)
		}
		info, err := os.Stat(tc[1])
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%v: got %v, %v", tc, info, err)
		}
		if args, _ := os.ReadFile(log); strings.Contains(string(args), " -photo.jpg") {
			t.Fatalf("the name can read as an option: %q", args)
		}
	}
	if _, err := os.Stat("real/new.jpg"); err != nil {
		t.Fatal("the output did not follow the link")
	}
}
