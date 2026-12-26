package chromaprint

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

type flags = map[string]string

// text makes a compressed fingerprint of 140 items, which is what 20 seconds of audio give.
func text(algorithm int) string {
	return base64.RawURLEncoding.EncodeToString([]byte{byte(algorithm - 1), 0, 0, 140, 1, 2})
}

// fake installs an fpcalc that answers for 20 seconds of audio. The script runs before each answer.
func fake(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	body := fmt.Sprintf(`#!/bin/sh
if [ "$1" = -version ]; then echo "fpcalc version 1.6.2 (FFmpeg)"; exit 0; fi
all="$*"; for in; do :; done
echo "$all" >> '%s'
[ -f "$in" ] || exit 9
%s
print='"%s"'
case "$all" in *"-algorithm 5"*) print='"%s"';; esac
case "$all" in *-signed*) print='[-5,7]';; *-raw*) print='[4294967295,7]';; esac
at=0.00; next=15.00
case "$all" in *-ts*) at=$(/bin/date +%%s).00; next=$at;; esac
case "$all" in
*-chunk*) echo "{\"timestamp\": $at, \"duration\": 15.00, \"fingerprint\": $print}"; echo "{\"timestamp\": $next, \"duration\": 5.00, \"fingerprint\": $print}";;
*) echo "{\"duration\": 20.00, \"fingerprint\": $print}";;
esac
`, log, script, text(2), text(5))
	if err := os.WriteFile(filepath.Join(bin, "fpcalc"), []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return log
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, verb string, f flags, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "chromaprint " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

// run gives the same verdict in both modes, or fails.
func run(t *testing.T, c provider.Call) (contract.Outcome, contract.Verdict, string) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	v := registry(t).Decide(out)
	var stdout bytes.Buffer
	c.JSON, c.Stdout = false, &stdout
	if human := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c)); human != v {
		t.Errorf("the modes differ: %+v %+v", v, human)
	}
	return out, v, stdout.String()
}

func refusal(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

var failed = contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
