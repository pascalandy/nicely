package live

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/testutil"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// The list is part of what a proof trusts, so this test names it. No plan can show another folder of /etc.
func TestSettingsDirs(t *testing.T) {
	if !slices.Equal(settingsDirs, []string{"/etc/java-openjdk"}) || settingsOwner != 0 {
		t.Fatalf("settings %q of user %d", settingsDirs, settingsOwner)
	}
	for _, dir := range []string{"/etc", "/etc/", "/etc/passwd", "/etc/java-openjdk/", "/etc/java-openjdk/..", "/etc/java-openjdk/../ssl", "/etc/ssl", "/home", "/", "", "etc/java-openjdk"} {
		if _, err := settingsOf(Plan{Settings: []string{dir}}); err == nil || !strings.Contains(err.Error(), "a plan can name once") {
			t.Errorf("%q must fail on its name: %v", dir, err)
		}
	}
}

// fakeSettings puts a folder of the test in place of the real one.
func fakeSettings(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(testutil.TempDir(t), "java")
	put(t, filepath.Join(dir, "security/java.security"), "rule")
	dirs, owner := settingsDirs, settingsOwner
	settingsDirs, settingsOwner = []string{dir}, uint32(os.Getuid())
	t.Cleanup(func() { settingsDirs, settingsOwner = dirs, owner })
	return dir
}

func TestSettingsFingerprint(t *testing.T) {
	dir := fakeSettings(t)
	p := Plan{Settings: []string{dir}, Fixtures: map[string][]byte{"a": {1}}}
	before, err := inputsOf(p)
	must(t, err)
	if len(before) != 2 || !digest.MatchString(before[dir]) {
		t.Fatalf("inputs %v", before)
	}
	must(t, inputsUnchanged(p, before))
	file := filepath.Join(dir, "security/java.security")
	for name, change := range map[string]func(){
		"other bytes":  func() { put(t, file, "other") },
		"another file": func() { put(t, filepath.Join(dir, "more"), "rule") },
		"a new folder": func() { must(t, os.Mkdir(filepath.Join(dir, "empty"), 0o700)) },
		"another name": func() { must(t, os.Rename(file, file+"2")) },
		"a moved file": func() { must(t, os.Rename(file, filepath.Join(dir, "java.security"))) },
	} {
		change()
		if inputsUnchanged(p, before) == nil {
			t.Errorf("%s: kept the same fingerprint", name)
		}
		must(t, os.RemoveAll(dir))
		put(t, file, "rule")
		must(t, inputsUnchanged(p, before))
	}
	if _, err := settingsOf(Plan{Settings: []string{dir, dir}}); err == nil {
		t.Error("accepted the same settings twice")
	}
	for name, spoil := range map[string]func(){
		"a link":              func() { must(t, os.Symlink("/etc/passwd", filepath.Join(dir, "link"))) },
		"a pipe":              func() { must(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600)) },
		"a file for everyone": func() { must(t, os.Chmod(file, 0o666)) },
		"a folder for others": func() { must(t, os.Chmod(filepath.Dir(file), 0o770)) },
		"another owner":       func() { settingsOwner++ },
		"no folder":           func() { must(t, os.RemoveAll(dir)) },
		"a file as the folder": func() {
			must(t, os.RemoveAll(dir))
			put(t, dir, "rule")
		},
		"a link as the folder": func() {
			must(t, os.Rename(dir, dir+"-real"))
			must(t, os.Symlink(dir+"-real", dir))
		},
	} {
		spoil()
		if _, err := settingsOf(p); err == nil {
			t.Errorf("accepted %s", name)
		}
		settingsOwner = uint32(os.Getuid())
		must(t, os.RemoveAll(dir))
		must(t, os.RemoveAll(dir+"-real"))
		put(t, file, "rule")
	}
}

// The program reads the settings and cannot change them. The rest of /etc stays absent.
func TestSettingsSandbox(t *testing.T) {
	needSandbox(t)
	dir, stage := fakeSettings(t), t.TempDir()
	file := filepath.Join(dir, "security/java.security")
	put(t, filepath.Join(stage, "providers/mytool/manifest.toml"), "[programs.tool]\nversion = '1'\n")
	program := filepath.Join(stage, "tool")
	put(t, program, "#!/bin/sh\ncd '"+dir+"' || exit 4\n[ \"$(cat security/java.security)\" = rule ] || exit 5\n"+
		"{ echo x > security/java.security; } 2>/dev/null && exit 6\n{ echo x > new; } 2>/dev/null && exit 7\n"+
		"rm -f security/java.security 2>/dev/null; mv security moved 2>/dev/null; chmod 777 . 2>/dev/null\n"+
		"{ echo x > /etc/new; } 2>/dev/null && exit 9\nmv /etc /moved 2>/dev/null && exit 10\nrm -f /etc/passwd 2>/dev/null; [ -e /etc/passwd ] || exit 11\n"+
		"[ \"$(ls /etc | grep -c -v -e '^passwd$' -e '^ld.so.cache$')\" = 0 ] || exit 8\necho tool 1.2.3\n")
	must(t, os.Chmod(program, 0o700))
	w, err := workspace.Create(testutil.TempDir(t), "first")
	must(t, err)
	b := Binding{Tool: "mytool", Executable: "tool", Version: "1.2.3"}
	before, err := settingsOf(Plan{Settings: []string{dir}})
	must(t, err)
	must(t, checkVersion(t.Context(), w, b, stage, program, dir))
	if checkVersion(t.Context(), w, b, stage, program) == nil {
		t.Error("the program read settings that the plan does not name")
	}
	must(t, inputsUnchanged(Plan{Settings: []string{dir}}, before))
	if data, err := os.ReadFile(file); err != nil || string(data) != "rule" {
		t.Errorf("the program changed the settings: %q, %v", data, err)
	}
}
