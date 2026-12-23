package editly

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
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
	loopTrueSpec := writeSpec("loop-true.json5", `{ audioTracks: [{ path: '`+env.img+`', loop: true }], clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)
	nullDefsSpec := writeSpec("null-defs.json5", `{ defaults: null, clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)
	nullTracksSpec := writeSpec("null-tracks.json5", `{ audioTracks: null, clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)
	emptyTrSpec := writeSpec("empty-tr.json5", `{ defaults: { transition: { name: '' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)
	nullDurSpec := writeSpec("null-dur.json5", `{ defaults: { duration: null }, clips: [{ layers: [{ type: 'title', text: 'A' }] }] }`)
	nullTrNameSpec := writeSpec("null-tr-name.json5", `{ defaults: { transition: { name: null } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)
	nullTrDurZeroSpec := writeSpec("null-tr-dur0.json5", `{ defaults: { transition: { name: null, duration: 0 } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'A' }] }] }`)
	clipNullTrSpec := writeSpec("clip-null-tr.json5", `{ clips: [{ duration: 1, transition: { name: null }, layers: [{ type: 'title', text: 'A' }] }] }`)
	shaderFile := writeSpec("shader.frag", `precision mediump float; void main() { gl_FragColor = vec4(1.0); }`)
	glSrcOnlySpec := writeSpec("gl-src-only.json5", `{ clips: [{ duration: 1, layers: [{ type: 'gl', fragmentSrc: 'precision mediump float; void main() { gl_FragColor=vec4(1.0); }' }] }] }`)
	glPathSpec := writeSpec("gl-path.json5", `{ clips: [{ duration: 1, layers: [{ type: 'gl', fragmentPath: '`+shaderFile+`' }] }] }`)
	glDefaultPathSpec := writeSpec("gl-default-path.json5", `{ defaults: { layerType: { gl: { fragmentPath: '`+shaderFile+`' } } }, clips: [{ duration: 1, layers: [{ type: 'gl' }] }] }`)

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
		{"mixed-case Random alias", "compose", []string{env.img}, map[string]string{"output": env.out, "transition-name": "Random"}, client.CodeInvalidTransition},
		{"mixed-case DUMMY alias", "compose", []string{env.img}, map[string]string{"output": env.out, "transition-name": "DUMMY"}, client.CodeInvalidTransition},
		{"mixed-case Directional-Left alias", "compose", []string{env.img}, map[string]string{"output": env.out, "transition-name": "Directional-Left"}, client.CodeInvalidTransition},
		{"webm output rejected", "compose", []string{env.img}, map[string]string{"output": filepath.Join(env.dir, "out.webm")}, contract.UsageInvalid},
		{"m3u8 output rejected", "compose", []string{env.img}, map[string]string{"output": filepath.Join(env.dir, "out.m3u8")}, contract.UsageInvalid},
		{"customOutputArgs rejected", "render", []string{customArgsSpec}, map[string]string{"output": env.out}, contract.UsageInvalid},
		{"mixVolume injection rejected", "render", []string{mixVolSpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
		{"audioTracks loop true rejected", "render", []string{loopTrueSpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
		{"defaults null rejected", "render", []string{nullDefsSpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
		{"audioTracks null rejected", "render", []string{nullTracksSpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
		{"empty transition name in spec", "render", []string{emptyTrSpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
		{"defaults duration null rejected", "render", []string{nullDurSpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
		{"defaults transition name null rejected", "render", []string{nullTrNameSpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
		{"gl fragmentSrc without fragmentPath rejected", "render", []string{glSrcOnlySpec}, map[string]string{"output": env.out}, client.CodeInvalidSpec},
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

	for _, allowed := range []struct {
		name  string
		spec  string
		flags map[string]string
	}{
		{"defaults duration null overridden by flag", nullDurSpec, map[string]string{"output": env.out, "clip-duration": "1"}},
		{"defaults transition name null overridden by flag", nullTrNameSpec, map[string]string{"output": env.out, "transition-name": "fade"}},
		{"defaults transition name null allowed with zero spec duration", nullTrDurZeroSpec, map[string]string{"output": env.out}},
		{"clip-level transition name null remains allowed", clipNullTrSpec, map[string]string{"output": env.out}},
		{"gl layer with local fragmentPath allowed", glPathSpec, map[string]string{"output": env.out}},
		{"gl layer inheriting default fragmentPath allowed", glDefaultPathSpec, map[string]string{"output": env.out}},
	} {
		t.Run(allowed.name, func(t *testing.T) {
			c := testCall(t, "render", allowed.spec)
			c.Flags["dry-run"] = "true"
			for k, v := range allowed.flags {
				c.Flags[k] = v
			}
			assertVerdict(t, runCall(t, c), "", 0)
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
	if bytes.Contains([]byte(vOut.Errors[0].Hint), []byte("--editly-verbose")) {
		t.Fatalf("verbose runtime hint redundantly suggests --editly-verbose: %q", vOut.Errors[0].Hint)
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

func TestUnsupportedSpecLayerClipped(t *testing.T) {
	env := setupOffline(t, stubEditlyOK, true)
	longLayer := strings.Repeat("x", 120)
	spec := filepath.Join(env.dir, "long-layer.json5")
	body := `{ clips: [{ duration: 1, layers: [{ type: '` + longLayer + `' }] }] }`
	if err := os.WriteFile(spec, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	c := testCall(t, "render", spec)
	c.Flags["output"] = env.out
	c.Flags["dry-run"] = "true"
	out := runCall(t, c)
	assertVerdict(t, out, client.CodeInvalidSpec, 2)
	msg := out.Errors[0].Message
	if strings.Contains(msg, longLayer) {
		t.Fatalf("unsupported layer was not clipped to 80 chars: %q", msg)
	}
	if !strings.Contains(msg, strings.Repeat("x", 80)+"…") {
		t.Fatalf("expected clipped 80-char layer prefix with ellipsis, got %q", msg)
	}
}
