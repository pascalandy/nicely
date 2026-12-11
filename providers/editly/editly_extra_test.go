package editly

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/editly/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestDryRunParityForNewGuardsAndShorthands(t *testing.T) {
	env := setupOffline(t, stubEditlyOK, true)
	writeSpec := func(name, body string) string {
		p := filepath.Join(env.dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	customArgsSpec := writeSpec("custom-args.json5", `{ customOutputArgs: ['-i', 'http://evil'], clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)
	mixVolSpec := writeSpec("mixvol.json5", `{ clips: [{ duration: 1, layers: [{ type: 'audio', path: '`+env.img+`', mixVolume: '1,aeval=0' }] }] }`)
	badTransSpec := writeSpec("badtr.json5", `{ defaults: { transition: { name: 'bogus_shader' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)

	cases := []struct {
		name  string
		sub   string
		args  []string
		flags map[string]string
		code  contract.Code
	}{
		{"multiline title", "compose", []string{"title:Line1\nLine2"}, map[string]string{"output": env.out}, contract.UsageInvalid},
		{"uppercase remote image", "compose", []string{"https://example.com/A.PNG"}, map[string]string{"output": env.out, "allow-remote-requests": "true"}, contract.UsageInvalid},
		{"unknown transition flag", "compose", []string{env.img}, map[string]string{"output": env.out, "transition-name": "not_a_real_transition"}, client.CodeInvalidTransition},
		{"m3u8 output rejected", "compose", []string{env.img}, map[string]string{"output": filepath.Join(env.dir, "out.m3u8")}, contract.UsageInvalid},
		{"customOutputArgs rejected", "render", []string{customArgsSpec}, map[string]string{"output": env.out}, contract.UsageInvalid},
		{"mixVolume injection rejected", "render", []string{mixVolSpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
		{"unknown transition in spec", "render", []string{badTransSpec}, map[string]string{"output": env.out}, client.CodeInvalidTransition},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, dryRun := range []bool{true, false} {
				c := testCall(t, tc.sub, tc.args...)
				for k, v := range tc.flags {
					c.Flags[k] = v
				}
				if dryRun {
					c.Flags["dry-run"] = "true"
				}
				assertVerdict(t, runCall(t, c), tc.code, 2)
			}
		})
	}

	// Verify manifest omits -f shorthand on force to avoid collision with editly's -f (--fast).
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range m.Commands {
		for _, flag := range cmd.Flags {
			if flag.Name == "force" && flag.Shorthand != "" {
				t.Fatalf("command %q force flag unexpectedly sets shorthand %q", cmd.Path, flag.Shorthand)
			}
		}
	}
}

func TestRuntimeVerboseDetailAndMissingFileFallback(t *testing.T) {
	failScript := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 0.14.2; exit 0; fi\necho 'Fontconfig warning: ignore' >&2\necho 'Command failed: ffmpeg mux error' >&2\nexit 1\n"
	env := setupOffline(t, failScript, true)

	quiet := testCall(t, "compose", env.img)
	quiet.Flags["output"] = env.out
	qOut := runCall(t, quiet)
	assertVerdict(t, qOut, contract.Runtime, 1)
	if bytes.Contains([]byte(qOut.Errors[0].Message), []byte("ffmpeg mux error")) {
		t.Fatalf("non-verbose runtime error leaked detail: %q", qOut.Errors[0].Message)
	}

	verbose := testCall(t, "compose", env.img)
	verbose.Flags["output"] = env.out
	verbose.Flags["editly-verbose"] = "true"
	vOut := runCall(t, verbose)
	assertVerdict(t, vOut, contract.Runtime, 1)
	if !bytes.Contains([]byte(vOut.Errors[0].Message), []byte("ffmpeg mux error")) {
		t.Fatalf("verbose runtime error omitted diagnostic detail: %q", vOut.Errors[0].Message)
	}

	// Missing file without a reported path must not blame Args[0].
	enoentBare := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 0.14.2; exit 0; fi\necho 'Caught error Error: ENOENT: no such file or directory, open' >&2\nexit 1\n"
	env2 := setupOffline(t, enoentBare, true)
	call := testCall(t, "compose", env2.img)
	call.Flags["output"] = env2.out
	out := runCall(t, call)
	assertVerdict(t, out, client.CodeFileNotFound, 2)
	if bytes.Contains([]byte(out.Errors[0].Message), []byte("sample.png")) {
		t.Fatalf("unknown missing file wrongly blamed Args[0]: %q", out.Errors[0].Message)
	}
}
