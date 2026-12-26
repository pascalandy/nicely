package veracrypt

import (
	"bytes"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/veracrypt/client"
)

func TestCreateVolume(t *testing.T) {
	inFolder(t)
	useFake(t, "")
	for size, want := range map[string]int64{"299008": 299_008, "292K": 299_008, "1m": 1 << 20, "1MiB": 1 << 20} {
		f := volumeFlags(flags{"size": size, "encryption": "serpent", "hash": "whirlpool", "dry-run": "true"})
		plan := done(t, "volume create", size+".hc", f)
		if _, err := os.Lstat(size + ".hc"); err == nil || plan["dry_run"] != true || plan["bytes"] != want || plan["pending_checks"] == nil {
			t.Fatalf("%s: %+v %v", size, plan, err)
		}
		delete(f, "dry-run")
		made := done(t, "volume create", size+".hc", f)
		info, err := os.Stat(size + ".hc")
		if err != nil || info.Size() != want || made["bytes"] != want || made["encryption"] != "serpent" || made["hash"] != "whirlpool" || made["output"] != size+".hc" {
			t.Fatalf("%s: %+v %v", size, made, err)
		}
	}
}

// TestArguments proves that each option reaches VeraCrypt, and that the password is only on stdin.
func TestArguments(t *testing.T) {
	inFolder(t)
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "wayland-1")
	t.Setenv("LANGUAGE", "fr")
	t.Setenv("XDG_CONFIG_HOME", "/preferences")
	const password = "mot de passe très long"
	write(t, "pw", password+"\r\n")
	useFake(t, "seen:"+t.TempDir()+"/seen")
	_, seen, _ := strings.Cut(os.Getenv("FAKE_VERACRYPT"), ":")
	done(t, "volume create", "new.hc", volumeFlags(nil))
	data, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	args, rest, _ := strings.Cut(string(data), "\nSTDIN ")
	lines := strings.Split(args, "\n")
	want := []string{"-t", "--non-interactive", "--create", "", "--size=299008", "--volume-type=normal", "--encryption=aes", "--hash=sha-512", "--filesystem=none", "--pim=0", "--keyfiles=", "", "--stdin"}
	if len(lines) != len(want) || !strings.HasPrefix(lines[11], "--random-source=/") || lines[3][0] != '/' {
		t.Fatalf("got %q", lines)
	}
	lines[3], lines[11] = "", ""
	stdin, environment, _ := strings.Cut(rest, "\n")
	if !slices.Equal(lines, want) || stdin != password || strings.Contains(args+environment, "mot de passe") {
		t.Fatalf("got %q, stdin %q", lines, stdin)
	}
	for _, name := range []string{"DISPLAY=", "WAYLAND_DISPLAY=", "LANGUAGE=", "XDG_CONFIG_HOME="} {
		if strings.Contains("\n"+environment, "\n"+name) {
			t.Errorf("%s reaches VeraCrypt", name)
		}
	}
	if !strings.Contains(environment, "HOME=/nonexistent\n") || !strings.Contains(environment, ".UTF-8\n") {
		t.Errorf("environment %q", environment)
	}
}

// VeraCrypt would drop "link/.." as text. The new file must land where the system puts it, and only the user can read it.
func TestPathsAndModes(t *testing.T) {
	inFolder(t)
	useFake(t, "")
	if err := os.MkdirAll("real/nested", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/nested", "link"); err != nil {
		t.Fatal(err)
	}
	defer syscall.Umask(syscall.Umask(0o022))
	for _, dry := range []string{"true", "false"} {
		for _, name := range []string{"link/../new", "-new", "with space, and comma"} {
			done(t, "volume create", name+".hc", volumeFlags(flags{"dry-run": dry}))
			done(t, "keyfile create", name+".key", flags{"dry-run": dry})
		}
	}
	for _, name := range []string{"real/new.hc", "real/new.key", "-new.hc", "-new.key", "with space, and comma.hc"} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", name, info, err)
		}
	}
	if old := syscall.Umask(0o022); old != 0o022 {
		t.Errorf("umask %o stays", old)
	}
}

func TestText(t *testing.T) {
	inFolder(t)
	useFake(t, "")
	for _, tc := range []struct {
		path, arg string
		flags     flags
		want      string
	}{
		{"volume create", "a.hc", volumeFlags(flags{"dry-run": "true"}), "Would create the volume \"a.hc\" (299 kB).\n"},
		{"volume create", "a.hc", volumeFlags(nil), "Created the volume \"a.hc\" (299 kB). It has no file system yet.\n"},
		{"keyfile create", "a.key", flags{"dry-run": "true"}, "Would create the keyfile \"a.key\" (128 B).\n"},
		{"keyfile create", "a.key", nil, "Created the keyfile \"a.key\" (128 B). Keep a copy: a lost keyfile cannot be made again.\n"},
		{"test", "", nil, "All the self-tests of VeraCrypt passed.\n"},
	} {
		var stdout bytes.Buffer
		call := newCall(t, tc.path, tc.arg, tc.flags)
		call.JSON, call.Stdout = false, &stdout
		if out := Provider.Handlers[call.Path](t.Context(), call); len(out.Errors) != 0 || stdout.String() != tc.want {
			t.Errorf("%s: %+v %q", tc.path, out.Errors, stdout.String())
		}
	}
}

// useReal runs a test against the installed VeraCrypt on throwaway files.
func useReal(t *testing.T) {
	t.Helper()
	if os.Getenv("NCLY_DISTILL_LIVE") != "1" {
		t.Skip("set NCLY_DISTILL_LIVE=1 to run the installed veracrypt")
	}
	if _, err := exec.LookPath("veracrypt"); err != nil {
		t.Fatal("veracrypt is not installed")
	}
	inFolder(t)
}

func TestRealFiles(t *testing.T) {
	useReal(t)
	write(t, "pw", strings.Repeat("é", 64))
	if err := os.MkdirAll("real/nested", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/nested", "link"); err != nil {
		t.Fatal(err)
	}
	done(t, "volume create", "link/../new.hc", volumeFlags(nil))
	done(t, "keyfile create", "one.key", nil)
	done(t, "keyfile create", "two.key", nil)
	done(t, "test", "", nil)
	if info, err := os.Stat("real/new.hc"); err != nil || info.Size() != client.MinSize || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	one, _ := os.ReadFile("one.key")
	two, _ := os.ReadFile("two.key")
	if len(one) != 128 || len(two) != 128 || bytes.Equal(one, two) {
		t.Fatal("the keyfiles are not two random files")
	}
}

// TestRealEncryption and TestRealHash prove that VeraCrypt knows each name of the manifest. It refuses an unknown one.
func TestRealEncryption(t *testing.T) {
	useReal(t)
	for _, name := range client.Encryptions {
		t.Run(name, func(t *testing.T) { done(t, "volume create", name+".hc", volumeFlags(flags{"encryption": name})) })
	}
}

func TestRealHash(t *testing.T) {
	useReal(t)
	for _, name := range client.Hashes {
		t.Run(name, func(t *testing.T) { done(t, "volume create", name+".hc", volumeFlags(flags{"hash": name})) })
	}
}
