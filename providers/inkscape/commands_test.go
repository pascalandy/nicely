package inkscape

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/inkscape/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const plainSVG = `<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`

// recorded answers each export with a recorded file of its type, and refuses a call without the wanted options.
func recorded(t *testing.T, want string) {
	t.Helper()
	data, err := filepath.Abs("client/testdata")
	if err != nil {
		t.Fatal(err)
	}
	tool(t, `case " $* " in *" `+want+` "*) ;; *) echo "bad options: $*" >&2; exit 9;; esac
case "$*" in *--query-all*) printf 'page,0,0,40,30\nt1,1,2,3,4\n\n\n'; exit 0;; esac
case "$out" in *.svg) echo '`+plainSVG+`' > "$out"; exit 0;; *.png) ;; *) exec /bin/cp "`+data+`/drawing.${out##*.}" "$out";; esac`)
}

func TestCommands(t *testing.T) {
	pdf, err := filepath.Abs("client/testdata/drawing.pdf")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		verb, output, want string
		flags              flags
	}{
		{"vector", "a.pdf", "--export-pdf-version=1.4 --export-type=pdf", nil},
		{"vector", "a.ps", "--export-type=ps", nil},
		{"vector", "a.eps", "--export-type=eps", nil},
		{"vector", "a.emf", "--export-type=emf", nil},
		{"vector", "a.wmf", "--export-type=wmf", nil},
		{"plain", "a.svg", "--export-plain-svg --export-type=svg", nil},
		{"clean", "a.svg", "--export-plain-svg --vacuum-defs", nil},
		{"outline", "a.svg", "--export-plain-svg --export-text-to-path", nil},
		{"object", "a.png", "--export-id=r1 --export-id-only", flags{"id": "r1"}},
		{"page", "a.svg", "--pdf-poppler --pages=2", flags{"number": "2"}},
	} {
		dir := t.TempDir()
		input := writeFile(t, dir+"/in.svg", "<svg/>")
		if tc.verb == "page" {
			input = pdf
		}
		recorded(t, tc.want)
		output := filepath.Join(dir, tc.output)
		out := run(t.Context(), newCall(t, tc.verb, tc.flags, input, output))
		if v := registry(t).Decide(out); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.verb, out)
		}
		if info, err := os.Stat(output); err != nil || out.Data.(fields)["bytes_written"] != info.Size() {
			t.Errorf("%s: %v %v", tc.verb, out.Data, err)
		}
	}
}

func TestBounds(t *testing.T) {
	recorded(t, "--query-all")
	var text bytes.Buffer
	call := newCall(t, "bounds", nil, writeFile(t, t.TempDir()+"/in.svg", "<svg/>"), "")
	call.Args, call.JSON, call.Stdout = call.Args[:1], false, &text
	out := run(t.Context(), call)
	if v := registry(t).Decide(out); v.Exit != 0 || out.Data.(fields)["count"] != 2 || !strings.Contains(text.String(), "t1") {
		t.Fatal(out, text.String())
	}
}

func TestOptions(t *testing.T) {
	dir := t.TempDir()
	tool(t, "")
	svg := writeFile(t, dir+"/in.svg", "<svg/>")
	png, plain := dir+"/x.png", dir+"/x.svg"
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	for _, tc := range []struct {
		verb, in, out string
		flags         flags
	}{
		{"render", svg, png, flags{"width": "0"}},
		{"render", svg, png, flags{"height": "-1"}},
		{"render", svg, png, flags{"dpi": "100001"}},
		{"render", svg, png, flags{"width": "1.5"}},
		{"render", svg, png, flags{"width": "2", "height": "2"}},
		{"render", svg, png, flags{"width": "2", "dpi": "2"}},
		{"render", svg, dir + "/x.jpg", nil},
		{"vector", svg, dir + "/x.dxf", nil},
		{"plain", svg, png, nil},
		{"plain", svg, svg, nil},
		{"plain", svg, dir + "/./in.svg", nil},
		{"render", "-", png, nil},
		{"render", dir, png, nil},
		{"render", dir + "/none.svg", png, nil},
		{"object", svg, png, nil},
		{"object", svg, png, flags{"id": "a;b"}},
		{"object", svg, png, flags{"id": "a,b"}},
		{"page", svg, plain, nil},
		{"page", svg, plain, flags{"number": "0"}},
		{"page", svg, plain, flags{"number": "-1"}},
	} {
		providertest.Refuses(t, Provider, newCall(t, tc.verb, tc.flags, tc.in, tc.out), usage, dir)
	}
	bad := contract.Verdict{Lead: client.BadInput, Exit: contract.ExitUsage}
	cut := writeFile(t, dir+"/cut.pdf", "%PDF-1.4\n")
	providertest.Refuses(t, Provider, newCall(t, "page", flags{"number": "1"}, cut, plain), bad, dir)
	for _, line := range []string{"Object with id=\"d\" is not a visible item. Skipping.", "could not parse transform attribute", "Invalid glyph found, continuing..."} {
		tool(t, "echo '"+line+"' >&2")
		providertest.Refuses(t, Provider, newCall(t, "object", flags{"id": "d"}, svg, png), bad, dir)
	}
}
