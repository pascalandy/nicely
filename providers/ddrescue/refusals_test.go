package ddrescue

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/ddrescue/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestRefusals checks each refusal before the work, in both modes. The fake would fail a call that reaches ddrescue.
func TestRefusals(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	const usage, confirm = contract.UsageInvalid, contract.ConfirmationRequired
	for _, tc := range []struct {
		command string
		flags   flags
		want    contract.Code
	}{
		{"copy none new new.map", nil, client.CodeFileNotFound},
		{"copy none/../in new new.map", nil, client.CodeFileNotFound},
		{"resume in none half.map", nil, client.CodeFileNotFound},
		{"resume in half none", nil, client.CodeFileNotFound},
		{"simulate in none new new.map", nil, client.CodeFileNotFound},
		{"generate in none new.map", nil, client.CodeFileNotFound},
		{"fill zeros half.map none new", flags{"status": "bad"}, client.CodeFileNotFound},
		{"copy in new new.map", flags{"domain": "none"}, client.CodeFileNotFound},
		{"copy locked new new.map", nil, client.CodePermissionDenied},
		{"copy-within locked new", flags{"output-position": "1"}, client.CodePermissionDenied},
		{"copy dir new new.map", nil, usage},
		{"copy in dir new.map", flags{"force": "true"}, usage},
		{"copy in none/new new.map", nil, usage},
		{"copy in new none/new.map", nil, usage},
		{"copy in in new.map", flags{"force": "true"}, usage},
		{"copy in alias new.map", flags{"force": "true"}, usage},
		{"copy in new new", nil, usage},
		{"copy in new half.map", flags{"domain": "half.map", "force": "true"}, usage},
		{"simulate in half.map half.map new.map", flags{"force": "true"}, usage},
		{"generate in zeros zeros", flags{"force": "true"}, usage},
		{"fill zeros half.map mark zeros", flags{"status": "bad", "force": "true"}, usage},
		{"copy-within in in", flags{"output-position": "1", "force": "true"}, usage},
		{"copy half half.map new.map", nil, confirm},
		{"copy in new half.map", nil, confirm},
		{"resume in half half.map", nil, confirm},
		{"simulate in half.map half new.map", nil, confirm},
		{"generate in zeros half.map", nil, confirm},
		{"fill zeros half.map mark half", flags{"status": "bad"}, confirm},
		{"copy-within in half", flags{"output-position": "1"}, confirm},
		{"copy in new new.map", flags{"position": "1024"}, usage},
		{"copy in new new.map", flags{"position": "-1"}, usage},
		{"copy in new new.map", flags{"size": "0"}, usage},
		{"copy in new new.map", flags{"output-position": "-5"}, usage},
		{"copy in new new.map", flags{"output-position": "1000000000001"}, usage},
		{"resume in half half.map", flags{"retries": "11", "force": "true"}, usage},
		{"resume in half half.map", flags{"retries": "-1", "force": "true"}, usage},
		{"fill zeros half.map mark new", nil, usage},
		{"fill zeros half.map mark new", flags{"status": "good"}, usage},
		{"copy-within in new", flags{"position": "7", "output-position": "7"}, usage},
		{"copy-within in new", nil, usage},
		{"copy empty new new.map", nil, client.CodeNothingToDo},
		{"copy-within empty new", flags{"output-position": "7"}, client.CodeNothingToDo},
		{"generate in empty new.map", nil, client.CodeNothingToDo},
		{"generate empty in new.map", nil, client.CodeNothingToDo},
		{"fill zeros half.map empty new", flags{"status": "bad"}, client.CodeNothingToDo},
		{"fill zeros half.map mark new", flags{"status": "untried"}, client.CodeNothingToDo},
		{"fill zeros half.map mark new", flags{"status": "bad", "size": "512"}, client.CodeNothingToDo},
		{"copy in new new.map", flags{"domain": "bad.map"}, client.CodeNothingToDo},
		{"copy in new new.map", flags{"domain": "half.map", "position": "512"}, client.CodeNothingToDo},
		{"simulate in bad.map new new.map", nil, client.CodeNothingToDo},
		{"resume half half half.map", flags{"force": "true"}, usage},
		{"resume short half half.map", flags{"force": "true"}, client.CodeFilesMismatch},
		{"resume in short half.map", flags{"force": "true"}, client.CodeFilesMismatch},
		{"resume in half half.map", flags{"force": "true", "output-position": "1"}, client.CodeFilesMismatch},
		{"resume in half half.map", flags{"force": "true", "position": "600", "output-position": "0"}, client.CodeFilesMismatch},
		{"resume other half half.map", flags{"force": "true"}, client.CodeFilesMismatch},
		{"copy pipe new new.map", nil, usage},
		{"copy in pipe new.map", flags{"force": "true"}, usage},
		{"generate short in new.map", nil, client.CodeFilesMismatch},
		{"fill half half.map mark new", flags{"status": "bad"}, client.CodeFilesMismatch},
		{"fill short half.map mark new", flags{"status": "bad"}, client.CodeFilesMismatch},
	} {
		t.Run(tc.command, func(t *testing.T) {
			dir := folder(t)
			write(t, "empty", "")
			write(t, "short", source[:100])
			write(t, "other", strings.ToUpper(source))
			if err := syscall.Mkfifo("pipe", 0o600); err != nil {
				t.Fatal(err)
			}
			write(t, "bad.map", "0 + 1\n0 1024 -\n")
			write(t, "locked", source)
			if err := os.Chmod("locked", 0); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir("dir", 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Link("in", "alias"); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, dir)
			fake(t, "1.30", "echo reached >&2; exit 1")
			exit, _ := registry(t).Exit(tc.want)
			// The helper cannot read the locked file, so snapshot protects the folder.
			providertest.Refuses(t, Provider, call(t, tc.command, tc.flags), contract.Verdict{Lead: tc.want, Exit: exit}, filepath.Join(dir, "in"))
			after := snapshot(t, dir)
			if len(before) != len(after) {
				t.Fatal("a file appeared or disappeared")
			}
			for path, content := range before {
				if after[path] != content {
					t.Errorf("%s changed", path)
				}
			}
		})
	}
}

func TestInvalidMaps(t *testing.T) {
	for _, content := range []string{
		"",
		"garbage\n",
		"0 + 1\n",
		"0 + 1\n0 512 +\n600 424 -\n",
		"0 + 1\n0 512 +\n512 51",
		"0 + 1\n0 512 x\n",
		"0 + 1\n0 5_12 +\n",
		"\x00",
		"0 + 1\n0 512 + 7\n",
		"0 + 1\n0\u00a0512 +\n",
		"0\u00a0+ 1\n0 512 +\n",
		"\u00a0# comment\n0 + 1\n0 512 +\n",
		"0 + 1\n0\u0085512 +\n",
		"0 + 2147483648\n0 512 +\n",
		"0 + 0x1\n0 512 +\n",
	} {
		for _, command := range []string{"resume in half broken", "simulate in broken new new.map", "fill zeros broken mark new", "copy in new new.map"} {
			dir := folder(t)
			write(t, "broken", content)
			fake(t, "1.30", "echo reached >&2; exit 1")
			c := call(t, command, flags{"force": "true", "status": "bad"})
			if strings.HasPrefix(command, "copy") {
				c.Flags["domain"] = "broken"
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInvalidMap, Exit: contract.ExitUsage}, dir)
		}
	}
}

func TestEmptyMapArgument(t *testing.T) {
	for _, command := range []string{"copy in new new.map", "resume in half half.map", "simulate in placeholder new new.map"} {
		t.Run(command, func(t *testing.T) {
			dir := folder(t)
			fake(t, "1.30", "exit 1")
			c := call(t, command, flags{"force": "true"})
			if c.Path == "ddrescue simulate" {
				c.Args[1] = ""
			} else {
				c.Flags["domain"] = ""
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
		})
	}
}
