package ddrescue

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/ddrescue/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestFailedRuns proves that a run that lies or fails never changes a file of the user.
func TestFailedRuns(t *testing.T) {
	const runtime = contract.Runtime
	good := func(blocks string) string { return "printf '" + head + blocks + "' > \"$map\"" }
	for name, tc := range map[string]struct {
		command, body string
		flags         flags
		want          contract.Code
	}{
		"exit 1":              {"copy in half half.map", "echo 'No space left on device' >&2; exit 1", nil, runtime},
		"exit 2":              {"resume in half half.map", "exit 2", nil, runtime},
		"no map":              {"copy in half half.map", "/bin/cat \"$in\" > \"$out\"", nil, runtime},
		"broken map":          {"copy in half half.map", "/bin/cat \"$in\" > \"$out\"; echo 0 > \"$map\"", nil, runtime},
		"no image":            {"copy in half half.map", good("0 1024 +\\n"), nil, runtime},
		"cut image":           {"copy in half half.map", "/usr/bin/head -c 1000 \"$in\" > \"$out\"; " + good("0 1024 +\\n"), nil, runtime},
		"long image":          {"copy in half half.map", "/bin/cat \"$in\" > \"$out\"; echo >> \"$out\"; " + good("0 1024 +\\n"), nil, runtime},
		"other image":         {"copy in half half.map", "/bin/cat \"$in\" | /usr/bin/tr 0 1 > \"$out\"; " + good("0 1024 +\\n"), nil, runtime},
		"nothing rescued":     {"copy in half half.map", ": > \"$out\"; " + good("0 1024 -\\n"), nil, client.CodeNothingRescued},
		"nothing simulated":   {"simulate in test.map half half.map", ": > \"$out\"; " + good("0 1024 *\\n"), nil, client.CodeNothingRescued},
		"lost block":          {"resume in half half.map", good("0 1024 -\\n"), nil, runtime},
		"old data changed":    {"resume in half half.map", "/bin/cat \"$in\" | /usr/bin/tr 0 1 > \"$out\"; " + good("0 1024 +\\n"), nil, runtime},
		"outside the area":    {"copy in half half.map", allGood, flags{"size": "512"}, runtime},
		"claims missing data": {"generate in half half.map", good("0 1024 +\\n"), nil, runtime},
		"leaves out data":     {"generate in zeros half.map", good("0 1024 ?\\n"), nil, runtime},
		"no fill":             {"fill zeros test.map mark half", ":", flags{"status": "bad"}, runtime},
		"no move":             {"copy-within in half", ":", flags{"output-position": "9"}, runtime},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t)
			write(t, "test.map", halfMap)
			fake(t, "1.30", tc.body)
			before := snapshot(t, dir)
			c := call(t, tc.command, tc.flags)
			c.Flags["force"] = "true"
			v := registry(t).Decide(run(t, c))
			if v.Lead != tc.want || v.Exit != contract.ExitRuntime {
				t.Fatalf("got %+v", v)
			}
			after := snapshot(t, dir)
			for path, content := range before {
				if after[path] != content {
					t.Errorf("%s changed", path)
				}
			}
			if len(after) != len(before) {
				t.Errorf("files stay behind: %d, then %d", len(before), len(after))
			}
		})
	}
}

// TestCompetingWriter proves that a file that appears or changes during the run stays as the other program left it.
func TestCompetingWriter(t *testing.T) {
	for _, tc := range []struct {
		command, write string
		flags          flags
		want           contract.Code
		exit           contract.ExitCode
		image          string
	}{
		{"copy in new new.map", "new", nil, contract.ConfirmationRequired, contract.ExitUsage, "theirs"},
		{"copy in new new.map", "new.map", nil, client.CodeOutputConflict, contract.ExitRuntime, source},
		{"copy in new new.map", "new", flags{"force": "true"}, client.CodeOutputConflict, contract.ExitRuntime, "theirs"},
		{"copy in half new.map", "half", flags{"force": "true"}, client.CodeOutputConflict, contract.ExitRuntime, "theirs"},
		{"resume in half half.map", "half", flags{"force": "true"}, client.CodeOutputConflict, contract.ExitRuntime, "theirs"},
	} {
		dir := folder(t)
		fake(t, "1.30", allGood+"; printf theirs > '"+filepath.Join(dir, tc.write)+"'")
		v := registry(t).Decide(run(t, call(t, tc.command, tc.flags)))
		if v.Lead != tc.want || v.Exit != tc.exit {
			t.Fatalf("%s: got %+v", tc.write, v)
		}
		if read(t, tc.write) != "theirs" || read(t, strings.Fields(tc.command)[2]) != tc.image {
			t.Errorf("%s: the file of the other program changed", tc.write)
		}
	}
}

// TestLockedFolder proves the refusal of a folder that takes no new file.
func TestLockedFolder(t *testing.T) {
	folder(t)
	if err := os.Mkdir("closed", 0o500); err != nil {
		t.Fatal(err)
	}
	fake(t, "1.30", allGood)
	v := registry(t).Decide(run(t, call(t, "copy in closed/new new.map", nil)))
	if v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
		t.Fatalf("got %+v", v)
	}
}
