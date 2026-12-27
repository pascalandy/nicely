package sdcv

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/sdcv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func setup(t *testing.T, body string) (provider.Call, contract.Registry) {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if body != "" {
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Console version of Stardict, version 0.5.5'; exit; fi\n" + body + "\n"
		if err = os.WriteFile(bin+"/sdcv", []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	return provider.Call{Path: "sdcv lookup", Args: []string{t.TempDir(), "apple"}, Printer: b.Printer("en"), JSON: true}, m.Registry()
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		code         contract.Code
		exit         contract.ExitCode
	}{
		{"missing", "", contract.PrereqMissing, contract.ExitHuman},
		{"directory", "exit 9", client.InvalidDirectory, contract.ExitUsage},
		{"book", "echo 'Unknown dictionary: One' >&2; echo '[]'; exit 2", client.UnknownDictionary, contract.ExitUsage},
		{"unexpected", "exit 9", contract.Runtime, contract.ExitRuntime},
		{"cut", "echo '['", contract.Runtime, contract.ExitRuntime},
		{"missing-definition", `echo '[{"dict":"One","word":"apple"}]'`, contract.Runtime, contract.ExitRuntime},
		{"newline-book", `printf 'Unknown dictionary: One\n\n' >&2; exit 2`, client.UnknownDictionary, contract.ExitUsage},
		{"shape", "echo '[{}]'", contract.Runtime, contract.ExitRuntime},
		{"null", "echo null", contract.Runtime, contract.ExitRuntime},
		{"diagnostic", "echo broken >&2; echo '[]'", contract.Runtime, contract.ExitRuntime},
		{"empty-book", "exit 9", client.UnknownDictionary, contract.ExitUsage},
		{"space-book", "echo 'Unknown dictionary: One ' >&2; exit 2", client.UnknownDictionary, contract.ExitUsage},
		{"spaces", "echo 'Unknown dictionary:    ' >&2; exit 2", client.UnknownDictionary, contract.ExitUsage},
		{"fuzzy", "exit 9", contract.UsageInvalid, contract.ExitUsage},
		{"blank", "exit 9", contract.UsageInvalid, contract.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call, r := setup(t, tc.script)
			call.Flags = map[string]string{"dictionary": "One"}
			root := call.Args[0]
			switch tc.name {
			case "newline-book":
				call.Flags["dictionary"] = "One\n"
			case "empty-book":
				call.Flags["dictionary"] = ""
			case "space-book":
				call.Flags["dictionary"] = "One "
			case "spaces":
				call.Flags["dictionary"] = "   "
			case "fuzzy":
				call.Args[1] = "fuzzy:   "
			case "directory":
				call.Args[0] += "/missing/.."
			}
			if tc.name == "blank" {
				call.Args[1] = " "
			}
			for _, call.JSON = range []bool{false, true} {
				before := snapshot(t, root)
				if v := r.Decide(read(t.Context(), call)); v.Lead != tc.code || v.Exit != tc.exit {
					t.Fatalf("%+v", v)
				}
				if snapshot(t, root) != before {
					t.Fatal("source changed")
				}
			}
		})
	}
}

func TestRead(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, script, want string }{
		{"list", `[ "$LC_ALL" = C.UTF-8 ] && [ -z "$LANGUAGE" ] || exit 9
echo '[{"name":"Été","wordcount":"1"}]'`, `"Été" (1)`},
		{"lookup", `echo '[{"dict":"Audio","word":"été","definition":""}]'`, `"été" ["Audio"] ""`},
		{"list", "echo '[]'", "No dictionaries found"},
		{"list", `echo '[{"name":"One","wordcount":"1"}]'`, `"One" (1)`},
		{"lookup", `echo '[{"dict":"One","word":"apple","definition":"fruit"}]'`, `"apple" ["One"] "fruit"`},
		{"lookup", "echo '[]'; exit 2", "No matches found"},
	} {
		call, r := setup(t, tc.script)
		call.Path = "sdcv " + tc.path
		if tc.path == "list" {
			call.Args = call.Args[:1]
		}
		var buf bytes.Buffer
		call.Stdout = &buf
		for _, call.JSON = range []bool{true, false} {
			out := read(t.Context(), call)
			if r.Decide(out).Exit != 0 || out.Data == nil {
				t.Fatalf("%+v", out)
			}
			if call.JSON && buf.Len() != 0 {
				t.Fatal(buf.String())
			}
		}
		if strings.TrimSpace(buf.String()) != tc.want {
			t.Errorf("got %q", buf.String())
		}
	}
}

func TestCancel(t *testing.T) {
	for _, signal := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		marker := t.TempDir() + "/marker"
		call, r := setup(t, ": > '"+marker+"'\nexec /bin/sleep 15")
		want := contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}
		if signal == syscall.SIGTERM {
			want = contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}
		}
		providertest.Cancels(t, r, providertest.CancelCase{Signal: signal, Marker: marker, Want: want, Paths: call.Args[:1]}, func(ctx context.Context) contract.Outcome { return read(ctx, call) })
	}
}
