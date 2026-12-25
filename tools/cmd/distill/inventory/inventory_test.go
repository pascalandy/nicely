package inventory

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

const example = "\n[[coverage]]\nid='example-encrypt'\nsource_id='help'\nkind='example'\nsource='qpdf'\nflags=['--encrypt','--accessibility']\ntarget='result'\njob='encrypt'\nassertion='encrypt-result'\n"

func fixture() string {
	return `format_version=1
contract_version=1
[tool]
requested='qpdf'
executable='qpdf'
public_name='qpdf'
version='12.4.2'
[[sources]]
id='help'
kind='help'
revision='12.4.2'
location='qpdf.help'
sha256='` + strings.Repeat("a", 64) + `'
items=['encrypt','accessibility','example-encrypt']
[[jobs]]
id='encrypt'
class='command'
depends_on=[]
[[coverage]]
id='encrypt'
source_id='help'
kind='flag'
source='qpdf'
flags=['--encrypt']
target='result'
job='encrypt'
assertion='encrypt-result'
[[coverage]]
id='accessibility'
source_id='help'
kind='flag'
source='qpdf'
flags=['--accessibility']
target='parameter'
job='encrypt'
name='accessibility'
assertion='encrypt-accessibility'
` + example
}

func TestSecondPrograms(t *testing.T) {
	program := func(lines string) string {
		return strings.Replace(fixture(), "[[sources]]", "[[programs]]\n"+lines+"\n[[sources]]", 1)
	}
	got, ds := Decode("inventory.toml", []byte(program("executable='gs'\nversion='10.1'")))
	if len(ds) != 0 || len(got.ProgramVersions()) != 1 || got.ProgramVersions()["gs"] != "10.1" {
		t.Fatalf("valid second program: %+v, %+v", got.Programs, ds)
	}
	for _, bad := range []string{"executable='gs'", "version='1'", "executable='qpdf'\nversion='1'", "executable='gs'\nversion='1'\npath='/tmp/gs'", "executable='gs'\nversion='1'\n[[programs]]\nexecutable='gs'\nversion='2'"} {
		if _, ds := Decode("inventory.toml", []byte(program(bad))); len(ds) == 0 {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestSourceCoverage(t *testing.T) {
	got, diagnostics := Decode("inventory.toml", []byte(fixture()))
	if len(diagnostics) != 0 || len(got.Coverage) != 3 || got.Coverage[1].Target != "parameter" {
		t.Fatalf("valid encryption parameter: %#v, %#v", got, diagnostics)
	}
	internal := strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(fixture(), "qpdf", "processor"), "class='command'", "class='internal'"), "target='result'", "target='internal'")
	if _, ds := Decode("inventory.toml", []byte(internal)); len(ds) != 0 {
		t.Fatalf("internal effects: %#v", ds)
	}
	excluded := strings.Replace(fixture(), "depends_on=[]", "depends_on=[]\nreason='excluded-by-human'\nquote='Exclude encryption from this request'", 1)
	for _, target := range []string{"result", "parameter"} {
		excluded = strings.ReplaceAll(excluded, "target='"+target+"'", "target='exclusion'")
	}
	for _, field := range []string{"name='accessibility'\n", "assertion='encrypt-result'\n", "assertion='encrypt-accessibility'\n"} {
		excluded = strings.ReplaceAll(excluded, field, "")
	}
	if _, ds := Decode("inventory.toml", []byte(excluded)); len(ds) != 0 {
		t.Fatalf("justified encryption exclusion: %#v", ds)
	}
	duplicate := "\n[[jobs]]\nid='encrypt-copy'\nclass='command'\ndepends_on=[]\n" + strings.ReplaceAll(strings.ReplaceAll(example, "example-encrypt", "duplicate-encrypt"), "job='encrypt'", "job='encrypt-copy'")
	cases := []struct{ name, data, field string }{
		{"orphan-quote", strings.Replace(fixture(), "depends_on=[]", "depends_on=[]\nquote='Unused words'", 1), "jobs[0].quote"},
		{"dependency-cycle", strings.Replace(fixture(), "depends_on=[]", "depends_on=['encrypt']", 1), "jobs[0].depends_on"},
		{"unknown-dependency", strings.Replace(fixture(), "depends_on=[]", "depends_on=['absent']", 1), "jobs[0].depends_on"},
		{"parameter-class", strings.Replace(fixture(), "target='parameter'", "target='result'", 1), "coverage[1].target"},
		{"missing-effect", strings.Replace(fixture(), "assertion='encrypt-accessibility'\n", "", 1), "coverage[1].assertion"},
		{"prose-assertion", strings.Replace(fixture(), "encrypt-accessibility'", "checks the accessibility setting'", 1), "coverage[1].assertion"},
		{"prose-result", strings.Replace(fixture(), "encrypt-result'", "checks the result'", 1), "coverage[0].assertion"},
		{"shared-effect", strings.Replace(fixture(), "encrypt-accessibility", "encrypt-result", 1), "coverage[1].assertion"},
		{"missing-example", strings.Replace(fixture(), example, "", 1), "coverage.example-encrypt"},
		{"duplicate-pair", strings.Replace(fixture(), "'example-encrypt']", "'example-encrypt','duplicate-encrypt']", 1) + duplicate, "coverage[3].flags"},
	}
	for _, name := range []string{"single-file-cli", "qpdf-2", "a-1-2-3"} {
		cases = append(cases, struct{ name, data, field string }{name, strings.Replace(fixture(), "public_name='qpdf'", "public_name='"+name+"'", 1), "tool.public_name"})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, ds := Decode("inventory.toml", []byte(tc.data))
			for _, d := range ds {
				if d.File == "inventory.toml" && d.Field == tc.field {
					return
				}
			}
			t.Fatalf("missing diagnostic %s: %#v", tc.field, ds)
		})
	}
}

func TestExplicitAliases(t *testing.T) {
	catalog := []Identity{{"magick", "imagemagick", []string{"ImageMagick"}}, {"rg", "rg", []string{"ripgrep"}}, {"rga", "ripgrep-all", nil}, {"qpdf", "qpdf", nil}}
	for _, tc := range []struct{ request, executable, public string }{{"ImageMagick", "magick", "imagemagick"}, {"rg", "rg", "rg"}, {"ripgrep-all", "rga", "ripgrep-all"}, {"qpdf", "qpdf", "qpdf"}} {
		got, ds := Resolve(tc.request, catalog)
		if len(ds) != 0 || got.Executable != tc.executable || got.PublicName != tc.public {
			t.Fatalf("resolve %s: %#v, %#v", tc.request, got, ds)
		}
	}
	for _, name := range []string{"single-file-cli", "qpdf-2", "foo-bar-baz"} {
		got, ds := Resolve("bad", []Identity{{"bad", name, nil}})
		if got.PublicName != "" || len(ds) != 1 || ds[0].Field != "tool.public_name" {
			t.Fatalf("invalid resolved identity %s: %#v, %#v", name, got, ds)
		}
	}
	if _, ds := Resolve("unlisted", catalog); len(ds) != 1 || !strings.Contains(ds[0].Message, "unknown tool") {
		t.Fatalf("unknown alias: %#v", ds)
	}
	catalog = append(catalog, Identity{"gm", "graphicsmagick", []string{"ImageMagick"}})
	got, ds := Resolve("ImageMagick", catalog)
	if got.Executable != "" || len(ds) == 0 || !strings.Contains(ds[0].Message, "magick") || !strings.Contains(ds[0].Message, "graphicsmagick") {
		t.Fatalf("ambiguous alias must return candidates without an identity: %#v, %#v", got, ds)
	}
}

func TestSavedSources(t *testing.T) {
	inv, ds := Decode("inventory.toml", []byte(fixture()))
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	data := []byte("saved qpdf help")
	inv.Sources[0].SHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	files := fstest.MapFS{"qpdf.help": &fstest.MapFile{Data: data}}
	if ds := inv.VerifySources("inventory.toml", files); len(ds) != 0 {
		t.Fatal(ds)
	}
	files["qpdf.help"].Data = []byte("changed help")
	if ds := inv.VerifySources("inventory.toml", files); len(ds) != 1 || ds[0].Field != "sources[0].sha256" {
		t.Fatalf("changed source: %#v", ds)
	}
	delete(files, "qpdf.help")
	if ds := inv.VerifySources("inventory.toml", files); len(ds) != 1 || ds[0].Field != "sources[0].location" {
		t.Fatalf("missing source: %#v", ds)
	}
}
