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

func TestStripWarnsAboutAppearance(t *testing.T) {
	dir := place(t, "tagged.jpg", "photo.jpg")
	fake(t, answers(t, "testdata/optimal.jpg"))
	for _, dry := range []string{"true", "false"} {
		for in, want := range map[string]int{"tagged.jpg": 1, "photo.jpg": 0} {
			c := call(t, "strip", map[string]string{"dry-run": dry}, dir+"/"+in, dir+"/new-"+in)
			out := strip(t.Context(), c)
			if len(out.Errors) != 0 || len(out.Warnings) != want || (want == 1 && out.Warnings[0].Code != "JPEGOPTIM_APPEARANCE_CHANGED") {
				t.Fatalf("%s, dry run %s: got %+v", in, dry, out)
			}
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
