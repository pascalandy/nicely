package atomicparsley

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
	"github.com/spf13/cobra"
)

func fixtures(t *testing.T) map[string][]byte {
	t.Helper()
	var plan struct{ Fixtures map[string][]byte }
	b, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &plan); err != nil {
		t.Fatal(err)
	}
	return plan.Fixtures
}

func TestPreflight(t *testing.T) {
	files := fixtures(t)
	long := strings.Repeat("界", 256)
	for _, tc := range []struct{ op, file, flag, value, reason string }{
		{"set", "fragment.mp4", "title", "Tune", "fragmented"},
		{"dump", "fragment.mp4", "", "", "fragmented"},
		{"set", "quick.mov", "artist", "A", "QuickTime"},
		{"set", "unknown.mp4", "title", "Song", "zzzz"},
		{"set", "3gp6.mp4", "title", "Tune", "set-3gp"},
		{"set-3gp", "M4A.mp4", "title", "Tune", "atomicparsley set "},
		{"set-id3", "no-id3.mp4", "frame", "TIT2=Tune", "ID32"},
		{"ipod", "small.mp4", "", "", "300"},
		{"set", "M4A.mp4", "title", long, "255"},
		{"set", "M4A.mp4", "sort-order", "artist=" + long, "255"},
		{"set", "M4A.mp4", "stik", "Bogus", "list stik"},
		{"set", "M4A.mp4", "bpm", "70000", "65535"},
		{"set", "M4A.mp4", "", "", "No edit"},
		{"delete", "M4A.mp4", "tag", "artist", "absent"},
		{"extract-file", "M4A.mp4", "name", "abcd", "No attachment"},
	} {
		t.Run(tc.op+"-"+tc.file+"-"+tc.flag, func(t *testing.T) {
			c := setup(t, "exit 9")
			t.Setenv("PATH", t.TempDir())
			if err := os.WriteFile(c.Args[0], files[tc.file], 0o600); err != nil {
				t.Fatal(err)
			}
			c.Path = "atomicparsley " + tc.op
			c.Flags = map[string]string{}
			if tc.flag != "" {
				c.Flags[tc.flag] = tc.value
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, filepath.Dir(c.Args[0]))
			got := handle(t.Context(), c)
			if len(got.Errors) != 1 || !strings.Contains(got.Errors[0].Message+got.Errors[0].Hint, tc.reason) {
				t.Fatal(got)
			}
		})
	}
}

func TestReadBrands(t *testing.T) {
	files := fixtures(t)
	for _, file := range []string{"quick.mov", "unknown.mp4", "fragment.mp4"} {
		c := setup(t, "echo 'Total size: 212'")
		c.Args = c.Args[:1]
		c.Path = "atomicparsley tree"
		c.Flags = nil
		if err := os.WriteFile(c.Args[0], files[file], 0o600); err != nil {
			t.Fatal(err)
		}
		got := handle(t.Context(), c)
		if file == "fragment.mp4" {
			if len(got.Errors) != 0 {
				t.Fatal(got)
			}
		} else if len(got.Errors) != 1 || got.Errors[0].Code != contract.UsageInvalid {
			t.Fatal(got)
		}
	}
}

func atomBytes(name string, b []byte) []byte {
	return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(b)+8)), name...), b...)
}

func movieWithChunk(offset uint64, wide bool) []byte {
	b := atomBytes("ftyp", []byte("isom\x00\x00\x00\x00"))
	b = append(b, atomBytes("mdat", []byte("unchanged audio"))...)
	table := binary.BigEndian.AppendUint32(make([]byte, 4), 1)
	name := "stco"
	if wide {
		name = "co64"
		table = binary.BigEndian.AppendUint64(table, offset)
	} else {
		table = binary.BigEndian.AppendUint32(table, uint32(offset))
	}
	track := atomBytes(name, table)
	for _, part := range []string{"stbl", "minf", "mdia", "trak"} {
		track = atomBytes(part, track)
	}
	return append(b, atomBytes("moov", append(atomBytes("mvhd", make([]byte, 100)), track...))...)
}

func TestChunkDriftAndWarnings(t *testing.T) {
	for _, offset := range []uint64{24, 25, 500} {
		c := setup(t, `echo "AP warning: example" >&2
 /bin/cp "$1.copy" "$5"`)
		c.Path = "atomicparsley compact"
		c.Flags = nil
		for name, data := range map[string][]byte{c.Args[0]: append(movieWithChunk(24, false), atomBytes("free", nil)...), c.Args[0] + ".copy": movieWithChunk(offset, offset != 25)} {
			if err := os.WriteFile(name, data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got := handle(t.Context(), c)
		if offset == 24 {
			if len(got.Errors) > 0 {
				t.Fatal(got)
			}
			b, err := json.Marshal(got.Data)
			if err != nil || !bytes.Contains(b, []byte(`"messages":["AP warning: example"]`)) {
				t.Fatal(string(b), err)
			}
		} else {
			if len(got.Errors) != 1 || got.Errors[0].Code != contract.Runtime {
				t.Fatal(got)
			}
			if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
				t.Fatal("published invalid offsets")
			}
		}
	}
}

func TestLongText(t *testing.T) {
	c := setup(t, "exit 9")
	long := strings.Repeat("長", 512)
	c.Flags = map[string]string{"dry-run": "true", "title": strings.Repeat("é", 255), "lyrics": long, "long-description": long, "store-description": long}
	got := handle(t.Context(), c)
	b, err := json.Marshal(got.Data)
	if err != nil || len(got.Errors) > 0 || !bytes.Contains(b, []byte(`"messages":[]`)) {
		t.Fatal(got, err)
	}
}

func TestDiagnostics(t *testing.T) {
	c := setup(t, "exit 1")
	good, err := os.ReadFile(c.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		data   []byte
		reason string
	}{{[]byte("text"), "not an MPEG-4"}, {good[:60], "damaged"}, {good, "identifies the input"}} {
		if err = os.WriteFile(c.Args[0], tc.data, 0o600); err != nil {
			t.Fatal(err)
		}
		if len(tc.data) == len(good) {
			c.Args[1] = c.Args[0]
		}
		for _, mode := range []string{"true", "false"} {
			c.Flags["dry-run"] = mode
			got := handle(t.Context(), c)
			if len(got.Errors) != 1 || got.Errors[0].Code != contract.UsageInvalid || !strings.Contains(got.Errors[0].Message, tc.reason) {
				t.Fatal(got)
			}
		}
	}
}

func TestFlagGuidance(t *testing.T) {
	b, err := locales.ReadFile("locales/en.toml")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"beats per minute", "iTunes account name", "Store content identifier", "list stik", "1 to 255", "four-digit recording year"} {
		if !bytes.Contains(b, []byte(s)) {
			t.Error(s)
		}
	}
}

func TestAdvisoryManifestValues(t *testing.T) {
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	runCLI := func(args ...string) error {
		c := setup(t, "exit 0")
		root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
		command.AddGlobalFlags(root, c.Printer)
		command.AddManifest(root, c.Printer, c.Printer, m, func(contract.Command) func(*cobra.Command, []string) error {
			return func(*cobra.Command, []string) error { return nil }
		})
		root.SetArgs(append([]string{"atomicparsley"}, args...))
		return root.Execute()
	}

	for _, okVal := range []string{"clean", "explicit", "remove"} {
		if err := runCLI("set", "in.mp4", "out.mp4", "--advisory", okVal); err != nil {
			t.Fatalf("advisory=%s failed: %v", okVal, err)
		}
	}
	err = runCLI("set", "in.mp4", "out.mp4", "--advisory", "mature")
	var fail *command.Failure
	if !errors.As(err, &fail) || len(fail.Outcome.Errors) != 1 {
		t.Fatalf("expected failure for invalid advisory, got %v", err)
	}
	got := fail.Outcome.Errors[0]
	if got.Code != contract.UsageInvalid || !strings.Contains(got.Message, "clean, explicit, remove") {
		t.Fatalf("got %+v, want allowed values", got)
	}
	if err := runCLI("set-3gp", "in.mp4", "out.mp4", "--role", " location"); err != nil {
		t.Fatalf("role alias should remain unrestricted: %v", err)
	}
}
