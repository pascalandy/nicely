package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
	"golang.org/x/sys/unix"
)

func fakeClientCall(t *testing.T, script string) (provider.Call, []byte, string) {
	t.Helper()
	manifest, err := os.ReadFile("../manifest.toml")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	fake := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'duplicity 3.2.2'; exit 0; fi\n" + script
	if err := os.WriteFile(filepath.Join(bin, "duplicity"), []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "gpg"), []byte("#!/bin/sh\necho 'gpg (GnuPG) 2.4.9'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "duplicity-test"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "dest")
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "sentinel"), []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.Call{
		Path:  "duplicity cleanup",
		Args:  []string{repo, out},
		Flags: map[string]string{"force": "true"},
	}, manifest, dir
}

func TestPublishRollbackSucceedsCleansWorkAndRestoresOutput(t *testing.T) {
	call, manifest, dir := fakeClientCall(t, "echo 'Duplicity backup complete.'")
	p, err := Prepare(call)
	if err != nil {
		t.Fatal(err)
	}
	pubErr := errors.New("injected publish failure")
	calls := 0
	tool := Client{
		Manifest: manifest,
		renameFn: func(oldpath, newpath string) error {
			calls++
			if calls == 2 {
				return pubErr
			}
			return unix.Rename(oldpath, newpath)
		},
	}
	_, bad, err := tool.Run(t.Context(), call, p)
	if bad != nil {
		t.Fatalf("unexpected outcome: %+v", bad)
	}
	if !errors.Is(err, pubErr) {
		t.Fatalf("expected %v, got %v", pubErr, err)
	}
	var recovery *RecoveryError
	if errors.As(err, &recovery) {
		t.Fatalf("expected normal error when rollback succeeded, got %+v", recovery)
	}
	data, err := os.ReadFile(filepath.Join(p.Output, "sentinel"))
	if err != nil || string(data) != "original" {
		t.Fatalf("original destination must remain intact, got %q %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".ncly-duplicity-") {
			t.Fatalf("work directory should be cleaned up on successful rollback, found %s", e.Name())
		}
	}
}

func TestPublishRollbackFailsPreservesBackupOnDisk(t *testing.T) {
	call, manifest, _ := fakeClientCall(t, "echo 'Duplicity backup complete.'")
	p, err := Prepare(call)
	if err != nil {
		t.Fatal(err)
	}
	pubErr := errors.New("injected publish failure")
	rbErr := errors.New("injected rollback failure")
	calls := 0
	tool := Client{
		Manifest: manifest,
		renameFn: func(oldpath, newpath string) error {
			calls++
			switch calls {
			case 2:
				return pubErr
			case 3:
				return rbErr
			default:
				return unix.Rename(oldpath, newpath)
			}
		},
	}
	_, bad, err := tool.Run(t.Context(), call, p)
	if bad != nil {
		t.Fatalf("unexpected outcome: %+v", bad)
	}
	var recovery *RecoveryError
	if !errors.As(err, &recovery) {
		t.Fatalf("expected *RecoveryError, got %T %v", err, err)
	}
	if !errors.Is(err, pubErr) || !errors.Is(err, rbErr) {
		t.Fatalf("RecoveryError should wrap both publish and rollback errors: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(recovery.Backup, "sentinel"))
	if err != nil || string(data) != "original" {
		t.Fatalf("parked backup must remain intact on disk at %s: %q %v", recovery.Backup, data, err)
	}
	workDir := filepath.Dir(recovery.Backup)
	entries, err := os.ReadDir(workDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "old" {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("expected only parked old backup in %s, got %v", workDir, names)
	}
}

func TestPrepareRefusesSpecialFileInDestination(t *testing.T) {
	call, _, _ := fakeClientCall(t, "echo 'Duplicity backup complete.'")
	fifo := filepath.Join(call.Args[1], "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(call); !errors.Is(err, ErrOccupied) {
		t.Fatalf("expected ErrOccupied for destination containing FIFO, got %v", err)
	}
}
