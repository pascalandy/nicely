package eagle

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestAlreadyDescribedDefaultVsReplaceAndTagPreservation(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Album", ImageCount: 5, DescendantImageCount: 5}}

	_ = srv.AddItem(client.EagleItem{ID: "NEW1", Name: "fresh", Ext: "png", Tags: []string{"travel", "summer"}, Folders: []string{"F1"}}, 5, "https://example.com/a", 2400, 1200, false)
	_ = srv.AddItem(client.EagleItem{ID: "OLD1", Name: "described", Ext: "png", Annotation: "Existing user note.", Tags: []string{"keep"}, Folders: []string{"F1"}}, 4, "https://example.com/b", 128, 128, false)
	_ = srv.AddItem(client.EagleItem{ID: "TAG1", Name: "tagged", Ext: "png", Annotation: "Already done.", Tags: []string{"keep", "ai-described"}, Folders: []string{"F1"}}, 3, "", 128, 128, false)
	_ = srv.AddItem(client.EagleItem{ID: "RAW1", Name: "camera", Ext: "heic", Folders: []string{"F1"}}, 0, "", 300, 200, true)
	_ = srv.AddItem(client.EagleItem{ID: "VID1", Name: "clip", Ext: "mp4", Folders: []string{"F1"}}, 0, "", 0, 0, false)

	srv.OnChatStart = func(callIndex int, _ eaglefake.ChatCall) {
		if callIndex == 0 {
			srv.MutateItem("NEW1", func(rec *eaglefake.ItemRecord) {
				if !slices.Contains(rec.Item.Tags, "added-concurrently") {
					rec.Item.Tags = append(rec.Item.Tags, "added-concurrently")
				}
			})
		}
	}
	srv.LeakThinkItem["call:0"] = true

	promptFile := filepath.Join(t.TempDir(), "prompt.txt")
	frPrompt := "Décris l'image en français canadien, en 2 ou 3 phrases factuelles."
	if err := os.WriteFile(promptFile, []byte(frPrompt), 0o600); err != nil {
		t.Fatal(err)
	}

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Album", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"prompt-file": promptFile, "max-image-dim": "1024",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 0 {
		t.Fatalf("default run failed: %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.Counts.Described != 2 || res.Counts.AlreadyDescribed != 1 || res.Counts.AlreadyTagged != 1 || res.Counts.Unsupported != 1 {
		t.Fatalf("unexpected default counts: %+v", res.Counts)
	}

	newRec, _ := srv.SnapshotItem("NEW1")
	if newRec.UpdateCount != 1 {
		t.Fatalf("NEW1 update count = %d, want 1", newRec.UpdateCount)
	}
	if !slices.Equal(newRec.Item.Tags, []string{"travel", "summer", "added-concurrently", "ai-described"}) {
		t.Fatalf("NEW1 tags = %v", newRec.Item.Tags)
	}
	if newRec.Star != 5 || newRec.URL != "https://example.com/a" {
		t.Fatalf("NEW1 lost untouched metadata: star=%d url=%q", newRec.Star, newRec.URL)
	}
	if strings.Contains(newRec.Item.Annotation, "<think>") {
		t.Fatalf("leaked think tag entered annotation: %q", newRec.Item.Annotation)
	}

	chats := srv.RecordedChats()
	if len(chats) != 2 {
		t.Fatalf("chat calls = %d, want 2", len(chats))
	}
	if chats[0].DecodedWidth != 1024 || chats[0].DecodedHeight != 512 {
		t.Fatalf("expected downscaled 1024x512, got %dx%d", chats[0].DecodedWidth, chats[0].DecodedHeight)
	}
	if chats[0].Store == nil || *chats[0].Store {
		t.Fatalf("expected store=false, got %v", chats[0].Store)
	}
	if chats[0].Reasoning != "off" || chats[0].SystemPrompt != frPrompt {
		t.Fatalf("unexpected chat params: reasoning=%q prompt=%q", chats[0].Reasoning, chats[0].SystemPrompt)
	}

	oldRec, _ := srv.SnapshotItem("OLD1")
	if oldRec.Item.Annotation != "Existing user note." || slices.Contains(oldRec.Item.Tags, "ai-described") || oldRec.UpdateCount != 0 {
		t.Fatalf("OLD1 was modified in default mode: %+v", oldRec)
	}

	srv.OnChatStart = nil
	refuseOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Album", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"replace-existing": "true", "eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(refuseOut.Errors) != 1 || refuseOut.Errors[0].Code != "CONFIRMATION_REQUIRED" {
		t.Fatalf("expected CONFIRMATION_REQUIRED without --force, got %+v", refuseOut.Errors)
	}
	repOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Album", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"replace-existing": "true", "force": "true", "eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(repOut.Errors) != 0 {
		t.Fatalf("replace run failed: %+v", repOut.Errors)
	}
	repRes := repOut.Data.(batch.RunResult)
	if repRes.Counts.Replaced != 1 || repRes.Counts.Described != 0 || repRes.Counts.AlreadyTagged != 3 {
		t.Fatalf("unexpected replace counts: %+v", repRes.Counts)
	}
	oldRecAfter, _ := srv.SnapshotItem("OLD1")
	if oldRecAfter.Item.Annotation == "Existing user note." || !slices.Equal(oldRecAfter.Item.Tags, []string{"keep", "ai-described"}) {
		t.Fatalf("OLD1 not replaced cleanly: %+v", oldRecAfter)
	}
	tagRecAfter, _ := srv.SnapshotItem("TAG1")
	if tagRecAfter.UpdateCount != 0 {
		t.Fatalf("already-tagged item was modified under --replace-existing: %+v", tagRecAfter)
	}
}

func TestThousandsOfItemsAndRerunIdempotency(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	libDir := t.TempDir()
	srv := eaglefake.New(libDir)
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F_BIG", Name: "Massive", ImageCount: 2200, DescendantImageCount: 2200}}

	samplePNG := func() []byte {
		tmp := eaglefake.New(t.TempDir())
		defer tmp.Close()
		_ = tmp.AddItem(client.EagleItem{ID: "S", Name: "s", Ext: "png"}, 0, "", 16, 16, false)
		raw, err := os.ReadFile(filepath.Join(tmp.LibraryPath, "images", "S.info", "s.png"))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}()

	const totalItems = 2200
	for i := range totalItems {
		id := fmt.Sprintf("ITEM_%04d", i)
		item := client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F_BIG"}}
		if err := srv.AddItem(item, 0, "", 0, 0, false); err != nil {
			t.Fatal(err)
		}
		infoDir := filepath.Join(libDir, "images", id+".info")
		if err := os.MkdirAll(infoDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(infoDir, id+".png"), samplePNG, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Massive", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 0 {
		t.Fatalf("2200-item batch failed: %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.Counts.Total != totalItems || res.Counts.Described != totalItems || res.Counts.Failed != 0 {
		t.Fatalf("unexpected 2200-item counts: %+v", res.Counts)
	}
	if len(srv.RecordedChats()) != totalItems {
		t.Fatalf("chats = %d, want %d", len(srv.RecordedChats()), totalItems)
	}

	beforeChats := len(srv.RecordedChats())
	rerun := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Massive", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(rerun.Errors) != 0 {
		t.Fatalf("rerun failed: %+v", rerun.Errors)
	}
	rerunRes := rerun.Data.(batch.RunResult)
	if rerunRes.Counts.AlreadyTagged != totalItems || rerunRes.Counts.Described != 0 {
		t.Fatalf("unexpected rerun counts: %+v", rerunRes.Counts)
	}
	if len(srv.RecordedChats()) != beforeChats {
		t.Fatalf("rerun made %d extra inference calls", len(srv.RecordedChats())-beforeChats)
	}
}
