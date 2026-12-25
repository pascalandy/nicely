package duf

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/duf/client"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestNumbers(t *testing.T) {
	big := mount("/Big", "fuse.x", "host:/a|b")
	big.Total, big.Used = 1<<63+2, 1<<62
	empty := mount("/proc", "proc", "proc")
	empty.Total, empty.Used, empty.Free, empty.Inodes = 0, 0, 0, 0
	answers(t, mount("/z\tx\ny", "tmpfs", "t\n"), empty, big)
	got := data(t, provider.Call{Path: "duf list"})
	entries := got["filesystems"].([]fields)
	if points(got) != "/Big /proc /z\tx\ny" || got["without_size"] != 1 || got["truncated"] != false {
		t.Fatalf("got %+v", got)
	}
	if entries[0]["used_percent"] != 50.0 || entries[2]["used_percent"] != 34.5 || entries[2]["available_bytes"] != uint64(600) {
		t.Fatalf("got %+v", entries)
	}
	if _, given := entries[1]["used_percent"]; given {
		t.Fatalf("a share without a size: %+v", entries[1])
	}
	if got := data(t, provider.Call{Path: "duf inodes"}); got["without_inodes"] != 1 || got["filesystems"].([]fields)[0]["used_percent"] != 40.0 {
		t.Fatalf("got %+v", got)
	}
}

// expect runs duf list with each query, and compares the mount points.
func expect(t *testing.T, cases []selection) {
	t.Helper()
	for _, tc := range cases {
		got := data(t, provider.Call{Path: "duf list", Args: tc.args, Flags: tc.flags, Lists: tc.lists})
		if points(got) != tc.want {
			t.Errorf("%q %v %v: got %q, want %q", tc.args, tc.flags, tc.lists, points(got), tc.want)
		}
	}
}

type selection struct {
	args  []string
	flags map[string]string
	lists map[string][]string
	want  string
}

func only(name string, values ...string) map[string][]string {
	return map[string][]string{name: values}
}

// TestSelection covers the filters of duf 0.9.1, one mount for each rule.
func TestSelection(t *testing.T) {
	local := func(m client.Mount) client.Mount { m.Group = "local"; return m }
	bound := local(mount("/bound", "ext4", "/dev/a"))
	bound.Options = "rw,bind"
	flat, sizeless := mount("/flat", "proc", "proc"), mount("/sizeless", "x", "x")
	flat.Blocks, sizeless.BlockSize = 0, 0
	answers(t, mount("/tmp", "tmpfs", "t"), local(mount("/", "Ext4", "/dev/a")), local(mount("/loop", "iso", "/dev/loop0")), bound, flat, sizeless,
		mount("/shm", "tmpfs", "shm"), mount("/over", "overlay", "overlay"), mount("/auto", "autofs", "a"), mount("/snap/x", "squashfs", "s"), mount("/squash", "squashfs", "s"))
	expect(t, []selection{
		{want: "/ /bound /loop /squash /tmp"},
		{flags: map[string]string{"all": "true"}, want: "/ /bound /loop /auto /flat /over /shm /sizeless /snap/x /squash /tmp"},
		{lists: only("only", "local"), want: "/"},
		{lists: only("only", "local", "loops"), want: "/ /loop"},
		{lists: only("only", "binds"), want: "/bound"},
		{lists: only("hide", "local"), want: "/squash /tmp"},
		{lists: only("hide", "loops", "special"), want: "/ /bound"},
		{lists: only("hide", "binds"), want: "/ /loop /squash /tmp"},
		{lists: only("only-fs", "ext4", "ISO"), want: "/ /bound /loop"},
		{lists: only("hide-fs", "EXT4", "tmpfs"), want: "/loop /squash"},
	})
}

func TestMountPointFilters(t *testing.T) {
	answers(t, mount("/Vol/A,b", "tmpfs", "t"), mount("/Vol/c", "tmpfs", "t"), mount("/tmp", "tmpfs", "t"))
	expect(t, []selection{
		{lists: only("only-mp", "/Vol/A,b", "/vol/c"), want: "/Vol/A,b"},
		{lists: map[string][]string{"only-mp": {"/Vol/*"}, "hide-mp": {"*c", "*A,B"}}, want: "/Vol/A,b"},
		{lists: only("only-mp", "/t?p", "/Vol/c"), want: "/Vol/c /tmp"},
		{lists: only("only-mp", "/t.p", "/tm", "["), want: ""},
		{lists: only("hide-mp", "/Vol*"), want: "/tmp"},
	})
	got := data(t, provider.Call{Path: "duf list", Flags: map[string]string{"max-results": "2"}})
	if points(got) != "/Vol/A,b /Vol/c" || got["truncated"] != true {
		t.Fatalf("got %+v", got)
	}
}

func TestSort(t *testing.T) {
	a, b := mount("/a", "x", "2"), mount("/b", "w", "1")
	a.Total, a.Used, a.Free, a.Inodes, a.InodesUsed, a.InodesFree = 9, 8, 1, 90, 80, 10
	b.Total, b.Used, b.Free, b.Inodes, b.InodesUsed, b.InodesFree = 100, 20, 80, 100, 20, 80
	first := mount("/z", "tmpfs", "z")
	first.Group = "local"
	answers(t, b, a, first)
	for column, want := range map[string]string{
		"": "/a /b", "mountpoint": "/a /b", "size": "/a /b", "used": "/a /b", "avail": "/a /b", "usage": "/b /a",
		"inodes": "/a /b", "inodes_used": "/b /a", "inodes_avail": "/a /b", "inodes_usage": "/b /a", "type": "/b /a", "filesystem": "/b /a",
	} {
		expect(t, []selection{{flags: map[string]string{"sort": column}, want: "/z " + want}})
	}
}

// TestPaths finds the filesystem of a path, which is never hidden. A
// neighbour with the same start is another folder.
func TestPaths(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	for _, name := range []string{"data/in/deep", "data2", "-dash"} {
		if err := os.MkdirAll(name, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{"link": "data/in/deep", "disk": "data2"} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	answers(t, mount("/", "overlay", "overlay"), mount(dir+"/data", "autofs", "auto"), mount(dir+"/data", "nfs4", "nas:/v"), mount(dir+"/data/in", "tmpfs", "t"), mount("/far", "ext4", dir+"/disk"))
	expect(t, []selection{
		{args: []string{"data"}, want: dir + "/data"},
		{args: []string{"data2"}, want: "/"},
		{args: []string{"-dash", "."}, want: "/"},
		{args: []string{"link"}, want: dir + "/data/in"},
		{args: []string{"link/.."}, want: dir + "/data/in"},
		{args: []string{"link/../.."}, want: dir + "/data"},
		{args: []string{"disk"}, want: "/far"},
		{args: []string{"data/in", "data", "data"}, want: dir + "/data " + dir + "/data/in"},
		{args: []string{"data"}, lists: only("only-fs", "nfs4"), want: dir + "/data"},
		{args: []string{"data"}, lists: only("only-fs", "autofs"), want: ""},
	})
	got := data(t, provider.Call{Path: "duf list", Args: []string{"data"}})["filesystems"].([]fields)
	if got[0]["device"] != "nas:/v" {
		t.Fatalf("got %+v", got)
	}
}
