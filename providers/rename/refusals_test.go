package rename

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/rename/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusalsInBothModes(t *testing.T) {
	useFake(t, "", "")
	dir := inFolder(t, map[string]string{
		"a.jpeg": "A", "b.jpeg": "B", "c.jpeg": "C", "c.jpg": "old", "c.jpg.bak": "older", "d.jpeg": "D", "d/a.jpeg": "x",
		"control\n.jpeg": "x", "q": "1", "q -> r": "2", "e.jpeg": "E", "e.jpg/in": "x",
	})
	for link, target := range map[string]string{"link.jpeg": "a.jpeg", "d.jpg": "nowhere"} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link("a.jpeg", "twin.jpg"); err != nil {
		t.Fatal(err)
	}
	with := func(f flags, pairs ...string) flags {
		for i := 0; i < len(pairs); i += 2 {
			f[pairs[i]] = pairs[i+1]
		}
		return f
	}
	for _, tc := range []struct {
		name, verb, sed string
		flags           flags
		files           []string
		code            contract.Code
	}{
		{"missing", "apply", "", jpg(), []string{"a.jpeg", "nope.jpeg"}, client.CodeFileNotFound},
		{"below a file", "apply", "", jpg(), []string{"a.jpeg/x.jpeg"}, client.CodeFileNotFound},
		{"folder", "apply", "", jpg(), []string{"d"}, contract.UsageInvalid},
		{"symbolic link", "copy", "", jpg(), []string{"link.jpeg"}, contract.UsageInvalid},
		{"twice", "apply", "", jpg(), []string{"a.jpeg", "./a.jpeg"}, contract.UsageInvalid},
		{"twice through a folder", "apply", "", jpg(), []string{"a.jpeg", "d/../a.jpeg"}, contract.UsageInvalid},
		{"control character", "apply", "", jpg(), []string{"control\n.jpeg"}, contract.UsageInvalid},
		{"no file", "apply", "", jpg(), nil, contract.UsageInvalid},
		{"no rule", "apply", "", flags{}, []string{"a.jpeg"}, contract.UsageInvalid},
		{"find alone", "apply", "", flags{"find": "a"}, []string{"a.jpeg"}, contract.UsageInvalid},
		{"empty find", "apply", "", flags{"find": "", "replace": "a"}, []string{"a.jpeg"}, contract.UsageInvalid},
		{"regex alone", "apply", "", flags{"case": "lower", "regex": "true"}, []string{"a.jpeg"}, contract.UsageInvalid},
		{"bad group", "apply", "", flags{"find": "a", "replace": "$x", "regex": "true"}, []string{"a.jpeg"}, contract.UsageInvalid},
		{"arrow", "apply", "s/r$/s/", jpg(), []string{"q", "q -> r"}, contract.UsageInvalid},
		{"taken", "apply", "", jpg(), []string{"a.jpeg", "c.jpeg"}, client.CodeTargetExists},
		{"taken by a broken link", "copy", "", jpg(), []string{"d.jpeg"}, client.CodeTargetExists},
		{"taken for a link", "link", "", jpg(), []string{"c.jpeg"}, client.CodeTargetExists},
		{"taken by an input", "apply", "s/^a/b/", jpg(), []string{"a.jpeg", "b.jpeg"}, client.CodeTargetExists},
		{"taken by an unchanged input", "replace", "s/^a/b/", jpg("force"), []string{"a.jpeg", "b.jpeg"}, client.CodeTargetExists},
		{"chain", "apply", "s/^b/c/;t;s/^a/b/", jpg(), []string{"a.jpeg", "b.jpeg"}, client.CodeTargetExists},
		{"collision", "apply", "s/^[ab]/z/", jpg(), []string{"a.jpeg", "b.jpeg"}, client.CodeNameCollision},
		{"another folder", "apply", "s/^/new\\//", jpg(), []string{"a.jpeg"}, client.CodeInvalidName},
		{"dots", "apply", "s/.*/../", jpg(), []string{"a.jpeg"}, client.CodeInvalidName},
		{"one dot", "apply", "s/.*/./", jpg(), []string{"a.jpeg"}, client.CodeInvalidName},
		{"empty name", "apply", "s/.*//", jpg(), []string{"a.jpeg"}, client.CodeInvalidName},
		{"long name", "apply", "s/a/" + strings.Repeat("n", 256) + "/", jpg(), []string{"a.jpeg"}, client.CodeInvalidName},
		{"replace without consent", "replace", "", jpg(), []string{"a.jpeg", "c.jpeg"}, contract.ConfirmationRequired},
		{"replace a folder", "replace", "", jpg("force"), []string{"e.jpeg"}, client.CodeTargetExists},
		{"replace its own link", "replace", "s/^a.jpeg/twin.jpg/", jpg("force"), []string{"a.jpeg"}, contract.UsageInvalid},
		{"backup taken", "replace", "", with(jpg("force"), "backup-suffix", ".bak"), []string{"c.jpeg"}, client.CodeBackupExists},
		{"backup collides", "replace", "s/^b.jpeg/c.jpg.o/;s/^c.jpeg/c.jpg/", with(jpg("force"), "backup-suffix", ".o"), []string{"b.jpeg", "c.jpeg"}, client.CodeNameCollision},
		{"empty suffix", "replace", "", with(jpg("force"), "backup-suffix", ""), []string{"c.jpeg"}, contract.UsageInvalid},
		{"suffix with a control character", "replace", "", with(jpg("force"), "backup-suffix", ".b\n"), []string{"c.jpeg"}, contract.UsageInvalid},
		{"suffix with a folder", "replace", "", with(jpg("force"), "backup-suffix", "/x"), []string{"c.jpeg"}, contract.UsageInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.sed != "" {
				names(t, tc.sed)
			}
			providertest.Refuses(t, Provider, newCall(t, tc.verb, tc.flags, tc.files...), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		// Root passes every permission check, so the mapping alone is tested.
		out := mapError(newCall(t, "apply", nil), &client.CodeError{Code: client.CodePermissionDenied, Text: "permission_denied", Path: "a"})
		if got := registry(t).Decide(out); got != (contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}) {
			t.Fatalf("got %+v", got)
		}
		return
	}
	useFake(t, "", "")
	inFolder(t, map[string]string{"d/a.jpeg": "A"})
	if err := os.Chmod("d", 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod("d", 0o700) })
	want := contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}
	providertest.Refuses(t, Provider, newCall(t, "apply", jpg(), "d/a.jpeg"), want, "d")
	wants(t, done(t, "preview", jpg(), "d/a.jpeg"), map[string]any{"changed": 1})
}

func TestMissingProgram(t *testing.T) {
	dir := inFolder(t, map[string]string{"a.jpeg": "A"})
	t.Setenv("PATH", t.TempDir())
	for _, verb := range []string{"apply", "copy", "link", "replace"} {
		providertest.Refuses(t, Provider, newCall(t, verb, jpg(), "a.jpeg"), contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	}
	refuses(t, newCall(t, "preview", jpg(), "a.jpeg"), contract.PrereqMissing, contract.ExitHuman)
	f := jpg("force")
	f["backup-suffix"] = ""
	refuses(t, newCall(t, "replace", f, "a.jpeg"), contract.PrereqMissing, contract.ExitHuman)
}

func TestPatternMessages(t *testing.T) {
	dir := inFolder(t, map[string]string{"a.jpeg": "A"})
	for message, code := range map[string]contract.Code{
		"Unmatched ( in regex; marked by <-- HERE in m/( <-- HERE / at (eval 3) line 1.": client.CodeInvalidPattern,
		"Eval-group not allowed at runtime, use re 'eval' in regex m/(?{ 1 })/":          client.CodeInvalidPattern,
		"Unknown user-defined property name \\p{main::IsNope} at (eval 3) line 1.":       client.CodeInvalidPattern,
		"ncly: the pattern has no such group":                                            client.CodeInvalidPattern,
		"Something new":                                                                  contract.Runtime,
	} {
		useFake(t, "message", message)
		exit := contract.ExitUsage
		if code == contract.Runtime {
			exit = contract.ExitRuntime
		}
		providertest.Refuses(t, Provider, newCall(t, "apply", jpg("regex"), "a.jpeg"), contract.Verdict{Lead: code, Exit: exit}, dir)
		providertest.Refuses(t, Provider, newCall(t, "apply", jpg(), "a.jpeg"), contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}, dir)
	}
}

func TestGitIndexCollision(t *testing.T) {
	useFake(t, "", "")
	dir := inFolder(t, map[string]string{"a.jpeg": "working tree"})
	bin := t.TempDir()
	const git = `#!/bin/sh
if [ "$1" = --version ]; then echo 'git version 2.98.0'; exit 0; fi
[ "$1" = --literal-pathspecs ] || exit 1
printf '100644 4a58007052a65fbc2fc3f910f2855f45a4058e74 0\ta.jpeg\000100644 65b2df87f7df3aeedef04be96703e55ac19c2cfb 0\ta.jpg\000'
`
	if err := os.WriteFile(bin+"/git", []byte(git), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	providertest.Refuses(t, Provider, newCall(t, "git", jpg(), "a.jpeg"), contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
}
