package refresh

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const versions = "format_version=1\ncontract_version=1\n"

func hash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func snapshot(version string, ids ...string) fstest.MapFS {
	files := fstest.MapFS{}
	inv := versions + fmt.Sprintf("[tool]\nrequested='qpdf'\npublic_name='qpdf'\nexecutable='qpdf'\nversion=%q\n", version)
	for _, id := range ids {
		files[id] = &fstest.MapFile{Data: []byte(id)}
		dependency := map[string]string{"page-count": "'invalid-pdf'"}[id]
		inv += fmt.Sprintf("[[sources]]\nid=%[1]q\nkind='help'\nrevision='1'\nsha256=%[2]q\nlocation=%[1]q\nitems=[%[1]q]\n"+
			"[[jobs]]\nid=%[1]q\nclass='command'\ndepends_on=[%[3]s]\n"+
			"[[coverage]]\nkind='operation'\nid=%[1]q\nsource_id=%[1]q\nsource=%[1]q\nflags=[]\ntarget='result'\njob=%[1]q\n", id, hash([]byte(id)), dependency)
	}
	files["inventory.toml"] = &fstest.MapFile{Data: []byte(inv)}
	return files
}

func request(next fstest.MapFS) Request {
	old := snapshot("1", "page-count", "invalid-pdf")
	sel := versions + fmt.Sprintf("inventory_sha256=%q\nrequest='all'\n[[waves]]\nid=1\nchosen='all'\nselected=['page-count','invalid-pdf']\n", hash(old["inventory.toml"].Data))
	old["selection.toml"] = &fstest.MapFile{Data: []byte(sel)}
	pin := hash([]byte(sel))
	progress := versions + fmt.Sprintf("skill=%q\nselection_sha256=%q\n", strings.Repeat("b", 40), pin)
	for _, id := range []string{"page-count", "invalid-pdf"} {
		progress += fmt.Sprintf("[[jobs]]\nid=%[1]q\nsource=%[1]q\nstatus='tested'\nclass='command'\ncommand=%[1]q\nwave=1\nowner='author'\nevidence='old:1'\ntool_version='1'\n", id)
	}
	old["progress.toml"] = &fstest.MapFile{Data: []byte(progress)}
	return Request{Old: old, New: next, SelectionSHA256: pin, InventorySHA256: hash(next["inventory.toml"].Data), Access: true}
}

func edit(files fstest.MapFS, file, from, to string) {
	files[file].Data = []byte(strings.Replace(string(files[file].Data), from, to, 1))
}

func TestResume(t *testing.T) {
	next := snapshot("2", "page-count", "invalid-pdf", "extra")
	edit(next, "inventory.toml", "source=\"page-count\"", "source=\"new-count\"")
	r := request(next)
	r.Evidence = proof(t, r)
	got, err := Compare(r)
	if err != nil || got.Verdict != "update" || !slices.Equal(got.Selected, []string{"page-count", "invalid-pdf"}) {
		t.Fatalf("resume: %+v %v", got, err)
	}
	changed, kept, added := got.Jobs["page-count"], got.Jobs["invalid-pdf"], got.Jobs["extra"]
	if changed.Status != "implemented" || changed.Reason != "coverage-changed" || kept.Status != "tested" || kept.Assertions["invalid-pdf"] == "" || added.Status != "missing" || added.Wave != 0 {
		t.Fatalf("wrong refresh decisions: %+v", got)
	}
}

func TestSourceAndConsumer(t *testing.T) {
	next := snapshot("1", "page-count", "invalid-pdf")
	changed := []byte("new behavior")
	edit(next, "inventory.toml", hash(next["invalid-pdf"].Data), hash(changed))
	next["invalid-pdf"].Data = changed
	got, err := Compare(request(next))
	if err != nil || got.Jobs["invalid-pdf"].Reason != "source-changed" || got.Jobs["page-count"].Reason != "dependency-changed" {
		t.Fatalf("source: %+v %v", got, err)
	}
}

func TestRemoved(t *testing.T) {
	r := request(snapshot("1", "invalid-pdf"))
	before := hash(r.Old.(fstest.MapFS)["progress.toml"].Data)
	got, err := Compare(r)
	removed := got.Jobs["page-count"]
	if err != nil || got.Verdict != "update" || removed.Reason != "removed" || removed.Wave != 1 || hash(r.Old.(fstest.MapFS)["progress.toml"].Data) != before {
		t.Fatalf("history: %+v %v", got, err)
	}
}

func TestRefusals(t *testing.T) {
	for _, change := range []string{"approval", "inventory", "source", "identity", "format_version", "contract_version"} {
		next := snapshot("1", "page-count", "invalid-pdf")
		r := request(next)
		switch change {
		case "approval":
			r.SelectionSHA256 = ""
		case "inventory":
			r.InventorySHA256 = ""
		case "source":
			next["page-count"].Data = nil
		case "identity":
			edit(next, "inventory.toml", "executable='qpdf'", "executable='pdf'")
			r = request(next)
		default:
			edit(next, "inventory.toml", change+"=1", change+"=2")
			r = request(next)
		}
		got, err := Compare(r)
		if err == nil || got.Verdict != "" || strings.HasSuffix(change, "_version") && !strings.Contains(err.Error(), "migrat") {
			t.Errorf("%s: %+v %v", change, got, err)
		}
	}
	if got, err := Compare(Request{}); err != nil || got.Verdict != "blocked" || got.Reason != "missing-access" || got.Jobs != nil {
		t.Fatalf("access: %+v %v", got, err)
	}
}
