package jdupes

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func file(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		if path == "tree/x\xff" && errors.Is(err, syscall.EILSEQ) {
			t.Skip("This filesystem rejects invalid UTF-8 names (as APFS does)")
		}
		t.Fatal(err)
	}
}

func fixture(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("tree", 0o700); err != nil {
		t.Fatal(err)
	}
	file(t, "tree/a", "abc")
	file(t, "tree/b", "abc")
}

func success(t *testing.T, call provider.Call) fields {
	t.Helper()
	out := handle(t.Context(), call)
	if len(out.Errors) > 0 {
		t.Fatal(out.Errors)
	}
	return out.Data.(fields)
}

func stat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

const matches = `printf 'tree/a\0tree/b\0\n'`

func TestLinks(t *testing.T) {
	fixture(t)
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		fake(t, matches)
	}
	if err := os.Chmod("tree/b", 0o640); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(981173106, 123456789)
	if err := os.Chtimes("tree/a", stamp, stamp); err != nil {
		t.Fatal(err)
	}
	stamp = stat(t, "tree/a").ModTime()
	for _, verb := range []string{"hardlink", "split"} {
		call := invocation(t, verb, "tree")
		call.Flags["dry-run"] = "true"
		before := stat(t, "tree/b")
		if success(t, call)["duplicates"] != 1 || !os.SameFile(before, stat(t, "tree/b")) {
			t.Fatal("unexpected plan")
		}
		delete(call.Flags, "dry-run")
		if got := registry(t).Decide(handle(t.Context(), call)); got.Lead != contract.ConfirmationRequired {
			t.Fatal(got)
		}
		call.Flags["force"] = "true"
		success(t, call)
		if os.SameFile(stat(t, "tree/a"), stat(t, "tree/b")) == (verb == "split") {
			t.Fatal(verb)
		}
		for _, path := range []string{"tree/a", "tree/b"} {
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "abc" || stat(t, path).Mode().Perm() != 0o600 || !stat(t, path).ModTime().Equal(stamp) {
				t.Fatalf("%s changed contents or mode: %s", verb, path)
			}
		}
	}
}

func TestReads(t *testing.T) {
	fixture(t)
	if err := os.Link("tree/a", "tree/link"); err != nil {
		t.Fatal(err)
	}
	fake(t, `printf 'tree/a\0tree/link\0tree/b\0\0\n'`)
	summary := success(t, invocation(t, "summary", "tree"))
	if summary["bytes"] != int64(3) || summary["duplicates"] != 1 {
		t.Fatal(summary)
	}
	if success(t, invocation(t, "check", "tree"))["found"] != true {
		t.Fatal("missing match")
	}
	group := success(t, invocation(t, "find", "tree"))["groups"].([][]string)[0]
	if strings.Join(group, ",") != "tree/a,tree/b" {
		t.Fatal(group)
	}
}

func TestUniqueByteName(t *testing.T) {
	fixture(t)
	file(t, "tree/x\xff", "unique")
	fake(t, `printf 'tree/x\377\0\n'`)
	paths := success(t, invocation(t, "unique", "tree"))["paths"].([]string)
	if len(paths) != 1 || paths[0] != "base64:dHJlZS94/w==" {
		t.Fatal(paths)
	}
}

func TestDedupe(t *testing.T) {
	fixture(t)
	fake(t, `if [ "$2" = "-B" ]; then printf '  [SRC] tree/b\n  ====> tree/a\n\n'; else `+matches+`; fi`)
	call := invocation(t, "dedupe", "tree")
	call.Flags["force"] = "true"
	if success(t, call)["duplicates"] != 1 {
		t.Fatal("expected one duplicate")
	}
	file(t, "tree/a\nb", "abc")
	fake(t, `printf 'tree/a\0tree/a\nb\0\n'`)
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "tree")
}

func TestDirectoryChecks(t *testing.T) {
	fixture(t)
	fake(t, "exit 1")
	if err := os.MkdirAll("tree/sub/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("tree/sub", "outside"); err != nil {
		t.Fatal(err)
	}
	invalid := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	for _, out := range []string{"tree/sub/deep/db", "outside/deep/db"} {
		providertest.Refuses(t, Provider, invocation(t, "index", "tree", out), invalid, "tree")
	}
	providertest.Refuses(t, Provider, invocation(t, "index", "tree/sub", "db"), invalid, "tree")
	if err := os.Chmod("tree/sub", 0); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod("tree/sub", 0o700) }()
	if os.Geteuid() != 0 {
		providertest.Refuses(t, Provider, invocation(t, "index", "tree/sub", "db"), invalid)
	}
}

func TestCleanBackupUmask(t *testing.T) {
	fixture(t)
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	line := "2," + strings.Repeat("0000000000000001,", 5)
	seed := "jdupes hashdb:2,0,1234\n" + line + "tree/gone\n"
	fresh := "jdupes hashdb:2,0,2345\n" + line + "tree/a\n" + line + "tree/b\n"
	file(t, "prior", seed)
	fake(t, "echo 'notice: hashdb is experimental.' >&2\nprintf '%s' '"+fresh+"' > \"$4\"")
	for _, verb := range []string{"clean", "backup"} {
		call := invocation(t, verb, "tree", "prior", verb)
		if success(t, call)["entries"] != 2 {
			t.Fatal(verb)
		}
		data, err := os.ReadFile(verb)
		if err != nil || string(data) != fresh || stat(t, verb).Mode().Perm() != 0o600 {
			t.Fatal(verb, err)
		}
	}
	data, err := os.ReadFile("backup.bak")
	if err != nil || string(data) != seed {
		t.Fatal("wrong backup")
	}
}

func TestByteNames(t *testing.T) {
	fixture(t)
	file(t, "tree/x\xff", "abc")
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		fake(t, `printf 'tree/a\0tree/b\0tree/x\377\0\n'`)
	}
	groups := success(t, invocation(t, "find", "tree"))["groups"].([][]string)
	if len(groups) != 1 || strings.Join(groups[0], ",") != "tree/a,tree/b,base64:dHJlZS94/w==" {
		t.Fatal(groups)
	}
}

func TestDuplicateAliases(t *testing.T) {
	fixture(t)
	if err := os.Link("tree/b", "tree/b2"); err != nil {
		t.Fatal(err)
	}
	file(t, "tree/c", "abc")
	file(t, "tree/u", "only")
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		fake(t, `case "$2" in
		-u) printf 'tree/b2\0tree/u\0\n' ;;
		-B) printf '  [SRC] tree/a\n  ====> tree/b\n  ====> tree/b2\n  ====> tree/c\n\n' ;;
		*) printf 'tree/a\0tree/b\0tree/c\0\n' ;;
		esac`)
	}
	paths := success(t, invocation(t, "unique", "tree"))["paths"].([]string)
	if len(paths) != 1 || paths[0] != "tree/u" {
		t.Errorf("unexpected unique files: %v", paths)
	}
	call := invocation(t, "dedupe", "tree")
	call.Flags["force"] = "true"
	if got := success(t, call)["duplicates"]; got != 2 {
		t.Fatal(got)
	}
}

func TestHardlinkIntactPairs(t *testing.T) {
	fixture(t)
	for _, path := range []string{"tree/a", "tree/b"} {
		if err := os.Link(path, path+"2"); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		fake(t, matches)
	}
	a, b := stat(t, "tree/a"), stat(t, "tree/b")
	call := invocation(t, "hardlink", "tree")
	call.Flags["force"] = "true"
	for _, dry := range []string{"true", "false"} {
		call.Flags["dry-run"] = dry
		got := handle(t.Context(), call)
		if registry(t).Decide(got).Lead != contract.UsageInvalid || !strings.Contains(got.Errors[0].Hint, "links") {
			t.Errorf("dry=%s: %v", dry, got)
		}
		for path, info := range map[string]os.FileInfo{"tree/a": a, "tree/a2": a, "tree/b": b, "tree/b2": b} {
			if !os.SameFile(info, stat(t, path)) {
				t.Fatalf("%s moved", path)
			}
		}
	}
}

func TestRepeatedFolder(t *testing.T) {
	fixture(t)
	if err := os.Symlink("tree", "alias"); err != nil {
		t.Fatal(err)
	}
	fake(t, `test "$#" = 6 && test "$6" = tree || exit 1
 echo 'notice: hashdb is experimental.' >&2
 printf 'jdupes hashdb:2,0,1234\n' > "$4"
 for f in a b; do printf '2,0000000000000001,0000000000000001,0000000000000001,0000000000000003,0000000000000001,tree/%s\n' "$f" >> "$4"; done`)
	call := invocation(t, "index", "tree", "db")
	call.Lists = map[string][]string{"also": {"tree", "./tree", "alias"}}
	call.Flags["dry-run"] = "true"
	success(t, call)
	delete(call.Flags, "dry-run")
	success(t, call)
}

func TestFilterAdvice(t *testing.T) {
	fixture(t)
	fake(t, "exit 1")
	for flag, value := range map[string]string{"min-size": "0", "extension": ".txt"} {
		call := invocation(t, "hardlink", "tree")
		call.Flags[flag] = value
		out := handle(t.Context(), call)
		if registry(t).Decide(out).Lead != contract.UsageInvalid || !strings.Contains(out.Errors[0].Hint, "--"+flag) {
			t.Fatal(out)
		}
	}
}
