package imsg

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, script string) provider.Call {
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, dir+"/sqlite3", "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 3.55.0; else echo ok; echo 8; fi\n")
	write(t, dir+"/imsg", `#!/bin/sh
if [ "$1" = --version ]; then echo 0.22.3; exit; fi
`+script+"\n")
	t.Setenv("PATH", dir)
	path := t.TempDir() + "/-chat.db"
	write(t, path, "snapshot")
	return provider.Call{Path: "imsg database-check", Flags: map[string]string{"db": path}, Printer: b.Printer("en")}
}

func TestRefusals(t *testing.T) {
	for _, code := range []contract.Code{"IMSG_MISSING", "IMSG_ACCESS", "IMSG_FILE", "IMSG_EMPTY", "IMSG_SIDECAR", "IMSG_CHAT_ID", "IMSG_QUERY", "IMSG_UNKNOWN_CHAT", "IMSG_SCHEMA", "IMSG_CORRUPT", contract.Runtime, contract.PrereqMissing} {
		t.Run(string(code), func(t *testing.T) {
			call := setup(t, `if [ "$1" = database-check ]; then echo '{"ok":true}'; exit; fi
echo 'Chat not found: 99' >&2; exit 1`)
			path := call.Flags["db"]
			dir := filepath.Dir(path)
			want := contract.Verdict{Lead: code, Exit: 2}
			switch code {
			case "IMSG_MISSING":
				call.Flags["db"] = dir + "/missing/../-chat.db"
			case "IMSG_ACCESS":
				dir = t.TempDir()
				if os.Geteuid() == 0 {
					write(t, os.Getenv("PATH")+"/sqlite3", `#!/bin/sh
if [ "$1" = --version ]; then echo 3.55.0; else echo "Error: unable to open database" >&2; exit 1;fi
`)
				}
				if err := os.Chmod(path, 0); err != nil {
					t.Fatal(err)
				}
			case "IMSG_FILE":
				call.Flags["db"] = dir
			case "IMSG_EMPTY":
				write(t, path, "")
			case "IMSG_SIDECAR":
				write(t, path+"-wal", "pending")
			case "IMSG_CHAT_ID":
				call.Path = "imsg group"
				call.Flags["chat-id"] = "0"
			case "IMSG_QUERY":
				call.Path = "imsg search"
				call.Flags["query"] = "  "
			case "IMSG_UNKNOWN_CHAT":
				call.Path = "imsg history"
				call.Flags["chat-id"] = "99"
			case "IMSG_SCHEMA":
				call = setup(t, "[ -n \"$1\" ] && echo 'Database schema is unreadable or does not match Messages' >&2; exit 1")
			case "IMSG_CORRUPT":
				write(t, os.Getenv("PATH")+"/sqlite3", "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 3.55.0; else echo broken; fi\n")
			case contract.Runtime:
				call = setup(t, "echo unexpected >&2; exit 1")
				want.Exit = 1
			case contract.PrereqMissing:
				t.Setenv("PATH", "")
				want.Exit = 78
			}
			if code == "IMSG_SCHEMA" || code == contract.Runtime {
				dir = filepath.Dir(call.Flags["db"])
			}
			providertest.Refuses(t, Provider, call, want, dir)
		})
	}
}

func TestRead(t *testing.T) {
	call := setup(t, `case "$1" in
database-check) echo '{"ok":true}' ;;
search) [ "$5" = "--query=meet at noon" ] || exit 1
echo '{"id":2,"chat_id":4,"sender":"ana","text":"Meet at noon","is_from_me":false,"created_at":"2025-10-20T12:00:00Z"}' ;;
esac`)
	call.Path = "imsg search"
	call.Flags["query"] = "meet at noon"
	var buf bytes.Buffer
	call.Stdout = &buf
	out := read(t.Context(), call)
	if !strings.Contains(buf.String(), "Meet at noon") || out.Data.(fields)["count"] != 1 {
		t.Fatalf("%v %v", out, buf.String())
	}
}

func TestCancel(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sig  syscall.Signal
		want contract.Verdict
	}{{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: 130}}, {syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: 143}}} {
		marker := t.TempDir() + "/started"
		call := setup(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.sig, Want: tc.want, Paths: []string{call.Flags["db"]}}, func(ctx context.Context) contract.Outcome { return read(ctx, call) })
	}
}

func TestPrivateReads(t *testing.T) {
	for _, job := range []string{"chats", "history", "search"} {
		t.Run(job, func(t *testing.T) {
			call := setup(t, `
[ "$2" = --db ] && [ "${3##*/}" = chat.db ] && [ -f "$3" ] || exit 1
[ ! -e "$3-shm" ] || exit 1
case "$1" in
database-check) echo '{"ok":true}' ;;
group) echo '{"id":1,"name":"Birds","identifier":"birds","participants":[],"is_group":true}' ;;
chats) [ "$5 $6 $7" = "--no-contacts --limit 2147483647" ] || exit 1 ;;
history) [ "$7 $8 $9" = "--no-contacts --limit 2147483647" ] || exit 1 ;;
search) [ "$6 $7" = "--limit 2147483647" ] || exit 1 ;;
*) exit 1 ;;
esac`)
			src := call.Flags["db"]
			write(t, src+"-shm", "original")
			write(t, src, walBase)
			write(t, src+"-wal", testWAL(t, false))
			write(t, os.Getenv("PATH")+"/sqlite3", `#!/bin/sh
if [ "$1" = --version ]; then echo 3.55.0; exit; fi
if [ "$2" = -safe ]; then
  [ -f "$5-wal" ] && [ "${5##*/}" = chat.db ] || exit 1
  echo '0|0|0'
  echo delete
else
  [ "${6##*/}" = chat.db ] || exit 1
  echo ok; echo 20
fi
`)
			call.Path = "imsg " + job
			call.Flags["query"] = "bird"
			call.Flags["chat-id"] = "1"
			call.Stdout = &bytes.Buffer{}
			for range 2 {
				out := read(t.Context(), call)
				data, ok := out.Data.(fields)
				if !ok || data["count"] != 0 {
					t.Fatalf("read: %v", out)
				}
			}
		})
	}
}

func TestMissingSQLite(t *testing.T) {
	call := setup(t, "exit 1")
	if err := os.Remove(filepath.Join(os.Getenv("PATH"), "sqlite3")); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}
	providertest.Refuses(t, Provider, call, want, filepath.Dir(call.Flags["db"]))
}
