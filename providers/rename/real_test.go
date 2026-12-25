package rename

import (
	"os"
	"os/exec"
	"testing"

	"github.com/pascalandy/nicely/providers/rename/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestReal runs the installed perl-rename. The fake covers the publication without it.
func TestReal(t *testing.T) {
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the installed perl-rename")
	}
	if _, err := exec.LookPath("perl-rename"); err != nil {
		t.Fatal("perl-rename is not installed")
	}
	commands(t)
	for _, tc := range []struct {
		flags    flags
		from, to string
	}{
		{flags{"find": ".", "replace": "_"}, "a.b.txt", "a_b.txt"},
		{flags{"find": ".", "replace": "_", "all": "true"}, "a.b.txt", "a_b_txt"},
		{flags{"find": "a", "replace": "-", "ignore-case": "true", "all": "true"}, "AbaA", "-b--"},
		{flags{"find": "$HOME'\\@x", "replace": "$1'\\n@y"}, "$HOME'\\@x", "$1'\\n@y"},
		{flags{"find": `^(\d+)-(.*)\.md$`, "replace": "$2-$1$$.md", "regex": "true"}, "01-intro.md", "intro-01$.md"},
		{flags{"find": `^(x)?(a)`, "replace": "$1b$2", "regex": "true"}, "a.txt", "ba.txt"},
		{flags{"find": `$`, "replace": ".orig", "regex": "true"}, "main.c", "main.c.orig"},
		{flags{"find": `a/|b`, "replace": "/$$"[1:], "regex": "true"}, "ab", "a$"},
		{flags{"case": "lower"}, "ÉTÉ — 日本.TXT", "été — 日本.txt"},
		{flags{"case": "upper"}, "été.txt", "ÉTÉ.TXT"},
		{flags{"find": "é", "replace": "è", "all": "true", "case": "upper"}, "été.txt", "ÈTÈ.TXT"},
		{flags{"find": `^.`, "replace": "日", "regex": "true"}, "été", "日té"},
		{flags{"find": "É", "replace": "e", "ignore-case": "true"}, "été", "eté"},
		{flags{"find": "a", "replace": "-"}, "a", "-"},
		{flags{"find": " ", "replace": ";$(touch x)`y`"}, "a b", "a;$(touch x)`y`b"},
	} {
		inFolder(t, map[string]string{tc.from: "content"})
		done(t, "apply", tc.flags, tc.from)
		holds(t, map[string]string{tc.to: "content"})
	}
	inFolder(t, map[string]string{"x": "new", "é": "old", "é.~2~": "older", "y": "Y", "y.~x~": "odd", "z": "Z"})
	done(t, "replace", flags{"find": "x", "replace": "é", "force": "true"}, "x")
	refuses(t, newCall(t, "replace", flags{"find": "z", "replace": "y", "force": "true"}, "z"), client.CodeTargetExists, contract.ExitUsage)
	holds(t, map[string]string{"é": "new", "é.~3~": "old", "é.~2~": "older", "y": "Y", "y.~x~": "odd", "z": "Z"})
	refuses(t, newCall(t, "apply", flags{"find": "z", "replace": "new/z"}, "z"), client.CodeInvalidName, contract.ExitUsage)
	for _, find := range []string{"(", "[", "*", "a{2,1}{", `\p{IsNope}`, `(?{ system "touch pwned" })`, `(??{ "z" })`, "z(?<n>", `(?<=z+)`, `\1`} {
		f := flags{"find": find, "replace": "q", "regex": "true"}
		if find == "a{2,1}{" {
			f["find"], f["replace"] = "z", "$1"
		}
		refuses(t, newCall(t, "apply", f, "z"), client.CodeInvalidPattern, contract.ExitUsage)
	}
	holds(t, map[string]string{"é": "new", "é.~3~": "old", "é.~2~": "older", "y": "Y", "y.~x~": "odd", "z": "Z"})
}
