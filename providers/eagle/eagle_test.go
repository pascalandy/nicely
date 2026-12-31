package eagle

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func isolateEnv(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("EAGLE_API_TOKEN", "")
	t.Setenv("LM_STUDIO_API_TOKEN", "")
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.AuditManifest(m); err != nil {
		t.Fatal(err)
	}
}

func TestStatusOfflineAndLive(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)

	var stdout bytes.Buffer
	out := handleStatus(t.Context(), provider.Call{
		Path:    "eagle status",
		Flags:   map[string]string{},
		Stdout:  &stdout,
		Printer: printer,
	})
	if len(out.Errors) != 0 || out.HumanNeeded {
		t.Fatalf("offline status failed: %+v", out)
	}
	if !strings.Contains(stdout.String(), "eagle.config") {
		t.Fatalf("expected config check output, got %q", stdout.String())
	}

	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	cfgDir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "nicely")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfgText := fmt.Sprintf("[eagle]\nurl = %q\nlm_url = %q\n", srv.EagleServer.URL, srv.LMServer.URL)
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte(cfgText), 0o600); err != nil {
		t.Fatal(err)
	}

	liveOut := handleStatus(t.Context(), provider.Call{
		Path:    "eagle status",
		Flags:   map[string]string{"live": "true"},
		JSON:    true,
		Printer: printer,
	})
	if len(liveOut.Errors) != 0 || liveOut.HumanNeeded {
		t.Fatalf("live status failed: %+v", liveOut)
	}
	report, ok := liveOut.Data.(statusReport)
	if !ok || len(report.Checks) != 3 {
		t.Fatalf("unexpected live report: %#v", liveOut.Data)
	}

	srv.Close()
	failOut := handleStatus(t.Context(), provider.Call{
		Path:    "eagle status",
		Flags:   map[string]string{"live": "true", "timeout": "2s"},
		JSON:    true,
		Printer: printer,
	})
	if !failOut.HumanNeeded {
		t.Fatalf("expected HumanNeeded=true when servers are down: %+v", failOut)
	}
}

func TestFoldersAndAmbiguityRefusal(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{
		{
			ID: "F_ROOT_A", Name: "Photos", ImageCount: 1, DescendantImageCount: 3,
			Children: []client.EagleFolder{{ID: "F_DUP_1", Name: "Trips", ImageCount: 2, DescendantImageCount: 2}},
		},
		{
			ID: "F_ROOT_B", Name: "Archive", ImageCount: 0, DescendantImageCount: 1,
			Children: []client.EagleFolder{{ID: "F_DUP_2", Name: "Trips", ImageCount: 1, DescendantImageCount: 1}},
		},
	}

	var stdout bytes.Buffer
	out := handleFolders(t.Context(), provider.Call{
		Path:    "eagle folders",
		Flags:   map[string]string{"eagle-url": srv.EagleServer.URL},
		Stdout:  &stdout,
		Printer: printer,
	})
	if len(out.Errors) != 0 {
		t.Fatalf("folders failed: %+v", out.Errors)
	}
	ans := out.Data.(foldersAnswer)
	if ans.TotalFolders != 4 {
		t.Fatalf("got %d folders, want 4", ans.TotalFolders)
	}
	if !strings.Contains(stdout.String(), "duplicate name") {
		t.Fatalf("expected duplicate name marker in output, got %q", stdout.String())
	}

	m, _ := contract.ParseManifest(manifest, "")
	reg := m.Registry()

	ambigCall := provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder":    "Trips",
			"tag":       "ai-described",
			"model":     "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL,
			"lm-url":    srv.LMServer.URL,
		},
		JSON:    true,
		Printer: printer,
	}
	providertest.Refuses(t, Provider, ambigCall, contract.Verdict{Lead: codeFolderAmbiguous, Exit: contract.ExitUsage}, srv.LibraryPath)

	missingCall := ambigCall
	missingCall.Flags = map[string]string{
		"folder":    "DoesNotExist",
		"tag":       "ai-described",
		"model":     "qwen/qwen4-35b-a3b",
		"eagle-url": srv.EagleServer.URL,
		"lm-url":    srv.LMServer.URL,
	}
	providertest.Refuses(t, Provider, missingCall, contract.Verdict{Lead: codeFolderNotFound, Exit: contract.ExitUsage}, srv.LibraryPath)

	okCall := ambigCall
	okCall.Flags = map[string]string{
		"folder":    "Photos/Trips",
		"tag":       "ai-described",
		"model":     "qwen/qwen4-35b-a3b",
		"dry-run":   "true",
		"eagle-url": srv.EagleServer.URL,
		"lm-url":    srv.LMServer.URL,
	}
	dryOut := handleDescribe(t.Context(), okCall)
	if v := reg.Decide(dryOut); v.Exit != contract.ExitOK {
		t.Fatalf("dry run by slash path failed: %+v %+v", v, dryOut.Errors)
	}
	dryAns := dryOut.Data.(describeDryRunAnswer)
	if dryAns.Folder.ID != "F_DUP_1" || dryAns.Folder.Path != "Photos/Trips" {
		t.Fatalf("unexpected resolved folder: %+v", dryAns.Folder)
	}
}

func TestSubfoldersDefaultVsOptInAndDedup(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{
		ID: "F_PARENT", Name: "Library", ImageCount: 1, DescendantImageCount: 3,
		Children: []client.EagleFolder{{ID: "F_CHILD", Name: "Sub", ImageCount: 2, DescendantImageCount: 2}},
	}}
	_ = srv.AddItem(client.EagleItem{ID: "I1", Name: "root_img", Ext: "png", Folders: []string{"F_PARENT"}}, 4, "https://example.com/1", 64, 64, false)
	_ = srv.AddItem(client.EagleItem{ID: "I2", Name: "child_img", Ext: "png", Folders: []string{"F_CHILD"}}, 5, "https://example.com/2", 64, 64, false)
	_ = srv.AddItem(client.EagleItem{ID: "I3", Name: "shared_img", Ext: "png", Folders: []string{"F_PARENT", "F_CHILD"}}, 3, "https://example.com/3", 64, 64, false)

	directOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Library", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"dry-run": "true", "eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(directOut.Errors) != 0 {
		t.Fatalf("direct dry-run failed: %+v", directOut.Errors)
	}
	directAns := directOut.Data.(describeDryRunAnswer)
	if directAns.Folder.FolderCount != 1 || directAns.Counts.Total != 2 || directAns.Counts.ToDescribe != 2 {
		t.Fatalf("unexpected direct counts: %+v", directAns)
	}

	recOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Library", "include-subfolders": "true", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(recOut.Errors) != 0 {
		t.Fatalf("recursive run failed: %+v", recOut.Errors)
	}
	runAns := recOut.Data.(batch.RunResult)
	if runAns.Folder.FolderCount != 2 || runAns.Counts.Total != 3 || runAns.Counts.Described != 3 {
		t.Fatalf("unexpected recursive run result: %+v", runAns)
	}
	if srv.LastGetFieldsBugHit {
		t.Fatal("client hit Eagle GET fields bug")
	}
	for _, id := range []string{"I1", "I2", "I3"} {
		rec, _ := srv.SnapshotItem(id)
		if rec.UpdateCount != 1 || !slices.Contains(rec.Item.Tags, "ai-described") {
			t.Fatalf("item %s not updated exactly once: %+v", id, rec)
		}
	}
}
