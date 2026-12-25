package xorriso

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/xorriso/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

const bootReport = "El Torito boot img :   1  BIOS  y   none  0x0000  0x00      4          17\nEl Torito img path :   1  /a.txt\n"

const efiReport = "El Torito boot img :   1  UEFI  y   none  0x0000  0x00      1          17\nEl Torito img path :   1  /a.txt\n"

const partitionReport = "System area summary: MBR cyl-align-off\nMBR partition      :   1   0x00  0x83            0          64\nMBR partition      :   2   0x00  0xef          76            1\n"

func with(more ...entry) []entry { return append(slices.Clone(tree), more...) }

func without(names ...string) []entry {
	return slices.DeleteFunc(slices.Clone(tree), func(e entry) bool { return slices.Contains(names, e.name) })
}

func TestImages(t *testing.T) {
	changed := with()
	changed[1].kind = "-rw-------"
	two := map[string]string{"-toc": "ISO session  :   1 , 32 , 33s , ONE\nISO session  :   2 , 64 , 33s , ONE\n"}
	for _, tc := range []struct {
		line           string
		result         []entry
		old, extra     map[string]string
		added, removed int
		changed        int
	}{
		{"create out src --volume-id=one --joliet", tree, nil, map[string]string{"-assess_indev_features": "Indev feature: joliet=1\n"}, 5, 0, 0},
		{"create out src --exclude=d", without("/d", "/d/b.txt"), nil, nil, 3, 0, 0},
		{"create src/out src --exclude=out --exclude=d", without("/d", "/d/b.txt"), nil, nil, 3, 0, 0},
		{"create out new.txt /x/y", []entry{folder("/"), folder("/x"), file("/x/y", "new")}, nil, nil, 3, 0, 0},
		{"mkisofs out src --efi-image=a.txt", tree, nil, map[string]string{"-report_el_torito": efiReport}, 5, 0, 0},
		{"add one.iso out new.txt", with(file("/new.txt", "new")), nil, nil, 1, 0, 0},
		{"add-bytes one.iso out digits 2 3 /part", with(file("/part", "234")), nil, nil, 1, 0, 0},
		{"update one.iso out new.txt /a.txt", append(without("/a.txt"), file("/a.txt", "new")), nil, nil, 0, 0, 1},
		{"remove one.iso out /d", without("/d", "/d/b.txt"), nil, nil, 0, 2, 0},
		{"move one.iso out /a.txt /z", append(without("/a.txt"), file("/z", "alpha")), nil, nil, 1, 1, 0},
		{"clone one.iso out /a.txt /z", with(file("/z", "alpha")), nil, nil, 1, 0, 0},
		{"mkdir one.iso out /x/y", with(folder("/x"), folder("/x/y")), nil, nil, 2, 0, 0},
		{"link one.iso out ../t /l", with(link("/l", "../t")), nil, nil, 1, 0, 0},
		{"set one.iso out /a.txt --mode=600 --chattr=+a --project=42 --xattr=user.k=v", changed, nil, map[string]string{"-getfattr": "user.k=\"v\"\n"}, 0, 0, 1},
		{"set one.iso out /a.txt --owner=01000 --group=1000 --modified=2026-01-02T03:04:05Z --acl=u::rw", tree, nil, nil, 0, 0, 0},
		{"hide one.iso out /a.txt", without("/a.txt"), nil, nil, 0, 1, 0},
		{"filter one.iso out /a.txt --with=zisofs", tree, nil, nil, 0, 0, 0},
		{"label one.iso out --publisher=lab", tree, nil, map[string]string{"-pvd_info": "Volume Id    : ONE\nPublisher Id : LAB\n"}, 0, 0, 0},
		{"set-boot one.iso out /a.txt --efi", tree, nil, map[string]string{"-report_el_torito": efiReport}, 0, 0, 0},
		{"remove-boot one.iso out", tree, map[string]string{"-report_el_torito": bootReport}, nil, 0, 0, 0},
		{"append-session one.iso out new.txt", with(file("/new.txt", "new")), nil, two, 1, 0, 0},
		{"revert-session one.iso out 1", tree, two, nil, 0, 0, 0},
		{"blank one.iso out", tree, nil, nil, 0, 5, 0},
	} {
		t.Run(tc.line, func(t *testing.T) {
			dir := workspace(t)
			install(t, "")
			image(t, "old", tree, tc.old)
			result(t, tc.result, tc.extra)
			planned, _, text := run(t, tc.line+" --dry-run")
			if len(planned.Errors) != 0 || !strings.Contains(text, "would write") || data(planned)["estimated_bytes"].(int64) < 1 {
				t.Fatalf("%+v %q", planned, text)
			}
			output := map[bool]string{true: "src/out", false: "out"}[strings.HasPrefix(tc.line, "create src/out")]
			if _, err := os.Lstat(output); err == nil {
				t.Fatal("the dry run wrote the output")
			}
			before := syscall.Umask(0o077)
			out, _, text := run(t, tc.line)
			syscall.Umask(before)
			if len(out.Errors) != 0 || !strings.Contains(text, "Wrote \""+output+"\"") {
				t.Fatalf("%+v %q", out, text)
			}
			got := data(out)
			if got["entries_added"] != tc.added || got["entries_removed"] != tc.removed || got["entries_changed"] != tc.changed {
				t.Errorf("%+v", got)
			}
			if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("%v %v", info, err)
			}
			private(t, dir)
		})
	}
}

func TestLocalFiles(t *testing.T) {
	for line, want := range map[string]string{
		"extract-file one.iso /a.txt out":      "alpha",
		"extract-bytes one.iso /a.txt 1 3 out": "lph",
		"join one.iso out /a.txt /d/b.txt":     "alphabeta",
		"paste one.iso /a.txt digits out 1":    "0alpha6789",
	} {
		dir := workspace(t)
		install(t, "")
		if planned, _, _ := run(t, line+" --dry-run"); data(planned)["dry_run"] != true {
			t.Fatalf("%s: %+v", line, planned)
		}
		if _, err := os.Lstat("out"); err == nil {
			t.Fatalf("%s: the dry run wrote the output", line)
		}
		out, _, _ := run(t, line)
		if raw, err := os.ReadFile("out"); err != nil || string(raw) != want || data(out)["bytes_written"] != int64(len(want)) {
			t.Errorf("%s: %q %v %+v", line, raw, err, out)
		}
		private(t, dir)
	}
}

func TestExtract(t *testing.T) {
	dir := workspace(t)
	install(t, "")
	if planned, _, text := run(t, "extract one.iso new --dry-run"); data(planned)["creates_directory"] != true || !strings.Contains(text, "would extract into") {
		t.Fatalf("%+v %q", planned, text)
	}
	if out, _, text := run(t, "extract one.iso new --session=1"); data(out)["bytes_written"] != int64(9) || !strings.Contains(text, "Entries: 4.") {
		t.Fatalf("%+v %q", out, text)
	}
	if raw, err := os.ReadFile("new/d/b.txt"); err != nil || string(raw) != "beta" {
		t.Errorf("%q %v", raw, err)
	}
	private(t, filepath.Join(dir, "new"))
	before := syscall.Umask(0o077)
	_, _, _ = run(t, "extract one.iso closed")
	syscall.Umask(before)
	for name, want := range map[string]os.FileMode{"closed": 0o700, "closed/a.txt": 0o600, "closed/d": 0o700, "closed/d/b.txt": 0o600} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v %v", name, info, err)
		}
	}
	// An xorriso that exits 0 with other content leaves nothing behind.
	write(t, os.Getenv("FAKE")+"/tree/d/b.txt", "bets")
	if _, v, _ := run(t, "extract one.iso short"); v.Lead != contract.Runtime {
		t.Errorf("%+v", v)
	}
	if _, err := os.Lstat("short"); err == nil {
		t.Error("a failed extraction left its folder")
	}
}

func TestExtractBoot(t *testing.T) {
	workspace(t)
	install(t, "")
	image(t, "old", tree, map[string]string{"-report_el_torito": bootReport})
	fake := os.Getenv("FAKE")
	if err := os.Rename(fake+"/tree", fake+"/other"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(fake+"/tree", 0o755); err != nil {
		t.Fatal(err)
	}
	if _, v, _ := run(t, "extract-boot one.iso new"); v.Lead != contract.Runtime {
		t.Errorf("a missing boot image passed: %+v", v)
	}
	write(t, fake+"/tree/eltorito_img1_bios.img", "alpha")
	t.Setenv("PLACE", "6")
	if _, v, _ := run(t, "extract-boot one.iso new"); v.Lead != contract.Runtime {
		t.Errorf("a cut boot file passed: %+v", v)
	}
	t.Setenv("PLACE", "")
	if out, _, _ := run(t, "extract-boot one.iso new"); data(out)["entries"] != 1 || data(out)["bytes_written"] != int64(5) {
		t.Errorf("%+v", out)
	}
}

func TestPartition(t *testing.T) {
	workspace(t)
	install(t, "")
	// Sector 76 of 512 bytes is block 19, which follows the two files of the result.
	result(t, tree, map[string]string{"-report_el_torito": partitionReport})
	write(t, "part.img", "\x00\x00\x00")
	raw, err := os.ReadFile(os.Getenv("FAKE") + "/result.iso")
	if err != nil {
		t.Fatal(err)
	}
	write(t, os.Getenv("FAKE")+"/result.iso", string(raw)+strings.Repeat("\x00", block))
	if out, _, _ := run(t, "append-partition one.iso out part.img 2 0xef"); data(out)["partitions"] != 2 {
		t.Errorf("%+v", out)
	}
	if _, v, _ := run(t, "append-partition one.iso other new.txt 2 0xef"); v.Lead != contract.Runtime {
		t.Errorf("another partition content passed: %+v", v)
	}
	image(t, "old", tree, map[string]string{"-report_el_torito": partitionReport})
	for _, line := range []string{"append-partition one.iso other part.img 2 0xef", "set-boot one.iso other /a.txt --efi", "remove-boot one.iso other"} {
		want := map[string]contract.Code{"append-partition": client.CodeEntryExists, "set-boot": client.CodeBootLayoutLost, "remove-boot": client.CodeNoBootData}[strings.Fields(line)[0]]
		if _, v, _ := run(t, line); v.Lead != want || v.Exit != contract.ExitUsage {
			t.Errorf("%s: %+v", line, v)
		}
	}
	// A copy that lost the partition table is refused, although xorriso exits 0.
	result(t, with(folder("/k")), nil)
	if _, v, _ := run(t, "mkdir one.iso other /k"); v.Lead != client.CodeBootLayoutLost {
		t.Errorf("%+v", v)
	}
}
