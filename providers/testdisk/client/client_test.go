package client

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// saved returns the output of one call in sources/testdisk-runs.txt.
func saved(t *testing.T, call string) string {
	t.Helper()
	raw, err := os.ReadFile("../sources/testdisk-runs.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(raw), "\n$ testdisk "+call+"\n")
	out, _, ended := strings.Cut(after, "[exit ")
	if !found || !ended {
		t.Fatalf("no saved call %q", call)
	}
	return out
}

func parsed(t *testing.T, call string) []Partition {
	t.Helper()
	got, err := parseTable([]byte(saved(t, call)))
	if err != nil || got.sectorSize != 512 {
		t.Fatalf("%s: %+v, %v", call, got, err)
	}
	return got.partitions
}

func TestParseSavedTables(t *testing.T) {
	const ext4 = "ext4 blocksize=1024 Large_file Sparse_SB"
	for call, want := range map[string][]Partition{
		"/list -lu mbr.img": {
			{1, "boot", "Linux", 2048, 10239, 8192, []string{"root fs"}, ext4},
			{2, "primary", "Linux Swap", 10240, 16383, 6144, []string{}, ""},
		},
		"/list -lu gpt.img": {
			{1, "primary", "Linux filesys. data", 2048, 10239, 8192, []string{"hello world"}, ""},
			{2, "primary", "Linux Swap", 10240, 14335, 4096, []string{"swap [x]"}, ""},
		},
		"/list -lu logical.img": {
			{1, "primary", "Linux", 2048, 6143, 4096, []string{}, ""},
			{2, "extended", "extended", 6144, 32767, 26624, []string{}, ""},
			{5, "logical", "Linux", 8192, 10239, 2048, []string{}, ""},
			{0, "extended-link", "extended", 10240, 14335, 4096, []string{}, ""},
			{6, "logical", "HPFS - NTFS", 12288, 14335, 2048, []string{}, ""},
		},
		"/list -lu fs.img": {{0, "primary", "ext4", 0, 2047, 2048, []string{"my label"}, ext4}},
		// The saved text shows the byte of the lost accent as M-i.
		"/list -lu name.img": {
			{1, "primary", "Linux filesys. data", 2048, 10239, 8192, []string{"cafM-i\nx"}, ""},
			{2, "primary", "Linux Swap", 10240, 14335, 4096, []string{"swap [x]"}, ""},
		},
		"/list -lu vm.qcow2": nil,
	} {
		if got := parsed(t, call); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", call, got, want)
		}
	}
}

func TestParseNamesAndWideRows(t *testing.T) {
	head := "Disk a.img - 1 B - CHS 1 255 63\nSector size:512\n\n\nDisk a.img - 1 B - CHS 1 255 63\n" + tableHeader
	for _, tc := range []struct {
		row  string
		want Partition
	}{
		{" 1 P Linux filesys. data         2048      10239       8192 [caf\xe9] [data]\n", Partition{1, "primary", "Linux filesys. data", 2048, 10239, 8192, []string{"caf\uFFFD", "data"}, ""}},
		{"12 P A type name of 26 letters  12345678901 12345678902          2\n", Partition{12, "primary", "A type name of 26 letters", 12345678901, 12345678902, 2, []string{}, ""}},
		{"128 D Sys=ED                         1          1          1\n", Partition{128, "deleted", "Sys=ED", 1, 1, 1, []string{}, ""}},
	} {
		got, err := parseTable([]byte(head + tc.row + "\n"))
		if err != nil || len(got.partitions) != 1 || !reflect.DeepEqual(got.partitions[0], tc.want) {
			t.Errorf("%q: %+v, %v", tc.row, got, err)
		}
	}
}

func TestParseRefusesDrift(t *testing.T) {
	good := saved(t, "/list -lu mbr.img")
	for name, text := range map[string]string{
		"empty":             "",
		"no last line":      strings.TrimSuffix(good, "\n"),
		"cut row":           good[:len(good)-12],
		"cut row, new line": good[:len(good)-12] + "\n\n",
		"cylinders":         saved(t, "/list mbr.img"),
		"other header":      strings.Replace(good, "Size in sectors", "Size", 1),
		"no sector size":    strings.ReplaceAll(good, "Sector size:", "Sectors:"),
		"zero sector size":  strings.ReplaceAll(good, "Sector size:512", "Sector size:0"),
		"two sector sizes":  "Sector size:1\n" + good,
		"unknown status":    strings.Replace(good, " 1 * ", " 1 ? ", 1),
		"open name":         strings.Replace(good, "[root fs]\n", "[root fs\n", 1)[:strings.Index(good, "[root fs]")+8] + "\n\n",
		"detail first":      strings.Replace(good, tableHeader, tableHeader+"     ext4\n", 1),
		"bad number":        strings.Replace(good, "      2048 ", "      2 48 ", 1),
	} {
		if text == good {
			t.Fatalf("%s changes nothing", name)
		}
		if got, err := parseTable([]byte(text)); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}

func TestParseLog(t *testing.T) {
	for text, want := range map[string]struct {
		kind     string
		detected bool
	}{
		"Partition table type (auto): EFI GPT\n\nAnalyse Disk gpt.img - 8388 KB\n":     {"EFI GPT", true},
		"Partition table type defaults to Intel\n\nAnalyse Disk blank.img - 8388 KB\n": {"Intel", false},
	} {
		kind, detected, err := parseLog([]byte(text))
		if err != nil || kind != want.kind || detected != want.detected {
			t.Errorf("%q: %q %v %v", text, kind, detected, err)
		}
		for _, cut := range []string{"", text[:20], text[:len(text)-1], "\nAnalyse Disk a\n"} {
			if _, _, err := parseLog([]byte(cut)); err == nil {
				t.Errorf("the cut log %q passes", cut)
			}
		}
	}
}

func TestMapFailure(t *testing.T) {
	for call, code := range map[string]contract.Code{
		"/list -lu none.img":  CodeFileNotFound,
		"/list -lu tiny.img":  CodePermissionDenied,
		"/list -lu empty.img": "",
		"/list -lu case.e01":  "",
	} {
		err := mapFailure("a", []byte(saved(t, call)))
		var path *PathError
		var runtime *RuntimeError
		switch {
		case code != "" && (!errors.As(err, &path) || path.Code != code):
			t.Errorf("%s: %v, want %s", call, err, code)
		case code == "" && !errors.As(err, &runtime):
			t.Errorf("%s: %v, want a runtime error", call, err)
		}
	}
	// The cause in a path is no cause.
	var runtime *RuntimeError
	text := "\nUnable to open file or device x: Permission denied: Input/output error\n"
	if err := mapFailure("x", []byte(text)); !errors.As(err, &runtime) {
		t.Errorf("got %v", err)
	}
}

func TestDevicesAreRefusedBeforeTheyOpen(t *testing.T) {
	root, resolveErr := filepath.EvalSymlinks(t.TempDir())
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	old := deviceRoot
	t.Cleanup(func() { deviceRoot = old })
	deviceRoot = filepath.Join(root, "dev")
	outside := filepath.Join(root, "work")
	for _, dir := range []string{deviceRoot, outside} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	disk := filepath.Join(deviceRoot, "disk")
	if err := os.WriteFile(disk, make([]byte, 1024), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(outside, "disk.img")
	if err := os.Symlink(disk, link); err != nil {
		t.Fatal(err)
	}
	t.Chdir(outside)
	for _, path := range []string{disk, link, "disk.img", "../dev/disk", "../work/../dev/disk", filepath.Join(deviceRoot, "none")} {
		var usage *UsageError
		if _, err := checkImage(path); !errors.As(err, &usage) || usage.Hint != "device" {
			t.Errorf("%s: %v", path, err)
		}
	}
	if old != "/dev" {
		t.Errorf("the root of the devices is %s", old)
	}
}

func TestImageArg(t *testing.T) {
	for path, want := range map[string]string{
		"/list": "//list", "/log": "//log", "/a/list": "/a/list", "-list": "./-list", "disk.img": "disk.img", "./x": "./x",
	} {
		if got := imageArg(path); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}

func TestPublishFailureIsRuntime(t *testing.T) {
	var runtime *RuntimeError
	if err := mapOutput("x", syscall.ENOSPC, true); !errors.As(err, &runtime) {
		t.Errorf("got %v", err)
	}
}
