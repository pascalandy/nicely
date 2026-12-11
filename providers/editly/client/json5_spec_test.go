package client

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestParseJSON5Features(t *testing.T) {
	src := `// leading comment
	{
	  /* block comment */
	  outPath: 'out.mp4',
	  width: +0x100,
	  fps: 15.,
	  defaults: {
	    duration: .5,
	    layer: { text: "hello // not a comment /* still string */ \uD83D\uDE00" },
	  },
	  clips: [
	    { duration: 1.e0, layers: [{ type: 'title', text: 'line1\
line2' }] },
	  ],
	}`
	val, err := ParseJSON5([]byte(src))
	if err != nil {
		t.Fatalf("ParseJSON5 failed: %v", err)
	}
	root := val.(map[string]any)
	if root["outPath"] != "out.mp4" {
		t.Fatalf("outPath = %v", root["outPath"])
	}
	if root["width"].(json.Number).String() != "256" {
		t.Fatalf("width = %v", root["width"])
	}
}

func TestInspectSpecValidationAndSecurity(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	img := write("img.png", "png")
	font := write("font.ttf", "ttf")

	validSpec := write("valid.json5", `{
		// JSON5 edit spec
		outPath: 'result.mp4',
		defaults: {
			transition: { duration: 0.9, audioOutCurve: 'exp' },
			layer: { text: 'Preset', fontPath: '`+font+`' },
		},
		clips: [
			{ duration: 1, layers: { type: 'image', path: '`+img+`' } },
			{ duration: 1, layers: [{ type: 'title', text: 'Hi' }] },
		],
	}`)
	inspected, err := InspectSpec(validSpec, false, "")
	if err != nil {
		t.Fatalf("valid spec failed: %v", err)
	}
	if inspected.OutPath != "result.mp4" || len(inspected.LocalInputs) < 2 {
		t.Fatalf("unexpected inspected spec: %#v", inspected)
	}

	stagedOut := filepath.Join(dir, "staged.mp4")
	stagedSpec, err := inspected.WriteStagedSpec(stagedOut, CommonOpts{TransitionName: "fade", FontPath: font})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(stagedSpec) }()
	data, err := os.ReadFile(stagedSpec)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["outPath"] != stagedOut {
		t.Fatalf("staged spec outPath = %v", decoded["outPath"])
	}
	defs := decoded["defaults"].(map[string]any)
	tr := defs["transition"].(map[string]any)
	layer := defs["layer"].(map[string]any)
	if tr["name"] != "fade" || tr["duration"] != 0.9 || tr["audioOutCurve"] != "exp" || layer["text"] != "Preset" || layer["fontPath"] != font {
		t.Fatalf("merged defaults clobbered sibling keys: %#v", defs)
	}

	cases := []struct {
		name  string
		body  string
		code  string
		allow bool
	}{
		{"syntax error", `{ broken`, CodeInvalidSpec, false},
		{"missing clips", `{ outPath: 'a.mp4' }`, CodeInvalidSpec, false},
		{"canvas layer", `{ clips: [{ duration: 1, layers: [{ type: 'canvas', func: 'x' }] }] }`, CodeInvalidSpec, false},
		{"fabric layer", `{ clips: [{ duration: 1, layers: [{ type: 'fabric' }] }] }`, CodeInvalidSpec, false},
		{"func key in defaults", `{ defaults: { layer: { func: 'x' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"unknown layer", `{ clips: [{ duration: 1, layers: [{ type: 'bogus' }] }] }`, CodeInvalidSpec, false},
		{"ffmpegPath override", `{ ffmpegPath: '/bin/sh', clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, string(contract.UsageInvalid), false},
		{"ffprobePath override", `{ ffprobePath: '/bin/sh', clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, string(contract.UsageInvalid), false},
		{"customOutputArgs forbidden", `{ customOutputArgs: ['-i', 'http://evil'], clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, string(contract.UsageInvalid), false},
		{"keepTmp true", `{ keepTmp: true, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, string(contract.UsageInvalid), false},
		{"remote denied", `{ clips: [{ duration: 1, layers: [{ type: 'image', path: 'https://example.com/a.png' }] }] }`, CodeRemoteRequestsDenied, false},
		{"remote font rejected", `{ clips: [{ duration: 1, layers: [{ type: 'title', text: 'a', fontPath: 'https://example.com/a.ttf' }] }] }`, CodeInvalidSpec, true},
		{"volume injection rejected", `{ outputVolume: '1,aeval=0', clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"clipsAudioVolume dB rejected", `{ clipsAudioVolume: '-6dB', clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"backgroundAudioVolume injection rejected", `{ backgroundAudioVolume: '1,aeval=0', clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"layer mixVolume injection rejected", `{ clips: [{ duration: 1, layers: [{ type: 'audio', path: '` + img + `', mixVolume: '1,aeval=0' }] }] }`, CodeInvalidSpec, false},
		{"track mixVolume injection rejected", `{ audioTracks: [{ path: '` + img + `', mixVolume: '1,aeval=0' }], clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"default layer mixVolume rejected", `{ defaults: { layer: { mixVolume: '1,aeval=0' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"track loop invalid", `{ audioTracks: [{ path: '` + img + `', loop: 'yes' }], clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"track loop true rejected", `{ audioTracks: [{ path: '` + img + `', loop: true }], clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"detached audio loop true rejected", `{ clips: [{ duration: 1, layers: [{ type: 'detached-audio', path: '` + img + `', loop: true }] }] }`, CodeInvalidSpec, false},
		{"defaults null rejected", `{ defaults: null, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"audioTracks null rejected", `{ audioTracks: null, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"empty transition name in spec", `{ defaults: { transition: { name: '' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"mixed-case alias in spec", `{ defaults: { transition: { name: 'Random' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidTransition, false},
		{"unknown transition rejected", `{ defaults: { transition: { name: 'not_a_real_transition' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidTransition, false},
		{"invalid easing rejected", `{ defaults: { transition: { name: 'fade', easing: 'bogus' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
		{"curve injection rejected", `{ defaults: { transition: { audioOutCurve: 'tri:c2=exp,volume=0' } }, clips: [{ duration: 1, layers: [{ type: 'title', text: 'a' }] }] }`, CodeInvalidSpec, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := write(tc.name+".json5", tc.body)
			_, err := InspectSpec(p, tc.allow, "")
			assertCode(t, err, tc.code)
		})
	}
}

func TestSpecDepthAndSizeBounds(t *testing.T) {
	deep := append(bytes.Repeat([]byte("["), 300), bytes.Repeat([]byte("]"), 300)...)
	_, err := ParseJSON5(deep)
	assertCode(t, err, CodeInvalidSpec)

	dir := t.TempDir()
	hugePath := filepath.Join(dir, "huge.json5")
	huge := append([]byte("{ clips: [{ duration: 1, layers: [{ type: 'title', text: '"), bytes.Repeat([]byte("a"), maxSpecBytes+16)...)
	huge = append(huge, []byte("' }] }] }")...)
	if err := os.WriteFile(hugePath, huge, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = InspectSpec(hugePath, false, "")
	assertCode(t, err, CodeInvalidSpec)
}
