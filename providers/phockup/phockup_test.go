package phockup

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/phockup/client"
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

func setup(t *testing.T, script string) (provider.Call, contract.Registry, string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	bin := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir("-in", 0o700); err != nil {
		t.Fatal(err)
	}
	write("-in/a", "alpha")
	write(filepath.Join(bin, "perl"), "#!/bin/sh\necho 5.44.0\n")
	write(filepath.Join(bin, "exiftool"), exif)
	write(filepath.Join(bin, "phockup"), probe+script)
	t.Setenv("PATH", bin)
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "phockup copy", Args: []string{"-in", "out"}, Flags: map[string]string{}, Printer: bundle.Printer("en"), JSON: true, Mode: contract.NonInteractive}, m.Registry(), dir
}

const exif = `#!/bin/sh
if [ "$1" = -ver ]; then echo 13.68; exit; fi
printf '[{"SourceFile":"%s","MIMEType":"video/mp4"}]' "$6"
`

const probe = `#!/bin/sh
if [ "$1" = --version ]; then echo v1.13.0; exit; fi
`

const plan = `
if [ "$3" = --dry-run ]; then
 echo "time - [INFO] - $1/a => $2/2024/a" >&2
 echo "time - [INFO] - Processed 1 files in 0.10 seconds." >&2
 echo "time - [INFO] - Would have copied 1 files." >&2
 exit
fi
/bin/mkdir -p "$2/2024" "$2/2023/01/02"
echo "time - [INFO] - Copied 1 files." >&2
`

func TestRefusals(t *testing.T) {
	call, _, dir := setup(t, plan)
	for _, args := range [][]string{{"-in", "out/../new"}, {"-in", "-in/out"}, {"missing/../-in", "out"}, {"-in", "-in"}} {
		call.Args = args
		code := contract.UsageInvalid
		if args[1] == "-in" {
			code = client.Occupied
		}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: code, Exit: contract.ExitUsage}, dir)
	}
	call.Args = []string{"-in", "out"}
	for _, flags := range []map[string]string{{"date": "../MM"}, {"from-date": "2024-02-30"}, {"from-date": "2025-01-01", "to-date": "2024-01-01"}} {
		call.Flags = flags
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
	call.Flags = nil
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestFaults(t *testing.T) {
	for _, script := range []string{"exit 3", "echo drift >&2"} {
		call, _, dir := setup(t, script)
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	}
}

func TestPublication(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		code         contract.Code
	}{
		{"success", `printf alpha > "$2/2024/a"`, ""},
		{"short", `printf al > "$2/2024/a"`, contract.Runtime},
		{"race", `printf alpha > "$2/2024/a"; printf keep > out`, client.Occupied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call, _, _ := setup(t, plan+tc.script)
			call.JSON = false
			var out bytes.Buffer
			call.Stdout = &out
			call.Flags["dry-run"] = "true"
			if r := handle(t.Context(), call); len(r.Errors) > 0 || !bytes.Contains(out.Bytes(), []byte("2024/a")) {
				t.Fatalf("%+v %s", r, out.String())
			}
			delete(call.Flags, "dry-run")
			r := handle(t.Context(), call)
			if tc.code == "" {
				if _, err := os.Stat("out/2023"); !os.IsNotExist(err) {
					t.Fatal("published filtered folder")
				}
				got, err := os.ReadFile("out/2024/a")
				if err != nil || string(got) != "alpha" || len(r.Errors) != 0 {
					t.Fatalf("%+v %v", r, err)
				}
			} else if len(r.Errors) != 1 || r.Errors[0].Code != tc.code {
				t.Fatalf("%+v", r)
			}
			if tc.name == "race" {
				if got, err := os.ReadFile("out"); err != nil || string(got) != "keep" {
					t.Fatal("competing output changed")
				}
			}
			if tc.name == "short" {
				if _, err := os.Stat("out"); !os.IsNotExist(err) {
					t.Fatal("published short copy")
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "marker")
		call, registry, dir := setup(t, `: > "$MARKER"; exec /bin/sleep 60`)
		t.Setenv("MARKER", marker)
		providertest.Cancels(t, registry, providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
	}
}

func TestPreparation(t *testing.T) {
	for _, tc := range []struct {
		name, metadata, script string
		code                   contract.Code
	}{
		{"binary", `printf '[{"SourceFile":"%s","Error":"File format error"}]' "$6"; exit 1`, plan, contract.UsageInvalid},
		{"stderr", `echo failed >&2; printf '[{"SourceFile":"%s","Error":"bad"}]' "$6"; exit 1`, plan, contract.Runtime},
		{"drift", "echo malformed; exit 1", plan, contract.Runtime},
		{"missing", "echo '[]'; exit 1", plan, contract.Runtime},
		{"unexplained", `printf '[{"SourceFile":"%s","MIMEType":"video/mp4"}]' "$6"; exit 1`, plan, contract.Runtime},
		{"collision", `printf '[{"SourceFile":"%s","MIMEType":"video/mp4"},{"SourceFile":"%s","MIMEType":"video/mp4"}]' "$6" "$7"`, `
echo "time - [INFO] - $1/a => $2/2024/a" >&2
echo "time - [INFO] - $1/b => $2/2024/a" >&2
echo "time - [INFO] - Processed 2 files in 0.10 seconds." >&2
echo "time - [INFO] - Would have copied 2 files." >&2`, "PHOCKUP_COLLISION"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call, _, dir := setup(t, tc.script)
			if tc.name == "collision" {
				if err := os.WriteFile("-in/b", []byte("beta"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			header := "#!/bin/sh\nif [ \"$1\" = -ver ]; then echo 13.68; exit; fi\n"
			if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "exiftool"), []byte(header+tc.metadata), 0o700); err != nil {
				t.Fatal(err)
			}
			want := contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}
			if tc.code == contract.Runtime {
				want.Exit = 1
			}
			providertest.Refuses(t, Provider, call, want, dir)
			call.Path = "phockup preview"
			if r := handle(t.Context(), call); len(r.Errors) != 1 || r.Errors[0].Code != tc.code {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestPrivateCopies(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, mode := range []fs.FileMode{0o644, 0o755} {
		call, _, _ := setup(t, plan+`/bin/cp -p "$1/a" "$2/2024/a"`)
		if err := os.Chmod("-in/a", mode); err != nil {
			t.Fatal(err)
		}
		if r := handle(t.Context(), call); len(r.Errors) != 0 {
			t.Fatal(r.Errors)
		}
		for path, want := range map[string]fs.FileMode{"-in/a": mode, "out/2024/a": 0o600} {
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != want {
				t.Fatalf("%s: %v %v, want %o", path, info, err, want)
			}
		}
	}
}
