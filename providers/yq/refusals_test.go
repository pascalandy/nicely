package yq

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/yq/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestRefusals checks that a run and its dry run give one verdict and change no file.
func TestRefusals(t *testing.T) {
	named := func(name string) string {
		return `case "$*" in *--split-exp*) echo 'a: 1' > "$TMPDIR/split/0=` + name + `.ncly"; echo 'a: 1' > "$TMPDIR/split/1=y.ncly";; esac`
	}
	for _, tc := range []struct {
		name, results, body, command string
		args                         []string
		flags                        map[string]string
		code                         contract.Code
		exit                         contract.ExitCode
	}{
		{"missing input", one, good, "transform", []string{".", "nope.yaml", "out.yaml"}, nil, client.CodeFileNotFound, 2},
		{"missing parent", one, good, "transform", []string{".", "nope/../in.yaml", "out.yaml"}, nil, client.CodeFileNotFound, 2},
		{"missing file to edit", one, good, "edit", []string{".", "nope.yaml"}, force, client.CodeFileNotFound, 2},
		{"folder input", one, good, "transform", []string{".", "sub", "out.yaml"}, map[string]string{"from": "yaml"}, contract.UsageInvalid, 2},
		{"not UTF-8", one, good, "transform", []string{".", "latin.json", "out.yaml"}, nil, client.CodeInvalidInput, 2},
		{"cut XML", one, good, "transform", []string{".", "cut.xml", "out.yaml"}, nil, client.CodeInvalidInput, 2},
		{"rounded number", one, good, "edit", []string{".", "big.json"}, force, client.CodeInvalidInput, 2},
		{"damaged input", "", fail1("Error: bad file 'in.yaml': cut"), "text", []string{".", "in.yaml", "out"}, nil, client.CodeInvalidInput, 2},
		{"unknown input format", one, good, "transform", []string{".", "plain", "out.yaml"}, nil, contract.UsageInvalid, 2},
		{"unknown output format", one, good, "transform", []string{".", "in.yaml", "out"}, nil, contract.UsageInvalid, 2},
		{"mixed formats", one, good, "combine", []string{".", "out.yaml", "in.yaml", "big.json"}, nil, contract.UsageInvalid, 2},
		{"option of another format", one, good, "transform", []string{".", "in.yaml", "out.yaml"}, map[string]string{"lua-globals": "true"}, contract.UsageInvalid, 2},
		{"indent", one, good, "transform", []string{".", "in.yaml", "out.yaml"}, map[string]string{"indent": "17"}, contract.UsageInvalid, 2},
		{"CSV separator", one, good, "transform", []string{".", "in.yaml", "out.csv"}, map[string]string{"csv-separator": ";;"}, contract.UsageInvalid, 2},
		{"properties separator", one, good, "transform", []string{".", "in.yaml", "out.props"}, map[string]string{"properties-separator": "x"}, contract.UsageInvalid, 2},
		{"shell separator", one, good, "transform", []string{".", "in.yaml", "out.sh"}, map[string]string{"shell-separator": "-"}, contract.UsageInvalid, 2},
		{"encoder", one, fail1("Error: cannot encode !!map as base64"), "transform", []string{".", "in.yaml", "out.base64"}, nil, client.CodeUnsupportedOutput, 2},
		{"several results", `a: 1\0a: 2\0`, good, "transform", []string{".", "in.yaml", "out.toml"}, nil, client.CodeUnsupportedOutput, 2},
		{"lone text", `Ada\0`, "echo Ada", "transform", []string{".", "in.yaml", "out.toml"}, nil, client.CodeUnsupportedOutput, 2},
		{"damaged TOML", one, "echo 'a = '", "transform", []string{".", "in.yaml", "out.toml"}, nil, client.CodeUnsupportedOutput, 2},
		{"several XML roots", one, "echo '<a>1</a><b>2</b>'", "transform", []string{".", "in.yaml", "out.xml"}, nil, client.CodeUnsupportedOutput, 2},
		{"a map as text", one, good, "text", []string{".", "in.yaml", "out"}, nil, client.CodeUnsupportedOutput, 2},
		{"no result", "", good, "build", []string{"empty", "out.yaml"}, nil, client.CodeEmptyOutput, 2},
		{"no result in place", "", "exit 0", "edit", []string{"select(false)", "in.yaml"}, force, client.CodeEmptyOutput, 2},
		{"occupied", one, good, "transform", []string{".", "in.yaml", "kept.yaml"}, nil, contract.ConfirmationRequired, 2},
		{"edit without consent", one, good, "edit", []string{".", "in.yaml"}, nil, contract.ConfirmationRequired, 2},
		{"output is input", one, good, "transform", []string{".", "in.yaml", "in.yaml"}, force, contract.UsageInvalid, 2},
		{"output links to input", one, good, "transform", []string{".", "in.yaml", "alias.yaml"}, force, contract.UsageInvalid, 2},
		{"output is a later input", one, good, "combine", []string{".", "kept.yaml", "in.yaml", "kept.yaml"}, force, contract.UsageInvalid, 2},
		{"no output folder", one, good, "transform", []string{".", "in.yaml", "nope/out.yaml"}, nil, contract.UsageInvalid, 2},
		{"truncated YAML", `a: 1\nb: 2\0`, good, "transform", []string{".", "in.yaml", "out.yaml"}, nil, contract.Runtime, 1},
		{"truncated JSON", one, `printf '{"a":'`, "transform", []string{".", "in.yaml", "out.json"}, nil, contract.Runtime, 1},
		{"truncated line break", one, `printf 'a: 1'`, "transform", []string{".", "in.yaml", "out.yaml"}, nil, contract.Runtime, 1},
		{"truncated results", "a: 1", good, "transform", []string{".", "in.yaml", "out.yaml"}, nil, contract.Runtime, 1},
		{"truncated text", `x\0y\0`, "echo x", "text", []string{".", "in.yaml", "out"}, nil, contract.Runtime, 1},
		{"no front matter", one, good, "front-matter transform", []string{".", "in.yaml", "out.md"}, nil, client.CodeInvalidInput, 2},
		{"open front matter", one, good, "front-matter transform", []string{".", "open.md", "out.md"}, nil, client.CodeInvalidInput, 2},
		{"replaced front matter", `z: 1\0`, `printf 'z: 1\n---\nbody\n'`, "front-matter transform", []string{"{}", "page.md", "out.md"}, nil, client.CodeExpressionFailed, 2},
		{"a text as front matter", `T\0`, good, "front-matter transform", []string{".a", "page.md", "out.md"}, nil, client.CodeUnsupportedOutput, 2},
		{"cut body", one, `printf -- '---\na: 1\n---\nbo'`, "front-matter transform", []string{".", "page.md", "out.md"}, nil, contract.Runtime, 1},
		{"no folder", one, good, "split", []string{".", "in.yaml", "nope"}, nil, contract.UsageInvalid, 2},
		{"split format", one, good, "split", []string{".", "in.yaml", "sub"}, map[string]string{"to": "uri"}, contract.UsageInvalid, 2},
		{"split name syntax", one, `case "$*" in *' -n '*) ` + fail1("Error: bad expression, x") + `;; esac`, "split", []string{".", "in.yaml", "sub"}, map[string]string{"name": "a) + (b"}, client.CodeInvalidExpression, 2},
		{"split name with a slash", `a: 1\0a: 1\0`, named(`..$(printf '\001')x`), "split", []string{".", "in.yaml", "sub"}, nil, client.CodeExpressionFailed, 2},
		{"split name twice", `a: 1\0a: 1\0`, named("y"), "split", []string{".", "in.yaml", "sub"}, nil, client.CodeExpressionFailed, 2},
		{"split without a name", `a: 1\0a: 1\0`, named(""), "split", []string{".", "in.yaml", "sub"}, nil, client.CodeExpressionFailed, 2},
		{"split on a used path", `a: 1\0a: 1\0`, named("used"), "split", []string{".", "in.yaml", "sub"}, nil, contract.ConfirmationRequired, 2},
		{"split lost a file", `a: 1\0a: 1\0a: 1\0`, named("x"), "split", []string{".", "in.yaml", "sub"}, nil, contract.Runtime, 1},
		{"split of nothing", "", good, "split", []string{".", "in.yaml", "sub"}, nil, client.CodeEmptyOutput, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeYQ(t, tc.results, tc.body)
			dir := t.TempDir()
			put(t, dir, "in.yaml", "a: 1\n")
			put(t, dir, "plain", "a: 1\n")
			put(t, dir, "kept.yaml", "kept: 1\n")
			put(t, dir, "latin.json", "\"\xe9\"\n")
			put(t, dir, "cut.xml", "<a><b>1</b>")
			put(t, dir, "big.json", "9007199254740993\n")
			put(t, dir, "page.md", "---\na: 1\n---\nbody\n")
			put(t, dir, "open.md", "---\na: 1\nbody\n")
			if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			put(t, dir, "sub/used.yaml", "kept: 1\n")
			if err := os.Symlink("in.yaml", filepath.Join(dir, "alias.yaml")); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			c := provider.Call{Path: "yq " + tc.command, Args: tc.args, Flags: tc.flags, Printer: testPrinter(t)}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
		})
	}
}
