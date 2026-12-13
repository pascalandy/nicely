package access

import (
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func workspace(t *testing.T) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func TestConsentBeforeEffects(t *testing.T) {
	var calls atomic.Int32
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer service.Close()

	for _, tc := range []struct {
		name    string
		grants  Grants
		allowed Action
		reads   int32
		writes  int
	}{
		{"dependencies", Grants{Dependencies: true}, InstallDependency, 0, 1},
		{"none", Grants{}, "", 0, 0},
		{"free-read", Grants{ProductionRead: service.URL}, ReadProduction, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := workspace(t)
			before := calls.Load()
			for _, action := range []Action{InstallDependency, ReadProduction, WriteProduction, PaidCall, InstallPermanent, Publish} {
				r := Request{Action: action, Target: service.URL, Workspace: root}
				local := action == InstallDependency || action == InstallPermanent
				if local {
					r.Target = string(action)
				}
				err := tc.grants.Run(r, func() error {
					if local {
						return root.WriteFile(r.Target, []byte("fixture"), 0o600)
					}
					response, err := service.Client().Get(r.Target)
					if err != nil {
						return err
					}
					return response.Body.Close()
				})
				if action == tc.allowed {
					if err != nil {
						t.Fatalf("%s: %v", action, err)
					}
				} else {
					_ = requireBlock(t, err, action)
				}
			}
			files, err := os.ReadDir(root.Name())
			if err != nil {
				t.Fatal(err)
			}
			if got := calls.Load() - before; got != tc.reads || len(files) != tc.writes {
				t.Fatalf("got %d requests and %d writes, want %d and %d", got, len(files), tc.reads, tc.writes)
			}
		})
	}
}

func requireBlock(t *testing.T, err error, action Action) *Block {
	t.Helper()
	var b *Block
	if !errors.As(err, &b) || b == nil || b.Action != action || b.Obstacle == "" || b.Actor == "" || b.Fix == "" {
		t.Fatalf("expected actionable refusal for %s, got %v", action, err)
	}
	return b
}

func TestGrantsCannotChangeScope(t *testing.T) {
	g := Grants{Dependencies: true, ProductionRead: "https://example.com", PermanentInstall: "/approved/bin", Publication: "registry"}
	root := workspace(t)
	if err := root.Symlink(t.TempDir(), "outside"); err != nil {
		t.Fatal(err)
	}
	for _, r := range []Request{
		{Action: ReadProduction, Target: "https://example.com.invalid"},
		{Action: InstallPermanent, Target: g.PermanentInstall},
		{Action: Publish, Target: g.Publication},
		{Action: InstallPermanent, Target: g.Publication, VerifiedDelivery: true},
		{Action: Publish, Target: g.PermanentInstall, VerifiedDelivery: true},
		{Action: InstallDependency, Workspace: root, Target: "../shared"},
		{Action: InstallDependency, Workspace: root, Target: "outside/bin"},
		{Action: Scratch, Workspace: root, Target: "outside"},
		{Action: Scratch, Target: "bin"},
		{Action: Action("unknown")},
	} {
		_ = requireBlock(t, g.Run(r, func() error { t.Fatal("effect before refusal"); return nil }), r.Action)
	}
	for _, action := range []Action{GrantKey, Login, Sudo, WriteProduction, PaidCall} {
		b := requireBlock(t, g.Check(Request{Action: action, Target: g.ProductionRead, VerifiedDelivery: true}), action)
		if b.Actor != "human" {
			t.Fatal(b)
		}
	}
	for _, r := range []Request{
		{Action: InstallPermanent, Target: g.PermanentInstall, VerifiedDelivery: true},
		{Action: Publish, Target: g.Publication, VerifiedDelivery: true},
	} {
		if b := g.Check(r); b != nil {
			t.Error(b)
		}
	}
	if b := (Grants{}).Check(Request{Action: ReadProduction}); b == nil {
		t.Fatal("empty target allowed")
	}
}

func TestProgramAndFixtureAreSeparate(t *testing.T) {
	root := workspace(t)
	if err := root.WriteFile("tool", []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("model", []byte("model"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := Program{Path: filepath.Join(root.Name(), "tool"), Fix: "supply the example executable"}
	r := Request{Action: Scratch, Target: "result", Workspace: root, Programs: []Program{p}, Fixtures: []string{"model"}}
	if b := (Grants{}).Check(r); b != nil {
		t.Fatal(b)
	}
	never := func() error { t.Fatal("unexpected download, installation or job"); return nil }
	if err := root.Chmod("model", 0); err != nil {
		t.Fatal(err)
	}
	_ = requireBlock(t, (Grants{}).Run(r, never), Scratch)
	if err := root.Remove("model"); err != nil {
		t.Fatal(err)
	}
	b := requireBlock(t, (Grants{Dependencies: true}).Run(r, never), Scratch)
	if b.Actor != "fixture-owner" || b.Obstacle != "missing-fixture" || b.Requirement != "model" {
		t.Fatal(b)
	}
	r.Fixtures = nil
	if err := root.Remove("tool"); err != nil {
		t.Fatal(err)
	}
	for allow, actor := range map[bool]string{false: "human", true: "agent"} {
		b = requireBlock(t, (Grants{Dependencies: allow}).Run(r, never), Scratch)
		if b.Actor != actor || b.Obstacle != "missing-program" || b.Fix != p.Fix {
			t.Fatal(b)
		}
	}
}

func TestUnavailableDisplay(t *testing.T) {
	root := workspace(t)
	// A long TMPDIR can exceed the Unix socket address limit on macOS.
	t.Chdir(root.Name())
	socket, err := net.Listen("unix", "X99")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = socket.Close() }()
	available := func(display string) (bool, error) {
		_, err := root.Stat("X" + display[1:])
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return err == nil, err
	}
	display, err := UnavailableDisplay([]string{":99", ":100"}, available)
	if err != nil || display != ":100" {
		t.Fatalf("display %q, %v", display, err)
	}
	_, err = UnavailableDisplay([]string{":99"}, available)
	if b := requireBlock(t, err, Scratch); b.Actor != "agent" {
		t.Fatal(b)
	}
	unknown := func(string) (bool, error) { return false, fs.ErrPermission }
	if _, err := UnavailableDisplay([]string{":101"}, unknown); err == nil {
		t.Fatal("treated failed probe as absent")
	}
}
