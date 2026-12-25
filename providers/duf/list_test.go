package duf

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/duf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestTableSelectsAndJSONMeasures(t *testing.T) {
	big := mount("/Big", "fuse.x", "host:/a|b")
	big.Total, big.Used = 1<<63+2, 1<<62
	empty := mount("/proc", "proc", "proc")
	empty.Total, empty.Used, empty.Free, empty.Inodes = 0, 0, 0, 0
	answers(t, table("| /tab    x | tmpfs | t |", "| /a b|c    | tmpfs | t |", "| /nl       | tmpfs | t |", "| here      |       |   |", "| /proc     | proc  | proc |", "| /Big      | fuse.x | host:/a|b |"),
		mount("/other", "tmpfs", "t"), big, mount("/nl\nhere", "tmpfs", "t"), mount("/a b|c", "tmpfs", "t"), empty, mount("/tab\tx", "tmpfs", "t"))
	got := data(t, provider.Call{Path: "duf list"})
	if names := points(got); names != "/tab\tx /a b|c /nl\nhere /proc /Big" || got["count"] != 5 || got["without_size"] != 1 || got["truncated"] != false {
		t.Fatalf("got %q in %+v", names, got)
	}
	entries := got["filesystems"].([]fields)
	if entries[0]["used_percent"] != 34.5 || entries[0]["available_bytes"] != uint64(600) || entries[4]["used_percent"] != 50.0 {
		t.Fatalf("got %+v", entries)
	}
	if _, given := entries[3]["used_percent"]; given {
		t.Fatalf("a share without a size: %+v", entries[3])
	}
	if got := data(t, provider.Call{Path: "duf inodes"}); got["without_inodes"] != 1 || got["filesystems"].([]fields)[0]["used_percent"] != 40.0 {
		t.Fatalf("got %+v", got)
	}
}

// TestStackedMounts keeps two mounts of one path apart, also when all names agree.
func TestStackedMounts(t *testing.T) {
	first, second := mount("/o", "tmpfs", "t"), mount("/o", "tmpfs", "t")
	second.Used = 100
	answers(t, table("| /o | tmpfs | t |", "| /o | tmpfs | t |"), first, second)
	entries := data(t, provider.Call{Path: "duf list"})["filesystems"].([]fields)
	if len(entries) != 2 || entries[0]["used_bytes"] != uint64(345) || entries[1]["used_bytes"] != uint64(100) {
		t.Fatalf("got %+v", entries)
	}
	answers(t, table("| /o | tmpfs | t |", "| /o | tmpfs | t |"), first)
	refuses(t, provider.Call{Path: "duf list"}, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
}

// TestNamesThatDufChanges covers the rows of duf 0.9.1 for names with a tab, a
// line break, or a space at the end.
func TestNamesThatDufChanges(t *testing.T) {
	row := table("| /tab here  | tmpfs | t |", "| /tabby     | tmpfs | t |", "| /cd e      | tmpfs | t |", "| f          |       |   |", "| /trail     | tmpfs | t |")
	names := []client.Mount{mount("/tab\there", "tmpfs", "t"), mount("/tabby", "tmpfs", "t"), mount("/cd\te\tf", "tmpfs", "t"), mount("/trail ", "tmpfs", "t")}
	answers(t, row, names...)
	if got := points(data(t, provider.Call{Path: "duf list"})); got != "/tab\there /tabby /cd\te\tf /trail " {
		t.Fatalf("got %q", got)
	}
	answers(t, row, append(names, mount("/tab\tother", "tmpfs", "t"))...)
	refuses(t, provider.Call{Path: "duf list"}, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
}

func TestMountPointFilters(t *testing.T) {
	answers(t, table("| /Vol/A,b | tmpfs | t |", "| /Vol/c | tmpfs | t |", "| /tmp | tmpfs | t |"),
		mount("/Vol/A,b", "tmpfs", "t"), mount("/Vol/c", "tmpfs", "t"), mount("/tmp", "tmpfs", "t"))
	for _, tc := range []struct {
		only, hide []string
		want       string
	}{
		{[]string{"/vol/a,b"}, nil, "/Vol/A,b"},
		{[]string{"/Vol/*"}, []string{"*C"}, "/Vol/A,b"},
		{[]string{"/t?p", "/Vol/c"}, nil, "/Vol/c /tmp"},
		{[]string{"/t.p", "/tm", "["}, nil, ""},
		{nil, []string{"/Vol*"}, "/tmp"},
	} {
		got := data(t, provider.Call{Path: "duf list", Lists: map[string][]string{"only-mp": tc.only, "hide-mp": tc.hide}})
		if points(got) != tc.want {
			t.Errorf("%q %q: got %q, want %q", tc.only, tc.hide, points(got), tc.want)
		}
	}
	got := data(t, provider.Call{Path: "duf list", Flags: map[string]string{"max-results": "2"}})
	if points(got) != "/Vol/A,b /Vol/c" || got["truncated"] != true {
		t.Fatalf("got %+v", got)
	}
}

// TestWordsOfTheCall reads the words that duf receives.
func TestWordsOfTheCall(t *testing.T) {
	seen := answers(t, "", mount("/", "tmpfs", "t"))
	t.Chdir(t.TempDir())
	for _, name := range []string{"-dash", "far/deep"} {
		if err := os.MkdirAll(name, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("far/deep", "link"); err != nil {
		t.Fatal(err)
	}
	data(t, provider.Call{
		Path: "duf inodes", Args: []string{"-dash", "link/..", "link"}, Flags: map[string]string{"sort": "avail"},
		Lists: map[string][]string{"hide": {"local", "fuse"}, "only-fs": {"-x"}},
	})
	got, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	want := "-inodes\n-hide=local,fuse\n-only-fs=-x\n-sort=avail\n--\n./-dash\nfar\nlink\n"
	if !strings.HasSuffix(string(got), want) {
		t.Fatalf("got %q, want the end %q", got, want)
	}
}
