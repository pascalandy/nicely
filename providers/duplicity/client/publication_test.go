package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestRepositoryAfterConfirmation(t *testing.T) {
	for _, change := range []string{"empty", "valid replacement", "empty in place", "invalid entry", "edited volume"} {
		t.Run(change, func(t *testing.T) {
			call, manifest, dir := fakeClientCall(t, "echo 'Duplicity backup complete.'")
			p, err := Prepare(call)
			if err != nil {
				t.Fatal(err)
			}
			volume := filepath.Join(p.Repository, "duplicity-test")
			switch change {
			case "empty", "valid replacement":
				if err = os.Rename(p.Repository, filepath.Join(dir, "saved")); err == nil {
					err = os.Mkdir(p.Repository, 0o700)
				}
				if err == nil && change == "valid replacement" {
					err = os.WriteFile(volume, []byte("fixture"), 0o600)
				}
			case "empty in place":
				err = os.Rename(volume, filepath.Join(dir, "saved"))
			case "invalid entry":
				err = os.WriteFile(filepath.Join(p.Repository, "foreign"), nil, 0o600)
			case "edited volume":
				err = os.WriteFile(volume, []byte("changed contents"), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			tool := Client{Manifest: manifest}
			_, bad, err := tool.Run(t.Context(), call, p)
			if !errors.Is(err, ErrInvalid) || bad != nil {
				t.Fatalf("changed repository accepted: error %v, outcome %+v", err, bad)
			}
			if data, err := os.ReadFile(filepath.Join(p.Output, "sentinel")); err != nil || string(data) != "original" {
				t.Fatalf("destination changed: %q %v", data, err)
			}
		})
	}
}

func TestLastCheckBeforePublication(t *testing.T) {
	for _, event := range []string{"cancel", "redirect"} {
		t.Run(event, func(t *testing.T) {
			call, _, dir := fakeClientCall(t, "exit 1")
			alias := filepath.Join(t.TempDir(), "alias")
			if err := os.Symlink(dir, alias); err != nil {
				t.Fatal(err)
			}
			call.Args[1] = filepath.Join(alias, "dest")
			p, err := Prepare(call)
			if err != nil {
				t.Fatal(err)
			}
			ctx, err := platform.PrepareOutputs(t.Context(), nil, call.Args[1])
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			inspected, moved := false, false
			inspect := func(path string, before map[string]treeEntry) bool {
				if !treeUnchanged(path, before) {
					t.Fatal("unexpected initial change")
				}
				inspected = true
				if event == "cancel" {
					cancel()
				} else {
					if err := os.Remove(alias); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(t.TempDir(), alias); err != nil {
						t.Fatal(err)
					}
				}
				return true
			}
			tool := Client{renameFn: func(_, _ string) error {
				moved = true
				return fs.ErrPermission
			}}
			want := ErrOccupied
			if event == "cancel" {
				want = context.Canceled
			}
			w, err := newWorkspace(dir, p.Output)
			if err != nil {
				t.Fatal(err)
			}
			defer w.close()
			err = tool.publish(ctx, w, p, inspect)
			if !inspected || moved || !errors.Is(err, want) {
				t.Fatalf("inspected=%t moved=%t error=%v, want %v before any move", inspected, moved, err, want)
			}
		})
	}
}
