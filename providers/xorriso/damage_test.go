package xorriso

import (
	"encoding/binary"
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/xorriso/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// Content that differs from its recorded checksum never leaves the image, in a dry run either.
func TestDamagedContent(t *testing.T) {
	workspace(t)
	install(t, "")
	reports := map[string]string{
		"-check_md5_r": "MD5 MISMATCH: '/a.txt'\nMismatch detected between file contents and MD5 checksums.\n", "-report_el_torito": bootReport,
		"-toc": "ISO session  :   1 , 32 , 33s , ONE\nISO session  :   2 , 64 , 33s , ONE\n",
	}
	image(t, "old", tree, reports)
	for _, line := range []string{
		"extract one.iso new", "extract-file one.iso /a.txt out", "extract-bytes one.iso /a.txt 1 3 out", "join one.iso out /a.txt /d/b.txt",
		"paste one.iso /a.txt digits out 1", "extract-boot one.iso new", "label one.iso out --publisher=lab", "mkdir one.iso out /k",
		"append-session one.iso out new.txt", "revert-session one.iso out 1",
	} {
		providertest.Refuses(t, Provider, callOf(t, line), contract.Verdict{Lead: client.CodeInvalidImage, Exit: contract.ExitUsage}, ".")
	}
}

func TestCutImages(t *testing.T) {
	partition := func(kind byte, start, count uint32) func([]byte) []byte {
		return func(raw []byte) []byte {
			raw[446+16+4], raw[510], raw[511] = kind, 0x55, 0xaa
			binary.LittleEndian.PutUint32(raw[446+16+8:], start)
			binary.LittleEndian.PutUint32(raw[446+16+12:], count)
			return raw
		}
	}
	const sectors = 19 * 4
	for name, tc := range map[string]struct {
		change  func(raw []byte) []byte
		missing int64
		refused bool
	}{
		"whole partition":     {partition(0xef, sectors-4, 4), 0, false},
		"cut partition":       {partition(0xef, sectors, 5), 2, true},
		"row in front of GPT": {partition(0xee, 1, 1<<32-1), 0, false},
		"cut GPT": {func(raw []byte) []byte {
			copy(raw[512:], "EFI PART")
			raw[512+32] = sectors
			return partition(0xee, 1, 1)(raw)
		}, 1, true},
		"cut descriptor":       {func(raw []byte) []byte { return raw[:16*block+100] }, -1, true},
		"empty descriptor":     {func(raw []byte) []byte { clear(raw[16*block+80 : 16*block+84]); return raw }, -1, true},
		"two different sizes":  {func(raw []byte) []byte { raw[16*block+87] = 18; return raw }, -1, true},
		"two sizes that agree": {func(raw []byte) []byte { raw[16*block+87] = 19; return raw }, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			workspace(t)
			install(t, "")
			raw, err := os.ReadFile("one.iso")
			if err != nil {
				t.Fatal(err)
			}
			write(t, "one.iso", string(tc.change(raw)))
			out, v, _ := run(t, "check one.iso")
			if tc.missing < 0 && v.Lead != client.CodeInvalidImage || tc.missing >= 0 && data(out)["missing_blocks"] != tc.missing {
				t.Errorf("%+v %+v", v, out)
			}
			if _, v, _ := run(t, "extract-file one.iso /a.txt out"); (v.Lead == client.CodeInvalidImage && v.Exit == contract.ExitUsage) != tc.refused {
				t.Errorf("%+v", v)
			}
		})
	}
}

func TestExtractBootKeepsFiles(t *testing.T) {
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
	write(t, fake+"/tree/eltorito_catalog.img", "alpha")
	write(t, fake+"/tree/eltorito_img1_bios.img", "alpha")
	if planned, _, _ := run(t, "extract-boot one.iso new --dry-run"); data(planned)["creates_directory"] != true {
		t.Errorf("%+v", planned)
	}
	if _, err := os.Lstat("new"); err == nil {
		t.Error("the dry run made the folder")
	}
	write(t, "box/eltorito_img1_bios.img", "mine")
	providertest.Refuses(t, Provider, callOf(t, "extract-boot one.iso box"), contract.Verdict{Lead: client.CodeOutputExists, Exit: contract.ExitUsage}, "box")
}

// xorriso can leave an entry that the local folder no longer holds.
func TestUpdateRemoves(t *testing.T) {
	workspace(t)
	install(t, "")
	if err := os.RemoveAll("src/d"); err != nil {
		t.Fatal(err)
	}
	result(t, without("/d", "/d/b.txt"), nil)
	if out, _, _ := run(t, "update one.iso out src /"); data(out)["entries_removed"] != 2 {
		t.Errorf("%+v", out)
	}
	result(t, tree, nil)
	if out, v, _ := run(t, "update one.iso other src /"); v.Lead != contract.Runtime {
		t.Errorf("%+v %+v", v, out)
	}
}
