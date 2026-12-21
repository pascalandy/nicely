package handbrake

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestMain(m *testing.M) {
	if os.Getenv("HANDBRAKE_TEST_PROVIDER") == "1" {
		os.Args = append([]string{"ncly-handbrake"}, os.Args[1:]...)
		provider.Main(Provider)
		return
	}
	os.Exit(m.Run())
}

func runProviderWithFake(t *testing.T, script string, args ...string) ([]byte, []byte, int) {
	t.Helper()
	bin := t.TempDir()
	header := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 'HandBrake 20260607133641-test'; exit 0; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "HandBrakeCLI"), []byte(header+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fullArgs := append(args, "--json")
	cmd := exec.CommandContext(t.Context(), exe, fullArgs...)
	cmd.Env = append(os.Environ(), "HANDBRAKE_TEST_PROVIDER=1", "NCLY_NO_INPUT=1", "NCLY_JSON=1", "PATH="+bin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, runErr := cmd.Output()
	exit := 0
	if runErr != nil {
		var exited *exec.ExitError
		if !errors.As(runErr, &exited) {
			t.Fatalf("run provider %v: %v", fullArgs, runErr)
		}
		exit = exited.ExitCode()
	}
	return stdout, stderr.Bytes(), exit
}

func assertFakeFailure(t *testing.T, script, wantCode string, wantExit int, args ...string) {
	t.Helper()
	stdout, stderr, exit := runProviderWithFake(t, script, args...)
	if exit != wantExit || len(stdout) != 0 {
		t.Fatalf("args %v exited %d (stdout=%q stderr=%q), want exit %d with empty stdout", args, exit, stdout, stderr, wantExit)
	}
	lines := bytes.Split(bytes.TrimSpace(stderr), []byte("\n"))
	var env struct {
		OK     bool `json:"ok"`
		Errors []struct {
			Code string `json:"code"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(lines[len(lines)-1], &env); err != nil {
		t.Fatalf("decode stderr JSON: %v: %s", err, stderr)
	}
	if env.OK || len(env.Errors) != 1 || env.Errors[0].Code != wantCode {
		t.Fatalf("args %v returned %s, want single error %s", args, stderr, wantCode)
	}
}

func TestFakeBinaryFailureVerdicts(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out := filepath.Join(dir, "out.mkv")
	presetOut := filepath.Join(dir, "preset.json")
	if err := os.WriteFile(in, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		script   string
		args     []string
		wantCode string
		wantExit int
	}{
		{
			name:     "incomplete scan JSON",
			script:   `printf 'Version: {}\nJSON Title Set: {"TitleList":[{}]}\n'`,
			args:     []string{"scan", in},
			wantCode: "RUNTIME",
			wantExit: 1,
		},
		{
			name:     "scan missing nested fields",
			script:   `printf 'Version: {"Version":{"Major":1,"Minor":11,"Point":2}}\nJSON Title Set: {"TitleList":[{"Index":1,"Path":"/a.mkv","Container":"mkv","VideoCodec":"h264","Geometry":{"Width":320,"Height":240},"AudioList":[{}]}]}\n'`,
			args:     []string{"scan", in},
			wantCode: "RUNTIME",
			wantExit: 1,
		},
		{
			name:     "drifted preset list",
			script:   `printf 'changed output\n' >&2`,
			args:     []string{"preset", "list"},
			wantCode: "RUNTIME",
			wantExit: 1,
		},
		{
			name:     "incomplete preset export JSON",
			script:   `printf '{"PresetList":[{}]}\n'`,
			args:     []string{"preset", "export", "Custom"},
			wantCode: "RUNTIME",
			wantExit: 1,
		},
		{
			name: "wrong preset name",
			script: `while [ "$1" != "--preset-export-file" ]; do shift; done
printf '{"VersionMajor":1,"VersionMinor":0,"VersionMicro":0,"PresetList":[{"PresetName":"Other"}]}' >"$2"`,
			args:     []string{"preset", "write", "Custom", presetOut},
			wantCode: "RUNTIME",
			wantExit: 1,
		},
		{
			name:     "silent preset write no-op",
			script:   `exit 0`,
			args:     []string{"preset", "write", "Custom", presetOut},
			wantCode: "RUNTIME",
			wantExit: 1,
		},
		{
			name:     "drifted encoder list",
			script:   `printf 'unexpected header\n' >&2`,
			args:     []string{"encoder", "presets", "x264"},
			wantCode: "RUNTIME",
			wantExit: 1,
		},
		{
			name:     "unmapped non-zero exit",
			script:   `printf 'crash\n' >&2; exit 9`,
			args:     []string{"preset", "list"},
			wantCode: "RUNTIME",
			wantExit: 1,
		},
		{
			name:     "exit-lies unknown option",
			script:   `printf 'unknown option (--bad)\n' >&2; exit 0`,
			args:     []string{"preset", "list"},
			wantCode: "USAGE_INVALID",
			wantExit: 2,
		},
		{
			name:     "exit-lies incompatible muxer",
			script:   `printf 'ERROR: Incompatible video encoder (x264) for muxer (WebM)\nFailed to initialize job\n' >&2; exit 0`,
			args:     []string{"encode", in, out},
			wantCode: "HANDBRAKE_INCOMPATIBLE_OPTIONS",
			wantExit: 2,
		},
		{
			name:     "exit-lies preset import failure",
			script:   `printf 'Failed to load GUI presets file\n' >&2; exit 0`,
			args:     []string{"preset", "list"},
			wantCode: "HANDBRAKE_PRESET_IMPORT_FAILED",
			wantExit: 2,
		},
		{
			name:     "encode exit 0 without done",
			script:   `printf 'HandBrake has exited.\n' >&2; exit 0`,
			args:     []string{"encode", in, out},
			wantCode: "HANDBRAKE_ENCODE_FAILED",
			wantExit: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertFakeFailure(t, tc.script, tc.wantCode, tc.wantExit, tc.args...)
		})
	}
}

func TestConcurrentDestinationDeniedWithoutForce(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out := filepath.Join(dir, "race-out.mkv")
	if err := os.WriteFile(in, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Fake binary writes the staged output and creates the final destination mid-encode.
	script := `
staged=""
while [ $# -gt 0 ]; do
	if [ "$1" = "--output" ]; then
		staged="$2"
		shift 2
		continue
	fi
	shift
done
printf 'encoded-bytes' > "$staged"
printf 'concurrent-owner' > "` + out + `"
printf 'Encode done!\nHandBrake has exited.\n' >&2
`
	assertFakeFailure(t, script, "CONFIRMATION_REQUIRED", 2, "encode", in, out)
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "concurrent-owner" {
		t.Fatalf("destination was overwritten: got %q, want concurrent-owner", got)
	}
}

func TestQueueConflictsRejected(t *testing.T) {
	dir := t.TempDir()
	in1 := filepath.Join(dir, "in1.mkv")
	in2 := filepath.Join(dir, "in2.mkv")
	out1 := filepath.Join(dir, "out1.mkv")
	out2 := filepath.Join(dir, "out2.mkv")
	for _, p := range []string{in1, in2} {
		if err := os.WriteFile(p, []byte("sample"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dupQueue := filepath.Join(dir, "dup.json")
	dupBody := `[{"Job":{"Source":{"Path":"` + in1 + `"},"Destination":{"File":"` + out1 + `"}}},{"Job":{"Source":{"Path":"` + in2 + `"},"Destination":{"File":"` + out1 + `"}}}]`
	if err := os.WriteFile(dupQueue, []byte(dupBody), 0o600); err != nil {
		t.Fatal(err)
	}
	crossQueue := filepath.Join(dir, "cross.json")
	crossBody := `[{"Job":{"Source":{"Path":"` + in1 + `"},"Destination":{"File":"` + in2 + `"}}},{"Job":{"Source":{"Path":"` + in2 + `"},"Destination":{"File":"` + out2 + `"}}}]`
	if err := os.WriteFile(crossQueue, []byte(crossBody), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{dupQueue, crossQueue} {
		assertFakeFailure(t, `echo "HandBrake test"`, "USAGE_INVALID", 2, "queue", "run", q, "--dry-run")
	}
}

func TestForcedQueuePublishRollback(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "clip.mkv")
	out1 := filepath.Join(dir, "out1.mkv")
	out2 := filepath.Join(dir, "out2.mkv")
	if err := os.WriteFile(in, []byte("sample"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out1, []byte("original-destination"), 0o600); err != nil {
		t.Fatal(err)
	}
	qFile := filepath.Join(dir, "queue.json")
	body := `[{"Job":{"Source":{"Path":"` + in + `"},"Destination":{"File":"` + out1 + `"}}},{"Job":{"Source":{"Path":"` + in + `"},"Destination":{"File":"` + out2 + `"}}}]`
	if err := os.WriteFile(qFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// Fake binary writes both staged outputs, then creates a directory at out2 before exit.
	script := `
qpath=""
while [ $# -gt 0 ]; do
	if [ "$1" = "--queue-import-file" ]; then
		qpath="$2"
		shift 2
		continue
	fi
	shift
done
for f in $(/usr/bin/grep -oE '"File":"[^"]+"' "$qpath" | /usr/bin/sed 's/"File":"//;s/"$//'); do
	printf 'encoded-bytes' > "$f"
	printf 'Encode done!\n' >&2
done
/bin/mkdir -p "` + out2 + `"
printf 'HandBrake has exited.\n' >&2
`
	assertFakeFailure(t, script, "RUNTIME", 1, "queue", "run", qFile, "--force")
	got, err := os.ReadFile(out1)
	if err != nil || string(got) != "original-destination" {
		t.Fatalf("forced queue failure overwrote out1: got %q (%v), want original-destination", got, err)
	}
}

func TestPresetRejectsLinkedOutput(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "other.json")
	dest := filepath.Join(dir, "preset.json")
	doc := []byte(`{"VersionMajor":1,"VersionMinor":0,"VersionMicro":0,"PresetList":[{"PresetName":"Custom"}]}`)
	if err := os.WriteFile(other, doc, 0o600); err != nil {
		t.Fatal(err)
	}
	script := `while [ "$1" != "--preset-export-file" ]; do shift; done
/bin/rm -f "$2"
/bin/ln -s "` + other + `" "$2"`
	assertFakeFailure(t, script, "RUNTIME", 1, "preset", "write", "Custom", dest)
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected destination: %v", err)
	}
	if info, err := os.Stat(other); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("producer changed the linked file: %v %v", info, err)
	}
}
