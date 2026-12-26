package age

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/age/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRoundTrips(t *testing.T) {
	useFake(t, "")
	for name, content := range map[string]string{
		"small": "hello\n", "one chunk": strings.Repeat("x", 65536), "one byte more": strings.Repeat("x", 65537), "large": strings.Repeat("line\n", 40000),
	} {
		t.Run(name, func(t *testing.T) {
			inFolder(t, map[string]string{"in": content, "k": "key", "p": "a passphrase\n"})
			size := int64(len(content))
			done(t, "encrypt in a.age --recipient X25519 --identity k", map[string]any{"recipients": 2, "input_bytes": size, "armor": false, "post_quantum": false, "skipped_recipients": 0, "overwritten": false})
			done(t, "decrypt a.age a.txt --identity k", map[string]any{"recipients": 2, "output_bytes": size, "armor": false})
			done(t, "encrypt in b.age --recipient mlkem768x25519 --armor", map[string]any{"recipients": 1, "armor": true, "post_quantum": true})
			done(t, "decrypt b.age b.txt --identity k", map[string]any{"output_bytes": size, "armor": true, "post_quantum": true})
			done(t, "passphrase encrypt in c.age --passphrase-file p --work-factor 12", map[string]any{"work_factor": 12, "post_quantum": true, "input_bytes": size})
			done(t, "passphrase decrypt c.age c.txt --passphrase-file p", map[string]any{"work_factor": 12, "output_bytes": size})
			for _, copied := range []string{"a.txt", "b.txt", "c.txt"} {
				if read(t, copied) != content {
					t.Errorf("%s differs", copied)
				}
			}
		})
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"in": "hello\n", "k": "key", "p": "a\n", "old": "old"})
	done(t, "encrypt in a.age --identity k", nil)
	done(t, "passphrase encrypt in p.age --passphrase-file p", nil)
	before, _ := filepath.Glob("*")
	for _, line := range []string{
		"encrypt in new --identity k", "decrypt a.age new --identity k", "passphrase encrypt in new --passphrase-file p", "passphrase decrypt p.age new --passphrase-file p",
	} {
		done(t, line+" --dry-run", map[string]any{"dry_run": true, "overwrite": false, "input_bytes": int64(len(read(t, strings.Fields(strings.TrimPrefix(line, "passphrase "))[1])))})
		done(t, strings.Replace(line, "new", "old", 1)+" --dry-run --force", map[string]any{"overwrite": true})
	}
	if after, _ := filepath.Glob("*"); !slices.Equal(before, after) || read(t, "old") != "old" {
		t.Errorf("before %v, after %v", before, after)
	}
}

func TestSkippedKeysAreCounted(t *testing.T) {
	useFake(t, "skips")
	inFolder(t, map[string]string{"in": "hello\n", "k": "key"})
	for _, mode := range []string{" --dry-run", ""} {
		done(t, "encrypt in out --recipients-file k"+mode, map[string]any{"skipped_recipients": 1})
	}
}

// A tool that exits 0 with a short result must publish nothing.
func TestShortResults(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"in": "hello\n", "k": "key", "p": "a\n", "kept": "kept"})
	done(t, "encrypt in a.age --identity k", nil)
	useFake(t, "short")
	for _, line := range []string{
		"encrypt in out --identity k", "encrypt in out --identity k --armor", "decrypt a.age out --identity k", "passphrase encrypt in out --passphrase-file p",
		"encrypt in kept --identity k --force", "decrypt a.age kept --identity k --force", "decrypt a.age out --identity k --dry-run",
	} {
		refuses(t, line, contract.Runtime, contract.ExitRuntime)
	}
	useFake(t, "")
	write(t, map[string]string{"zero": ""})
	done(t, "encrypt zero z.age --identity k", nil)
	// Only a file with an empty content explains an empty result, and never an encryption.
	useFake(t, "nothing")
	for _, line := range []string{"encrypt in out --identity k", "encrypt z.age out --identity k", "passphrase encrypt in out --passphrase-file p", "decrypt a.age out --identity k"} {
		refuses(t, line, contract.Runtime, contract.ExitRuntime)
		refuses(t, line+" --dry-run", contract.Runtime, contract.ExitRuntime)
	}
	for _, behavior := range []string{"trailer", "banner"} {
		useFake(t, behavior)
		refuses(t, "encrypt in out --identity k --armor", contract.Runtime, contract.ExitRuntime)
	}
	useFake(t, "silent")
	refuses(t, "decrypt a.age out --identity k", contract.Runtime, contract.ExitRuntime)
	absent(t, "out")
	if read(t, "kept") != "kept" {
		t.Error("a failed run changed the file")
	}
}

func TestLateWriterIsKept(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"in": "hello\n", "k": "key"})
	done(t, "encrypt in a.age --identity k", nil)
	for _, line := range []string{"encrypt in out --identity k", "decrypt a.age out --identity k"} {
		for _, before := range []string{"", "old"} {
			_ = os.Remove("out")
			if before != "" {
				write(t, map[string]string{"out": before})
			}
			time.Sleep(20 * time.Millisecond) // The change time of a file has steps of some milliseconds.
			useFake(t, "late:out")
			refuses(t, line+" --force", client.CodeOutputConflict, contract.ExitRuntime)
			if read(t, "out") != "LATE" {
				t.Errorf("%s: the late file is gone", line)
			}
		}
		_ = os.Remove("out")
		refuses(t, line, contract.ConfirmationRequired, contract.ExitUsage)
	}
}

func TestModesAndPaths(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"in": "hello\n", "-k": "key", "-in": "dash", "real/nested/x": ""})
	if err := os.Symlink("real/nested", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod("in", 0o644); err != nil {
		t.Fatal(err)
	}
	defer syscall.Umask(syscall.Umask(0o022))
	mode := func(path string, want os.FileMode) {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v %v, want %o", path, info, err, want)
		}
	}
	done(t, "encrypt in open --identity -k", nil)
	mode("open", 0o644)
	syscall.Umask(0o077)
	done(t, "encrypt in closed --identity -k", nil)
	done(t, "decrypt open clear --identity -k", nil)
	mode("closed", 0o600)
	mode("clear", 0o600)
	done(t, "encrypt in open --identity -k --force", map[string]any{"overwritten": true})
	mode("open", 0o644)
	for _, dry := range []string{" --dry-run", ""} {
		done(t, "encrypt -in link/../out --identity -k"+dry, nil)
	}
	for _, dry := range []string{" --dry-run", ""} {
		done(t, "decrypt link/../out -out --identity -k"+dry, nil)
	}
	if read(t, "-out") != "dash" {
		t.Error("the content differs")
	}
	absent(t, "out")
}
