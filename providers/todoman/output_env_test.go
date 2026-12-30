package todoman

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestEnvScrubbing(t *testing.T) {
	stripped := []string{
		"TODOMAN_CONFIG", "TODOMAN_NEW_INTERACTIVE", "XDG_CONFIG_HOME",
		"XDG_CACHE_HOME", "XDG_DATA_HOME", "PYTHONPATH", "PYTHONHOME",
		"PYTHONSTARTUP", "PYTHONWARNINGS", "PYTHONUSERBASE", "EDITOR",
	}
	for _, k := range stripped {
		t.Setenv(k, "poison-"+k)
	}
	origHome := t.TempDir()
	t.Setenv("HOME", origHome)
	dump := t.TempDir() + "/env.txt"
	script := `if [ "$6" = list ]; then
 printf 'LC_ALL=%s\nTZ=%s\nHOME=%s\nPYTHONNOUSERSITE=%s\nPYTHONDONTWRITEBYTECODE=%s\n' \
  "${LC_ALL-__UNSET__}" "${TZ-__UNSET__}" "${HOME-__UNSET__}" \
  "${PYTHONNOUSERSITE-__UNSET__}" "${PYTHONDONTWRITEBYTECODE-__UNSET__}" > '` + dump + `'
 for v in TODOMAN_CONFIG TODOMAN_NEW_INTERACTIVE XDG_CONFIG_HOME XDG_CACHE_HOME XDG_DATA_HOME PYTHONPATH PYTHONHOME PYTHONSTARTUP PYTHONWARNINGS PYTHONUSERBASE EDITOR; do
  eval "val=\${$v-__UNSET__}"
  printf '%s=%s\n' "$v" "$val" >> '` + dump + `'
 done
 echo '[{"id":1,"list":"A","summary":"Tea","location":"","completed":false,"recurring":false,"priority":0}]'
elif [ "$6" = path ]; then
 echo "${2%/*}/lists/A/a.ics"
fi`
	c := fixture(t, script, "")
	c.Path = "todoman list"
	c.Args = c.Args[:1]
	if out := handle(t.Context(), c, "list"); len(out.Errors) != 0 {
		t.Fatal(out)
	}
	raw, err := os.ReadFile(dump)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		k, v, _ := strings.Cut(line, "=")
		got[k] = v
	}
	for _, k := range stripped {
		if got[k] != "__UNSET__" {
			t.Errorf("%s leaked: %q", k, got[k])
		}
	}
	for k, want := range map[string]string{
		"LC_ALL": "C", "TZ": "UTC", "PYTHONNOUSERSITE": "1", "PYTHONDONTWRITEBYTECODE": "1",
	} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
	if got["HOME"] == origHome || !strings.Contains(got["HOME"], "todoman-") {
		t.Errorf("HOME not isolated: %q", got["HOME"])
	}
}

func TestOutputStreams(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "todoman")
	if err != nil {
		t.Fatal(err)
	}
	checkJSON := func(op string, args []string, flags map[string]string, want *contract.Verdict) {
		t.Helper()
		var buf bytes.Buffer
		c := fixture(t, doneScript, "")
		c.Path = "todoman " + op
		if args != nil {
			c.Args = args
		} else if op == "list" {
			c.Args = c.Args[:1]
		}
		c.Flags = flags
		c.JSON = true
		c.Stdout = &buf
		out := handle(t.Context(), c, op)
		if want == nil {
			if len(out.Errors) != 0 {
				t.Fatalf("%s unexpected error: %+v", op, out)
			}
		} else if v := m.Registry().Decide(out); v != *want {
			t.Fatalf("%s verdict = %+v, want %+v", op, v, *want)
		}
		if buf.Len() != 0 {
			t.Fatalf("%s wrote to stdout in JSON mode: %q", op, buf.String())
		}
	}
	checkJSON("list", nil, nil, nil)
	checkJSON("done", nil, map[string]string{"dry-run": "true"}, nil)
	checkJSON("done", nil, nil, nil)
	cBad := fixture(t, doneScript, "")
	occupied := contract.Verdict{Lead: "TODOMAN_OCCUPIED", Exit: 2}
	checkJSON("done", []string{cBad.Args[0], cBad.Args[0], "A/a.ics"}, nil, &occupied)

	for _, tc := range []struct {
		name, op, want string
		flags          map[string]string
	}{
		{"read", "list", "Entries: 1", nil},
		{"dry-run", "done", "Publish the checked calendar", map[string]string{"dry-run": "true"}},
		{"write", "done", "Saved the calendar", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			c := fixture(t, doneScript, "")
			c.Path = "todoman " + tc.op
			if tc.op == "list" {
				c.Args = c.Args[:1]
			}
			c.Flags = tc.flags
			c.JSON = false
			c.Stdout = &buf
			if out := handle(t.Context(), c, tc.op); len(out.Errors) != 0 {
				t.Fatal(out)
			}
			text := buf.String()
			if text == "" || strings.HasPrefix(strings.TrimSpace(text), "{") || !strings.Contains(text, tc.want) {
				t.Fatalf("unexpected non-JSON stdout: %q", text)
			}
		})
	}
}

func TestRemovalOccupiedOrder(t *testing.T) {
	for _, op := range []string{"delete", "flush"} {
		t.Run(op, func(t *testing.T) {
			c := fixture(t, "exit 1", "STATUS:COMPLETED\n")
			kept := filepath.Dir(c.Args[0]) + "/kept"
			if err := os.MkdirAll(kept+"/A", 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(kept+"/A/a.ics", []byte("kept-content"), 0o600); err != nil {
				t.Fatal(err)
			}
			c.Path = "todoman " + op
			c.Args[1] = kept
			if op == "flush" {
				c.Args = c.Args[:2]
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, c.Args[0], kept)
			c.Flags = map[string]string{"force": "true"}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "TODOMAN_OCCUPIED", Exit: 2}, c.Args[0], kept)
		})
	}
}
