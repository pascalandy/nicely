package piper

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestSpeech(t *testing.T) {
	bin, dir := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	voice := filepath.Join(dir, "voice.onnx")
	output := filepath.Join(dir, "out")
	call := provider.Call{Path: "piper text", Args: []string{voice, "Hello", output}, Printer: testPrinter(t)}
	refuse := func(code contract.Code, exit contract.ExitCode) {
		t.Helper()
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: code, Exit: exit}, dir)
	}
	refuse(contract.PrereqMissing, 78)
	program := filepath.Join(bin, "piper")
	write(program, "#!/bin/sh\necho mouse 9.9.9\n")
	refuse(contract.PrereqMissing, 78)
	marker := filepath.Join(bin, "started")
	write(program, "#!/bin/sh\nif [ \"$1\" = --version ]; then echo piper 1.9.2; exit 0; fi\n: > '"+marker+"'\nexec /bin/sleep 20\n")
	refuse("PIPER_VOICE_UNAVAILABLE", 2)
	write(voice, "model")
	write(voice+".json", "{}")
	call.Args[1] = " "
	refuse("PIPER_INVALID_TEXT", 2)
	call.Args[1] = "Hello"
	call.Args[2] = voice
	refuse("PIPER_OUTPUT_CONFLICT", 2)
	call.Args[2] = output
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: syscall.SIGTERM, Want: contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
}

func TestRefusals(t *testing.T) {
	bin, dir := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(bin, "piper"), "#!/bin/sh\necho piper 1.9.2\n")
	voice := filepath.Join(dir, "voice.onnx")
	input := filepath.Join(dir, "input.txt")
	out := filepath.Join(dir, "out")
	printer := testPrinter(t)
	refuse := func(verb, model, text, dst string, code contract.Code) {
		t.Helper()
		call := provider.Call{Path: "piper " + verb, Args: []string{model, text, dst}, Printer: printer}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: code, Exit: 2}, dir)
	}
	write(input, "Hello")
	write(input+".json", "{}")
	refuse("text", input, "Hello", out, "PIPER_VOICE_UNAVAILABLE")
	write(voice, "model")
	refuse("text", voice, "Hello", out, "PIPER_VOICE_UNAVAILABLE")
	for _, config := range []string{"{", `{"phoneme_type":"pinyin"}`} {
		write(voice+".json", config)
		refuse("text", voice, "Hello", out, "PIPER_VOICE_UNAVAILABLE")
	}
	write(voice+".json", "{}")
	refuse("file", voice, input, input, "PIPER_OUTPUT_CONFLICT")
	refuse("file", voice, input, filepath.Join(dir, "absent", "out"), "PIPER_OUTPUT_CONFLICT")
	for _, verb := range []string{"file", "lines"} {
		refuse(verb, voice, filepath.Join(dir, "missing"), out, "PIPER_INVALID_TEXT")
		refuse(verb, voice, dir, out, "PIPER_INVALID_TEXT")
	}
	for _, text := range []string{"bad\xff", "bad\x00text"} {
		write(input, text)
		refuse("text", voice, text, out, "PIPER_INVALID_TEXT")
		refuse("file", voice, input, out, "PIPER_INVALID_TEXT")
		refuse("lines", voice, input, out, "PIPER_INVALID_TEXT")
	}
}
