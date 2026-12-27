package bun

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	emptyProject = `{"name":"app"}`
	original     = `{"name":"app","dependencies":{"dep":"file:./old.tgz"}}`
)

func writeArchive(t *testing.T, path, filename, body string) string {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	if tw.WriteHeader(&tar.Header{Name: filename, Size: int64(len(body)), Mode: 0o600}) != nil {
		t.Fatal("tar header")
	}
	if _, err := tw.Write([]byte(body)); err != nil || tw.Close() != nil || gz.Close() != nil {
		t.Fatal("tar contents")
	}
	put(t, path, b.String())
	sum := sha512.Sum512(b.Bytes())
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

func guard(op string) func(*testing.T, []byte) providertest.FileCase {
	return func(t *testing.T, b []byte) providertest.FileCase {
		src := t.TempDir()
		t.Setenv("NCLY_BUN_PARENT", "private")
		dst := filepath.Join(t.TempDir(), "out")
		put(t, src+"/package.json", string(b))
		old := `{"name":"dep","version":"1.0.0"}`
		next := `{"name":"dep","version":"2.0.0"}`
		digest := writeArchive(t, src+"/old.tgz", "package/package.json", old)
		replacement := writeArchive(t, src+"/new.tgz", "package/package.json", next)
		args := []string{src}
		ref := "file:./old.tgz"
		switch op {
		case "remove":
			args = append(args, "dep")
		case "update":
			args = append(args, "dep", "new.tgz")
			ref = "file:./new.tgz"
			old = next
			digest = replacement
		case "add":
			args = append(args, "new.tgz")
			ref = "./new.tgz"
			old = next
			digest = replacement
		}
		script := `set -eu
case " $* " in *" --ignore-scripts "*) ;; *) exit 1;; esac
while [ "$1" != --cwd ]; do shift; done
cd "$2"
test -z "${NCLY_BUN_PARENT:-}"
test "$HOME" = "${2%/app}/home"
test "$TMPDIR" = "${2%/app}/tmp"
test "$BUN_INSTALL_CACHE_DIR" = "${2%/app}/cache"
`
		if op == "remove" {
			script += "echo '" + emptyProject + "' > package.json"
		} else {
			script += fmt.Sprintf(`/bin/mkdir -p node_modules/dep
echo '%s' > node_modules/dep/package.json
echo '{"name":"app","dependencies":{"dep":"%s"}}' > package.json
echo '{"lockfileVersion":2,"configVersion":1,"workspaces":{"":{"name":"app","dependencies":{"dep":"%s"}}},"packages":{"dep":["dep@%s",{},"%s"]}}' > bun.lock
`, old, ref, ref, strings.TrimPrefix(ref, "file:"), digest)
		}
		fake(t, script)
		return providertest.FileCase{Call: call(t, op, append(args, dst)...), Protected: []string{src, filepath.Dir(dst)}, Refusal: contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}}
	}
}

func TestLocalRefusals(t *testing.T) {
	for _, test := range []string{"registry", "remote", "transitive", "escape", "link", "archive", "tar-path", "lock", "occupied", "nested", "missing"} {
		t.Run(test, func(t *testing.T) {
			c := guard("install")(t, []byte(original)).Call
			src := c.Args[0]
			want := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
			switch test {
			case "registry", "remote", "escape":
				ref := map[string]string{"registry": "latest", "remote": "https://example.com/a.tgz", "escape": "file:../old.tgz"}[test]
				put(t, src+"/package.json", strings.Replace(original, "file:./old.tgz", ref, 1))
			case "transitive":
				writeArchive(t, src+"/old.tgz", "package/package.json", `{"name":"dep","version":"1.0.0","dependencies":{"other":"latest"}}`)
			case "link":
				if err := os.Symlink("package.json", src+"/link"); err != nil {
					t.Fatal(err)
				}
			case "archive":
				put(t, src+"/old.tgz", "bad")
			case "tar-path":
				writeArchive(t, src+"/old.tgz", "package/../package.json", original)
			case "lock":
				put(t, src+"/bun.lock", "{}")
			case "nested":
				c.Args[1] = src + "/out"
			case "occupied":
				put(t, c.Args[1], "keep")
				want = contract.Verdict{Lead: "BUN_OUTPUT_EXISTS", Exit: 2}
			case "missing":
				t.Setenv("PATH", t.TempDir())
				want = contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}
			}
			providertest.Refuses(t, Provider, c, want, src, c.Args[1])
		})
	}
}

func TestLocalCancel(t *testing.T) {
	c := guard("install")(t, []byte(original)).Call
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: syscall.SIGTERM, Want: contract.Verdict{Lead: contract.Terminated, Exit: 143}, Paths: c.Args}, func(ctx context.Context) contract.Outcome { return local("install")(ctx, c) })
}

func TestLocalRace(t *testing.T) {
	for _, op := range []string{"install", "add", "remove", "update"} {
		b := original
		if op == "add" {
			b = emptyProject
		}
		c := guard(op)(t, []byte(b)).Call
		dst := c.Args[len(c.Args)-1]
		path := filepath.Join(os.Getenv("PATH"), "bun")
		script, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		put(t, path, string(script)+"\n/bin/mkdir '"+dst+"'\n")
		v := registry(t).Decide(local(op)(t.Context(), c))
		entries, err := os.ReadDir(dst)
		if v.Lead != "BUN_OUTPUT_EXISTS" || err != nil || len(entries) != 0 {
			t.Fatal(op, v, err, entries)
		}
	}
}

func TestRejectIncompleteProject(t *testing.T) {
	for _, damage := range []string{
		"echo '{}' > bun.lock",
		"echo '{\"name\":\"dep\",\"version\":\"1.0.0\"}' > node_modules/dep/package.json",
		"echo '{}' > package.json",
		"/bin/ln -s package.json linked",
	} {
		t.Run(damage, func(t *testing.T) {
			c := guard("update")(t, []byte(original)).Call
			path := filepath.Join(os.Getenv("PATH"), "bun")
			script, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			put(t, path, string(script)+"\n"+damage+"\n")
			v := registry(t).Decide(local("update")(t.Context(), c))
			if _, err := os.Lstat(c.Args[len(c.Args)-1]); v.Lead != contract.Runtime || !os.IsNotExist(err) {
				t.Fatal(v, err)
			}
		})
	}
}
