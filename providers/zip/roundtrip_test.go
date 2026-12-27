package zip

import (
	"encoding/base64"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestUTF8RoundTrip(t *testing.T) {
	t.Run("offline", testReadUTF8Names)
	if os.Getenv("NCLY_DISTILL_LIVE") == "1" {
		t.Run("live", testLiveUTF8RoundTrip)
	}
}

// Live assertions need accented fixture paths and the output of a prior
// command, neither of which the isolated live.json cases can supply.
func testLiveUTF8RoundTrip(t *testing.T) {
	target := os.Getenv("NCLY_TEST_TARGET")
	if !filepath.IsAbs(target) {
		t.Fatal("set an absolute NCLY_TEST_TARGET")
	}
	t.Setenv("TMPDIR", target)
	path := os.Getenv("PATH")
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ op, name string }{
		{"change", "café.txt"}, {"change", "étoile.txt"}, {"remove", "café.txt"},
	} {
		t.Run(tc.op+"/"+tc.name, func(t *testing.T) {
			c := setup(t, "exit 1")
			t.Setenv("PATH", path)
			want := map[string]string{"café.txt": "old", "b.txt": "keep\x00"}
			if err := os.WriteFile("in.zip", memberArchive(t, want, false), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.op == "change" {
				want[tc.name] = "new\x00"
				if err := os.WriteFile(tc.name, []byte(want[tc.name]), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				delete(want, tc.name)
			}
			run := func(op string, args ...string) fields {
				t.Helper()
				c.Path, c.Args = "zip "+op, args
				out := handle(t.Context(), c)
				if v := m.Registry().Decide(out); v.Exit != 0 {
					t.Fatalf("%s: %v", op, v)
				}
				return out.Data.(fields)
			}
			run(tc.op, "in.zip", "out.zip", tc.name)
			checkMembers(t, maps.Clone(want))
			if run("list", "out.zip")["count"] != len(want) {
				t.Fatal("wrong member count")
			}
			run("extract", "out.zip", "out")
			for name, data := range want {
				if run("entry", "out.zip", name)["base64"] != base64.StdEncoding.EncodeToString([]byte(data)) {
					t.Fatal(name)
				}
				if b, err := os.ReadFile(filepath.Join("out", name)); err != nil || string(b) != data {
					t.Fatalf("extract %q: %v", name, err)
				}
			}
		})
	}
}

func testReadUTF8Names(t *testing.T) {
	c := setup(t, `[ "$2" = -UU ] || exit 10
case "$1" in
-Z1) echo café.txt ;;
-p) printf content ;;
-n) printf content > "$6/café.txt" ;;
*) exit 11 ;;
esac`)
	if err := os.WriteFile("in.zip", memberArchive(t, map[string]string{"café.txt": "content"}, false), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for op, args := range map[string][]string{"list": {"in.zip"}, "entry": {"in.zip", "café.txt"}, "extract": {"in.zip", "out"}} {
		c.Path, c.Args = "zip "+op, args
		if v := m.Registry().Decide(handle(t.Context(), c)); v.Exit != 0 {
			t.Errorf("%s: %v", op, v)
		}
	}
}
