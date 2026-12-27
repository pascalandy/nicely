package whispercpp

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"os"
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

func setup(t *testing.T, script string) (provider.Call, string) {
	t.Helper()
	dir, bin := t.TempDir(), t.TempDir()
	for name, data := range map[string][]byte{"audio": []byte(recording), "model": modelFixture(51865)} {
		if err := os.WriteFile(dir+"/"+name, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if script != "" {
		tool := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'whisper.cpp version: 1.9.5-dev'; exit 0; fi\n" + script
		if err := os.WriteFile(bin+"/whisper-cli", []byte(tool), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	b, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "whispercpp text", Args: []string{dir + "/audio", dir + "/model", dir + "/out"}, Printer: b.Printer("en"), JSON: true}, dir
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		input, output string
		code          contract.Code
		exit          contract.ExitCode
	}{
		{"missing", "out", "WHISPERCPP_INPUT_INVALID", 2},
		{"audio", "audio", contract.UsageInvalid, 2},
		{"audio", "model", contract.UsageInvalid, 2},
		{"audio", "missing/../out", contract.UsageInvalid, 2},
		{"audio", "taken", "WHISPERCPP_OUTPUT_EXISTS", 2},
	} {
		c, dir := setup(t, "exit 42")
		if err := os.WriteFile(dir+"/taken", []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		c.Args[0], c.Args[2] = dir+"/"+tc.input, dir+"/"+tc.output
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
	}
	c, dir := setup(t, "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

const reply = `while [ "$1" != -of ] && [ "$#" -gt 0 ]; do shift; done
echo '{"model":{"multilingual":true},"params":{"translate":false},"result":{"language":"fr"},"transcription":[{"timestamps":{"from":"00:00:00,000","to":"00:00:01,000"},"offsets":{"from":0,"to":1000},"text":" Salut"}]}' > "$2.json"
`

func TestFailures(t *testing.T) {
	for _, tc := range []struct {
		script string
		code   contract.Code
		exit   contract.ExitCode
	}{
		{"echo 'error: failed to initialize whisper context' >&2; exit 3", "WHISPERCPP_INPUT_INVALID", 2},
		{"echo 'error: failed to read audio file' >&2; exit 11", "WHISPERCPP_INPUT_INVALID", 2},
		{"exit 42", contract.Runtime, 1},
		{"exit 0", contract.Runtime, 1},
		{reply + `echo Sal > "$2.txt"`, contract.Runtime, 1},
	} {
		c, dir := setup(t, tc.script)
		out := handle(t.Context(), c)
		m, err := contract.ParseManifest(manifest, "")
		if err != nil {
			t.Fatal(err)
		}
		if v := m.Registry().Decide(out); v.Lead != tc.code || v.Exit != tc.exit {
			t.Fatalf("%+v", v)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 2 {
			t.Fatal(files, err)
		}
	}
}

func TestWrite(t *testing.T) {
	c, _ := setup(t, reply+`echo Salut > "$2.txt"`)
	var stdout bytes.Buffer
	c.Stdout = &stdout
	c.JSON = false
	out := handle(t.Context(), c)
	b, err := os.ReadFile(c.Args[2])
	if err != nil || string(b) != "Salut\n" || stdout.Len() == 0 {
		t.Fatal(out, err, stdout.String())
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: 130}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: 143}},
	} {
		marker := t.TempDir() + "/start"
		c, dir := setup(t, ": > '"+marker+"'\nexec /bin/sleep 60")
		m, err := contract.ParseManifest(manifest, "")
		if err != nil {
			t.Fatal(err)
		}
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestCompetingWriter(t *testing.T) {
	c, dir := setup(t, reply+`echo Salut > "$2.txt"
echo winner > "$DEST"`)
	t.Setenv("DEST", dir+"/out")
	out := handle(t.Context(), c)
	b, err := os.ReadFile(c.Args[2])
	if err != nil || string(b) != "winner\n" || len(out.Errors) != 1 || out.Errors[0].Code != "WHISPERCPP_OUTPUT_EXISTS" {
		t.Fatal(out, err)
	}
}

func TestPhysicalPaths(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	c, dir := setup(t, reply+`echo Salut > "$2.txt"`)
	t.Chdir(dir)
	if err := os.MkdirAll("real/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/child", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename("audio", "-voice"); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{"-voice", "model", "link/../out"}
	for _, dry := range []string{"true", "false"} {
		c.Flags = map[string]string{"dry-run": dry}
		if out := handle(t.Context(), c); len(out.Errors) != 0 {
			t.Fatal(out)
		}
	}
	if info, err := os.Stat("real/out"); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatal(info, err)
	}
}

const recording = "RIFF&\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80>\x00\x00\x00}\x00\x00\x02\x00\x10\x00data\x02\x00\x00\x00\x00\x00"

// A synthetic directory with one block per stack and scalar placeholder weights.
func modelFixture(vocab uint32) []byte {
	var b []byte
	for _, v := range []uint32{0x67676d6c, vocab, 1500, 384, 6, 1, 448, 384, 6, 1, 80, 1, 80, 201} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	b = append(b, make([]byte, 80*201*4)...)
	b = binary.LittleEndian.AppendUint32(b, 1)
	b = binary.LittleEndian.AppendUint32(b, 0)
	for range 50 {
		for _, v := range []uint32{1, 4, 0, 1, 0, 0} {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
	}
	return b
}

func TestInputRefusals(t *testing.T) {
	invalid := contract.Verdict{Lead: "WHISPERCPP_INPUT_INVALID", Exit: 2}
	for _, tc := range []struct {
		name    string
		operand int
		value   string
		data    []byte
	}{
		{"stdin", 0, "-", nil},
		{"model stdin", 1, "-", nil},
		{"stdout", 2, "-", nil},
		{"missing model", 1, "missing", nil},
		{"empty model", 1, "bad", []byte{}},
		{"bad model", 1, "bad", []byte("model")},
		{"truncated model", 1, "bad", modelFixture(51865)[:65000]},
		{"bad audio", 0, "bad", []byte("noise")},
		{"short audio", 0, "bad", []byte(recording[:45])},
		{"wrong chunk size", 0, "bad", []byte(recording[:40] + "\x04" + recording[41:])},
		{"trailing audio", 0, "bad", []byte(recording + "trash")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, dir := setup(t, "exit 42")
			value := tc.value
			if value != "-" {
				value = dir + "/" + value
			}
			if tc.data != nil {
				if err := os.WriteFile(value, tc.data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c.Args[tc.operand] = value
			want := invalid
			if tc.operand == 2 {
				want.Lead = contract.UsageInvalid
			}
			providertest.Refuses(t, Provider, c, want, dir)
		})
	}
	c, dir := setup(t, "exit 42")
	if err := os.WriteFile(c.Args[1], modelFixture(51864), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Path = "whispercpp translate"
	providertest.Refuses(t, Provider, c, invalid, dir)
	c.Path = "whispercpp detect"
	c.Args = c.Args[:2]
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Registry().Decide(handle(t.Context(), c)); got.Lead != invalid.Lead || got.Exit != invalid.Exit {
		t.Fatal(got)
	}
}

// The live harness accepts only numeric and boolean fields. Run this companion
// with WHISPERCPP_TEST_MODEL pointing to the multilingual tiny GGML model.
func TestFrenchDetection(t *testing.T) {
	model := os.Getenv("WHISPERCPP_TEST_MODEL")
	if model == "" {
		t.Skip("requires whisper-cli and a local multilingual model")
	}
	raw, err := os.ReadFile("live.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct{ Fixtures map[string][]byte }
	if err = json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	audio := t.TempDir() + "/french.wav"
	if err = os.WriteFile(audio, plan.Fixtures["french.wav"], 0o600); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	c, _ := setup(t, "")
	t.Setenv("PATH", path)
	c.Path = "whispercpp detect"
	c.Args = []string{audio, model}
	out := handle(t.Context(), c)
	data, _ := out.Data.(fields)
	if len(out.Errors) != 0 || data["language"] != "fr" || data["detected"] != true {
		t.Fatal(out)
	}
	t.Logf("language=%s", data["language"])
}
