package xorriso

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestReads(t *testing.T) {
	workspace(t)
	install(t, "")
	for _, tc := range []struct {
		line string
		want fields
	}{
		{"info one.iso", fields{"volume_id": "ONE", "entries": 5, "session_count": 1, "created": "2026-01-02T03:04:05Z"}},
		{"list one.iso", fields{"entry_count": 5, "content_bytes": int64(9)}},
		{"usage one.iso", fields{"total_bytes": int64(12288), "row_count": 2}},
		{"boot-records one.iso", fields{"bootable": false, "boot_image_count": 0}},
		{"system-area one.iso", fields{"present": false, "partitions": 0}},
		{"check one.iso", fields{"healthy": true, "good_blocks": int64(20), "checksums_matched": 1}},
		{"check cut.iso", fields{"healthy": false, "missing_blocks": int64(1)}},
		{"verify-files one.iso", fields{"recorded": true, "matches": true, "mismatch_count": 0}},
		{"compare one.iso src", fields{"identical": true, "same_content": true}},
		{"attributes one.iso /a.txt", fields{"acl_count": 1, "xattr_count": 1, "chattr": "a", "project": int64(42), "filter_count": 1}},
		{"mount-command one.iso /mnt/x", fields{"command": "mount -t iso9660 -o loop,ro 'one.iso' '/mnt/x'", "mounted": false}},
	} {
		out, _, text := run(t, tc.line)
		if len(out.Errors) != 0 || text == "" {
			t.Errorf("%s: %+v %q", tc.line, out, text)
		}
		for key, want := range tc.want {
			if got := data(out)[key]; got != want {
				t.Errorf("%s: %s is %v, want %v", tc.line, key, got, want)
			}
		}
	}
}

func TestReports(t *testing.T) {
	workspace(t)
	install(t, "")
	image(t, "old", tree, map[string]string{
		"-check_md5_r": "MD5 MISMATCH: '/a.txt'\nMismatch detected between file contents and MD5 checksums.\n",
		"-check_media": "Media region :  0 ,  20 , - unreadable\nMedia region :  20 ,  5 , 0 untested\nMD5 tag range:  0 ,  18 , 0 md5_mismatch\n",
		"-compare_r":   "- '/x/src/a.txt' (DISK) : st_mode  :  0000600  <>  0000644\n- '/x/src/a.txt' (DISK) : st_ctime :  a  <>  b      diff= 4 s\nDifferences detected.\n",
	})
	if out, _, _ := run(t, "verify-files one.iso"); data(out)["matches"] != false || data(out)["mismatch_count"] != 1 {
		t.Errorf("%+v", out)
	}
	if out, _, _ := run(t, "check one.iso"); data(out)["bad_blocks"] != int64(20) || data(out)["checksums_failed"] != 1 || data(out)["untested_blocks"] != int64(5) {
		t.Errorf("%+v", out)
	}
	if out, _, _ := run(t, "compare one.iso src"); data(out)["same_content"] != true || data(out)["difference_count"] != 1 {
		t.Errorf("%+v", out)
	}
	image(t, "old", tree, map[string]string{
		"-check_md5_r": "Not a single file with MD5 checksum was found. (There is no MD5 checksum array loaded.)\n",
		"-compare_r":   "? '/x/src/b' (DISK) : cannot lstat() : No such file or directory\n? '/new'  (ISO) : cannot find this file in ISO image\nDifferences detected.\n",
	})
	if out, _, _ := run(t, "verify-files one.iso"); data(out)["recorded"] != false || data(out)["matches"] != false {
		t.Errorf("%+v", out)
	}
	if out, _, _ := run(t, "compare one.iso src"); data(out)["same_content"] != false || data(out)["difference_count"] != 2 {
		t.Errorf("%+v", out)
	}
}

// Another form of a report is a failure, and never an empty answer.
func TestDrift(t *testing.T) {
	workspace(t)
	install(t, "")
	for report, line := range map[string]string{
		"lsdl": "list one.iso", "show_time": "info one.iso", "report_lba": "info one.iso", "-toc": "info one.iso", "names": "list one.iso",
		"-du": "usage one.iso", "-check_media": "check one.iso", "-check_md5_r": "verify-files one.iso", "-compare_r": "compare one.iso src",
		"-get_projid": "attributes one.iso /a.txt", "-mount_cmd": "mount-command one.iso /mnt/x",
	} {
		image(t, "old", tree, map[string]string{report: "new form\n"})
		if _, v, _ := run(t, line); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Errorf("%s: %+v", report, v)
		}
	}
}
