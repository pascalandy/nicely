package selection_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
)

// The eligible qpdf IDs at 9d7817a0 stay fixed when the provider's real progress changes.
const commands = `
check inspect-encrypted inspect-password inspect-encryption inspect-encryption-hex
inspect-linearization-check inspect-linearization-show inspect-page-count inspect-pages inspect-pages-images
inspect-object inspect-object-raw inspect-object-filtered inspect-xref json-export
json-write json-create json-update page-select page-select-empty-password
page-select-options page-split page-rotate page-overlay page-underlay
page-set-labels page-remove-labels encrypt-256 encrypt-128-aes encrypt-40-weak
decrypt remove-restrictions copy-encryption linearize attachment-list
attachment-export attachment-add attachment-copy attachment-remove form-flatten-annotations
form-generate-appearances form-remove metadata-remove rewrite-copy rewrite-qdf
rewrite-streams-compress rewrite-stream-data rewrite-versions rewrite-replace-input optimize-images
linearize-pass1 json-test-schema attachment-copy-password attachment-list-verbose json-export-decode-level
json-write-decode-level`

const internal = `
tuning-password-file tuning-password-hex tuning-recovery-controls tuning-global-limits tuning-global-no-default-limits
tuning-file-handles tuning-deterministic-id tuning-diagnostics tuning-report-memory-usage tuning-static-aes-iv
tuning-static-id`

const versions = "format_version=1\ncontract_version=1\n"

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func array(ids []string) string {
	b, _ := json.Marshal(ids)
	return string(b)
}

func fixture(ids []string) fstest.MapFS {
	source := []byte(strings.Join(ids, "\n"))
	var inv strings.Builder
	fmt.Fprintf(&inv, versions+`[tool]
requested="qpdf"
executable="qpdf"
public_name="qpdf"
version="12.4.2"
[[sources]]
id="docs"
kind="docs"
revision="9d7817a0"
location="source.txt"
sha256=%q
items=%s
`, digest(source), array(ids))
	for _, id := range ids {
		class, target := "command", "result"
		if strings.HasPrefix(id, "tuning-") {
			class, target = "internal", "internal"
		}
		fmt.Fprintf(&inv, "[[jobs]]\nid=%q\nclass=%q\ndepends_on=[]\n", id, class)
		fmt.Fprintf(&inv, "[[coverage]]\nid=%q\nsource_id='docs'\nkind='operation'\nsource='qpdf'\nflags=[%q]\ntarget=%q\njob=%q\n", id, "--"+id, target, id)
	}
	return fstest.MapFS{"inventory.toml": {Data: []byte(inv.String())}, "source.txt": {Data: source}}
}

func pin(files fstest.MapFS, request string, waves ...[]string) string {
	data := fmt.Sprintf(versions+"inventory_sha256=%q\nrequest=%q\n", digest(files["inventory.toml"].Data), request)
	for i, ids := range waves {
		data += fmt.Sprintf("[[waves]]\nid=%d\nchosen=%q\nselected=%s\n", i+1, request, array(ids))
	}
	files["selection.toml"] = &fstest.MapFile{Data: []byte(data)}
	return digest([]byte(data))
}

func TestPreserveScope(t *testing.T) {
	ids := strings.Fields(commands + "\n" + internal)
	for _, tc := range []struct {
		request, lost string
		selected      []string
		want          int
	}{
		{"all", "tuning-password-file", ids, 67},
		{"Check and count pages", "inspect-page-count", []string{"check", "inspect-page-count"}, 2},
	} {
		t.Run(tc.request, func(t *testing.T) {
			files := fixture(ids)
			hash := pin(files, tc.request, tc.selected)
			frozen, ds := selection.Freeze(files, hash)
			if len(ds) != 0 {
				t.Fatal(ds)
			}
			p := records.Progress{SelectionSHA256: hash}
			lost := slices.Index(ids, tc.lost)
			for _, id := range ids {
				row := records.Job{ID: id, Source: "qpdf", Flags: []string{"--" + id}, Class: "command", Status: "missing"}
				if strings.HasPrefix(id, "tuning-") {
					row.Class, row.Use = "internal", "reader"
				}
				if slices.Contains(tc.selected, id) {
					row.Status, row.Wave, row.Owner = "tested", 1, "agent"
					row.ToolVersion, row.Evidence = "12.4.2", "live_test.go:1"
					if row.Class == "command" {
						row.Command = "qpdf " + id
					}
				}
				p.Jobs = append(p.Jobs, row)
			}
			assert := func(tested int, issues bool, missing ...string) selection.Report {
				t.Helper()
				got, ds := frozen.Check(p, 0)
				if got.Expected != tc.want || got.Tested != tested || !slices.Equal(got.Missing, missing) || (len(ds) > 0) != issues {
					t.Fatalf("report %+v, diagnostics %+v", got, ds)
				}
				t.Logf("%d of %d tested, missing %v", got.Tested, got.Expected, got.Missing)
				return got
			}
			assert(tc.want, false)
			row := &p.Jobs[lost]
			flags := row.Flags
			row.Flags = []string{"--unrelated"}
			assert(tc.want-1, true, tc.lost)
			row.Flags = flags
			row.Status, row.Wave, row.Owner, row.ToolVersion, row.Evidence, row.Command = "missing", 0, "", "", "", ""
			assert(tc.want-1, false, tc.lost)
			p.Jobs = slices.Delete(p.Jobs, lost, lost+1)
			assert(tc.want-1, false, tc.lost)
			extra := p.Jobs[0]
			extra.ID = "extra"
			extra.Flags = []string{"--extra"}
			p.Jobs = append(p.Jobs, extra)
			if !slices.Equal(assert(tc.want-1, true, tc.lost).Added, []string{"extra"}) {
				t.Fatal("unreported extra job")
			}
		})
	}
}

func TestIndependentDecision(t *testing.T) {
	files := fixture([]string{"check", "inspect"})
	original := pin(files, "all", []string{"check", "inspect"})
	frozen, ds := selection.Freeze(files, original)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	reject := func(hash string) {
		t.Helper()
		if got, issues := selection.Freeze(files, hash); got != nil || len(issues) == 0 {
			t.Fatalf("accepted %s", files["selection.toml"].Data)
		}
	}
	reject("")
	files["source.txt"].Data = []byte("altered")
	reject(original)
	files["source.txt"].Data = []byte("check\ninspect")
	files["inventory.toml"].Data = append(files["inventory.toml"].Data, '\n')
	reject(original)
	reject(pin(files, "all", []string{"check"}))
	reject(pin(files, "all", []string{"check"}, []string{"inspect"}))
	reject(pin(files, "none", []string{}))
	reject(pin(files, "other", []string{"other"}))
	changed := pin(files, "only check", []string{"check"})
	reject(original)
	got, ds := frozen.Check(records.Progress{SelectionSHA256: changed}, 0)
	if len(ds) == 0 || got.Expected != 2 || got.Tested != 0 {
		t.Fatalf("lost original choice: %+v %v", got, ds)
	}
	inv := files["inventory.toml"]
	s := strings.Replace(string(inv.Data), "depends_on=[]", "depends_on=[]\nreason='expensive'", 1)
	inv.Data = []byte(strings.Replace(s, `target="result"`, `target="exclusion"`, 1))
	reject(pin(files, "only inspect", []string{"inspect"}))
	inv.Data = []byte(strings.Replace(string(inv.Data), "expensive", "duplicate", 1))
	reject(pin(files, "all", []string{"check", "inspect"}))
	hash := pin(files, "all", []string{"inspect"})
	frozen, ds = selection.Freeze(files, hash)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	got, ds = frozen.Check(records.Progress{SelectionSHA256: hash}, 0)
	if len(ds) != 0 || !slices.Equal(got.Excluded, []string{"check"}) || got.Expected != 1 {
		t.Fatalf("exclusion: %+v %v", got, ds)
	}
}

func TestDependenciesAndWaves(t *testing.T) {
	files := fixture([]string{"check", "bridge", "tuning-file"})
	inv := files["inventory.toml"]
	s := strings.Replace(string(inv.Data), "depends_on=[]", "depends_on=['bridge']", 1)
	inv.Data = []byte(strings.Replace(s, "depends_on=[]", "depends_on=['tuning-file']", 1))
	for _, waves := range [][][]string{{{"check"}}, {{"check"}, {"tuning-file"}}} {
		if _, ds := selection.Freeze(files, pin(files, "check", waves...)); len(ds) == 0 {
			t.Fatal("missing or late transitive internal dependency")
		}
	}
	hash := pin(files, "prepare", []string{"tuning-file"}, []string{"check"})
	frozen, ds := selection.Freeze(files, hash)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	p := records.Progress{SelectionSHA256: hash, Jobs: []records.Job{{ID: "check", Class: "command", Status: "tested", Wave: 1, Source: "qpdf", Flags: []string{"--check"}}}}
	got, ds := frozen.Check(p, 2)
	if len(ds) == 0 || got.Tested != 0 || got.Expected != 2 {
		t.Fatalf("reassigned row counted: %+v %v", got, ds)
	}
	if !slices.Equal(frozen.Expected(1), []string{"tuning-file"}) {
		t.Fatal("future job counted early")
	}
}
