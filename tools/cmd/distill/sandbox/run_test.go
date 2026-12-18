package sandbox

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAuthorBoundary(t *testing.T) {
	longTemp := filepath.Join(t.TempDir(), strings.Repeat("x", 90))
	if err := os.Mkdir(longTemp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", longTemp)
	src, pins := fixture(t)
	parent := longTemp
	_, probe := exec.CommandContext(t.Context(), "/usr/bin/bwrap", "--unshare-user", "--unshare-net", "--ro-bind", "/usr/lib", "/usr/lib", "--symlink", "usr/lib", "/lib64", "--ro-bind", "/usr/bin/true", "/true", "/true").CombinedOutput()
	if runtime.GOOS == "linux" && probe == nil {
		for _, tool := range []string{"just", "yq"} {
			path, err := exec.LookPath(tool)
			if err != nil {
				t.Fatal(err)
			}
			data := read(t, path)
			name := "bin/" + tool
			put(t, filepath.Join(src, name), data)
			if err := os.Chmod(filepath.Join(src, name), 0o700); err != nil {
				t.Fatal(err)
			}
			pins[name] = sha256.Sum256(data)
		}
	}
	create := func(tool string) *Trial {
		trial, err := Prepare(parent, src, tool, "Read", pins)
		if err != nil {
			t.Fatal(err)
		}
		return trial
	}
	curl, other := create("curl"), create("qpdf")
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("local")) })
	if _, err := other.Run(t.Context(), handler, "true"); err == nil {
		t.Fatal("other tool received a service")
	}
	t.Setenv("TRIAL_SENTINEL", "outside")
	canary := filepath.Join(parent, "install", "ncly")
	put(t, canary, []byte("original"))
	if runtime.GOOS != "linux" || probe != nil {
		if _, err := curl.Run(t.Context(), nil, "sh", "-c", "exit 0"); err == nil {
			t.Fatal("ran without isolation")
		}
		t.Log("isolation unavailable, author execution refused")
		return
	}
	if out, err := other.Run(t.Context(), nil, "sh", "-ec", `
for tool in git jq rg yq just qpdf; do "$tool" --version; done
go version
yq --version | grep mikefarah
`); err != nil {
		t.Fatalf("qpdf prerequisites: %v: %s", err, out)
	}
	host := httptest.NewServer(handler)
	defer host.Close()
	const script = `
set -eu
test -z "${TRIAL_SENTINEL-}"
test "$(cat request.txt)" != ""
go version
echo "package probe" >/tmp/probe.go
go tool compile -o /tmp/probe.o /tmp/probe.go
gzip -dc /usr/share/man/man1/curl.1.gz >/dev/null
test ! -e providers/qpdf
if command -v gh; then exit 10; fi
git fetch origin
test "$(git rev-list --count --all)" = 1
case "$(git ls-remote https://github.invalid/repo 2>&1)" in
  *"transport 'https' not allowed"*) ;;
  *) exit 11 ;;
esac
if git ls-remote "$2"; then exit 14; fi
curl --max-time 3 --unix-socket /service.sock http://localhost/
url=$1
shift 2
if curl --max-time 3 -s "$url"; then exit 12; fi
for target in "$@"; do
  if cat "$target" 2>/dev/null; then exit 13; fi
done
`
	out, err := curl.Run(t.Context(), handler, "sh", "-c", script, "probe", host.URL, other.Repo(), src+"/plan/qa.md", other.Repo()+"/request.txt", src+"/.git/config", canary)
	if err != nil || !strings.Contains(string(out), "local") {
		t.Fatalf("boundary probe: %v: %s", err, out)
	}
	info, err := os.Stat(curl.root)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("trial directory is not private: %v, %v", info, err)
	}
	if _, err := os.Lstat(filepath.Join(curl.root, "service.sock")); !os.IsNotExist(err) {
		t.Fatalf("service socket remains after run: %v", err)
	}
	// A run that ends before the server takes its listener still removes the socket.
	// The order is not forced: a cancelled context makes the run end first on the usual schedule.
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := curl.Run(stopped, handler, "true"); err == nil {
		t.Fatal("a cancelled run succeeded")
	}
	if _, err := os.Lstat(filepath.Join(curl.root, "service.sock")); !os.IsNotExist(err) {
		t.Fatalf("service socket remains after a cancelled run: %v", err)
	}
	if string(read(t, canary)) != "original" {
		t.Fatal("regular installation changed")
	}
}
