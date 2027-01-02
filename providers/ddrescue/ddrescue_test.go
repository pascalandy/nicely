package ddrescue

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// calls holds one good call of each command, with the fake that serves it.
var calls = []struct {
	command string
	flags   flags
	body    string
	seen    string
	outputs map[string]string
	data    fields
	text    string
}{
	{
		"copy in new new.map", nil, allGood, "-- in",
		map[string]string{"new": source},
		fields{"complete": true, "rescued_bytes": int64(1024), "new_bytes": int64(1024), "image_bytes": int64(1024), "bad_areas": 0},
		"Rescued all 1 kB of \"in\" to \"new\". The map is \"new.map\".\n",
	},
	{
		"simulate in half.map new new.map", nil, badTail, "--test-mode=half.map -- in",
		map[string]string{"new": source[:512]},
		fields{"complete": true, "selected_bytes": int64(512), "test_map": "half.map"},
		"",
	},
	{
		"copy in new new.map", nil, badTail, "-- in",
		map[string]string{"new": source[:512]},
		fields{"complete": false, "rescued_bytes": int64(512), "bad_bytes": int64(256), "pending_bytes": int64(256), "bad_areas": 1},
		"Rescued 512 B of 1 kB of \"in\" to \"new\". Bad: 256 B in 1 area(s). Still to try: 256 B. The map is \"new.map\".\n",
	},
	{
		"resume in half half.map",
		flags{"force": "true"},
		"/usr/bin/tail -c 512 \"$in\" >> \"$out\"; printf '" + head + "0x0 0x400 +\\n' > \"$map\"", "--retry-passes=1 -- in",
		map[string]string{"half": source},
		fields{"complete": true, "new_bytes": int64(512), "retries": int64(1)},
		"",
	},
	{
		"generate in zeros new.map", nil, onlyMap, "--generate-mode -- in",
		map[string]string{"zeros": source[:512] + strings.Repeat("\x00", 512)},
		fields{"complete": false, "rescued_bytes": int64(512), "pending_bytes": int64(512)},
		"Made the map \"new.map\". \"zeros\" seems to hold 512 B of 1 kB.\n",
	},
	{
		"fill zeros half.map mark new",
		flags{"status": "bad,untried"},
		markTail, "--fill-mode=-? -- mark",
		map[string]string{"new": source[:512] + strings.Repeat("BAD!", 128), "half.map": halfMap},
		fields{"filled_bytes": int64(512), "filled_blocks": 1, "bytes_written": int64(1024)},
		"Filled 512 B in 1 block(s) of \"zeros\", in the new file \"new\".\n",
	},
	{
		"copy-within in new",
		flags{"position": "512", "output-position": "1024", "size": "512"},
		"/usr/bin/tail -c 512 \"$in\" > \"$out.x\"; /bin/cat \"$out.x\" >> \"$out\"", "--same-file --input-position=512 --size=512 --output-position=1024 --reverse -- @STAGE",
		map[string]string{"new": source + source[512:], "in": source},
		fields{"copied_bytes": int64(512), "bytes_written": int64(1536)},
		"Copied 512 B of \"in\" to byte 1024, in the new file \"new\".\n",
	},
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestCommands(t *testing.T) {
	for i, tc := range calls {
		t.Run(fmt.Sprint(i, " ", tc.command), func(t *testing.T) {
			dir := folder(t)
			seen := fake(t, "1.30", tc.body)
			before := snapshot(t, dir)
			c := call(t, tc.command, tc.flags)
			c.Flags["dry-run"] = "true"
			plan := run(t, c)
			wantChecks := 1
			if strings.HasPrefix(tc.command, "copy ") || strings.HasPrefix(tc.command, "simulate ") || strings.HasPrefix(tc.command, "resume ") {
				wantChecks = 2
			}
			if len(plan.Errors) != 0 || plan.Data.(fields)["dry_run"] != true || len(plan.Data.(fields)["pending_checks"].([]provider.PendingCheck)) != wantChecks {
				t.Fatalf("%+v", plan)
			}
			if !maps.Equal(before, snapshot(t, dir)) {
				t.Fatal("the dry run changed a file")
			}
			delete(c.Flags, "dry-run")
			old := syscall.Umask(0o077)
			out := run(t, c)
			syscall.Umask(old)
			if len(out.Errors) != 0 {
				t.Fatalf("%+v", out)
			}
			data := out.Data.(fields)
			for key, want := range tc.data {
				if data[key] != want {
					t.Errorf("%s: got %v (%T), want %v", key, data[key], data[key], want)
				}
			}
			got, stage, _ := strings.Cut(read(t, seen), "-- ")
			if want, isStage := strings.CutSuffix(tc.seen, "-- @STAGE"); isStage {
				if got != want || !strings.Contains(stage, ".ncly-") {
					t.Errorf("got the options %q for %q", got, stage)
				}
			} else if read(t, seen) != tc.seen {
				t.Errorf("got the call %q", read(t, seen))
			}
			for path, want := range tc.outputs {
				if read(t, path) != want {
					t.Errorf("%s holds %q", path, read(t, path))
				}
			}
			for path := range snapshot(t, dir) {
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm()&0o077 != 0 {
					t.Errorf("%s: %v %v", path, info, err)
				}
				if strings.HasSuffix(path, ".map") {
					gotMap := read(t, path)
					for _, forbidden := range []string{"secret", "# Command line:", "# Start time:", "# Current time:"} {
						if strings.Contains(gotMap, forbidden) {
							t.Errorf("%s keeps %q", path, forbidden)
						}
					}
				}
			}
		})
	}
}

func TestText(t *testing.T) {
	for i, tc := range calls {
		if tc.text == "" {
			continue
		}
		for _, dry := range []bool{true, false} {
			t.Run(fmt.Sprint(i, dry), func(t *testing.T) {
				folder(t)
				fake(t, "1.30", tc.body)
				c := call(t, tc.command, tc.flags)
				var stdout bytes.Buffer
				c.JSON, c.Stdout = false, &stdout
				if dry {
					c.Flags["dry-run"] = "true"
				}
				out := run(t, c)
				if len(out.Errors) != 0 || !dry && stdout.String() != tc.text || dry && !strings.HasPrefix(stdout.String(), "Plan: ") {
					t.Fatalf("%+v %q", out, stdout.String())
				}
			})
		}
	}
}

func TestPrerequisite(t *testing.T) {
	check := func(t *testing.T) {
		folder(t)
		for _, tc := range calls {
			for _, dry := range []string{"true", "false"} {
				c := call(t, tc.command, tc.flags)
				c.Flags["dry-run"] = dry
				if v := registry(t).Decide(run(t, c)); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
					t.Fatalf("%s: got %+v", tc.command, v)
				}
			}
		}
	}
	t.Run("missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		check(t)
	})
	t.Run("older release", func(t *testing.T) {
		fake(t, "1.29", "exit 9")
		check(t)
	})
}

// TestOptions proves that each flag reaches ddrescue in its own form.
func TestOptions(t *testing.T) {
	for _, tc := range []struct {
		command string
		flags   flags
		want    string
	}{
		{"copy in new new.map", flags{"position": "100", "size": "50", "output-position": "0"}, "--input-position=100 --size=50 --output-position=0 "},
		{"copy in new new.map", flags{"domain": "half.map", "full-size": "true"}, "--domain-mapfile=half.map --extend-outfile=1024 "},
		{"copy in new new.map", flags{"position": "24", "output-position": "0", "full-size": "true"}, "--input-position=24 --output-position=0 --extend-outfile=1000 "},
		{"copy in new new.map", flags{"domain": "-"}, "--domain-mapfile=./- "},
		{"resume in half half.map", flags{"retries": "10", "force": "true"}, "--retry-passes=10 "},
		{"resume in half half.map", flags{"retries": "0", "force": "true"}, ""},
		{"fill zeros half.map mark new", flags{"status": "unscraped,bad", "location": "true"}, "--fill-mode=l/- "},
		{"copy-within in new", flags{"position": "512", "output-position": "0"}, "--same-file --input-position=512 --output-position=0 "},
	} {
		folder(t)
		write(t, "-", halfMap)
		seen := fake(t, "1.30", "exit 1")
		if v := registry(t).Decide(run(t, call(t, tc.command, tc.flags))); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Fatalf("%s: got %+v", tc.command, v)
		}
		if got, _, _ := strings.Cut(read(t, seen), "-- "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.command, got, tc.want)
		}
	}
}

// TestPaths proves that a path stays as written, and that no path reads as an option.
func TestPaths(t *testing.T) {
	for path, want := range map[string]string{"link/../data": "link/../data", "-data": "./-data", "-": "./-", "a b;$(x)": "a b;$(x)", "line\nend": "line\nend"} {
		folder(t)
		if err := os.MkdirAll("far/inner", 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("far/inner", "link"); err != nil {
			t.Fatal(err)
		}
		target := path
		if path == "link/../data" {
			target = "far/data"
		}
		write(t, target, source)
		seen := fake(t, "1.30", allGood)
		c := call(t, "copy", nil)
		c.Args = []string{path, "-new", "-new.map"}
		c.Flags["dry-run"] = "true"
		if out := run(t, c); len(out.Errors) != 0 {
			t.Fatalf("%q: dry run: %+v", path, out)
		}
		if _, err := os.Lstat("-new"); err == nil {
			t.Fatalf("%q: the dry run wrote", path)
		}
		delete(c.Flags, "dry-run")
		if out := run(t, c); len(out.Errors) != 0 {
			t.Fatalf("%q: %+v", path, out)
		}
		if read(t, seen) != "-- "+want || read(t, "-new") != source {
			t.Errorf("%q: got %q", path, read(t, seen))
		}
	}
}

func TestDeclaredCodes(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, declared := range m.DeclaredCodes {
		if _, ok := texts[declared.Code]; !ok {
			t.Errorf("%s has no text", declared.Code)
		}
	}
	if len(texts) != len(m.DeclaredCodes)+2 {
		t.Errorf("%d texts for %d codes", len(texts), len(m.DeclaredCodes))
	}
}
