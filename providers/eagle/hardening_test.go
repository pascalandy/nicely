package eagle

import (
	"slices"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestUnreadableImageClusterDoesNotBlockResume(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Mixed", ImageCount: 6, DescendantImageCount: 6}}
	for _, id := range []string{"U1", "U2", "U3", "U4", "U5"} {
		_ = srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "heic", NoThumbnail: true, Folders: []string{"F1"}}, 0, "", 0, 0, false)
	}
	_ = srv.AddItem(client.EagleItem{ID: "OK1", Name: "ok", Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Mixed", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 1 || out.Errors[0].Code != codePartialFailure {
		t.Fatalf("expected EAGLE_PARTIAL_FAILURE, got %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.StoppedEarly || res.Counts.Described != 1 || res.Counts.Failed != 5 || res.Counts.Remaining != 0 {
		t.Fatalf("unexpected cluster result: %+v", res)
	}
	okRec, _ := srv.SnapshotItem("OK1")
	if !slices.Contains(okRec.Item.Tags, "ai-described") {
		t.Fatalf("OK1 was not described past 5 unreadable items: %+v", okRec)
	}
}

func TestHungEagleRequestTimesOutCleanly(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Slow"}}
	_ = srv.AddItem(client.EagleItem{ID: "S1", Name: "s1", Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)

	srv.HangEagle["/api/v2/folder/get"] = 2 * time.Second
	start := time.Now()
	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Slow", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"request-timeout": "80ms", "retries": "0", "recovery-wait": "1ms",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if time.Since(start) > time.Second {
		t.Fatalf("hung folder/get did not respect --request-timeout (took %v)", time.Since(start))
	}
	if len(out.Errors) != 1 || out.Errors[0].Code != codeUnreachable {
		t.Fatalf("expected EAGLE_UNREACHABLE on hung folder/get, got %+v", out.Errors)
	}

	srv.ClearFaults()
	srv.HangEagle["/api/v2/item/update"] = 2 * time.Second
	start = time.Now()
	updOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Slow", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"request-timeout": "80ms", "retries": "0", "recovery-wait": "1ms",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if time.Since(start) > time.Second {
		t.Fatalf("hung item/update did not respect --request-timeout (took %v)", time.Since(start))
	}
	if len(updOut.Errors) != 1 || updOut.Errors[0].Code != codePartialFailure {
		t.Fatalf("expected EAGLE_PARTIAL_FAILURE on hung update, got %+v", updOut.Errors)
	}
	res := updOut.Data.(batch.RunResult)
	if len(res.Failures) != 1 || res.Failures[0].Stage != "update" {
		t.Fatalf("expected update stage failure, got %+v", res.Failures)
	}
}

func TestUpdateRetryRereadsAndIdempotentLostResponse(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Retries"}}
	_ = srv.AddItem(client.EagleItem{ID: "T1", Name: "t1", Ext: "png", Tags: []string{"orig"}, Folders: []string{"F1"}}, 0, "", 32, 32, false)
	_ = srv.AddItem(client.EagleItem{ID: "T2", Name: "t2", Ext: "png", Tags: []string{"orig"}, Folders: []string{"F1"}}, 0, "", 32, 32, false)
	_ = srv.AddItem(client.EagleItem{ID: "T3", Name: "t3", Ext: "png", Tags: []string{"orig"}, Folders: []string{"F1"}}, 0, "", 32, 32, false)

	// T1: 503 on first update while user adds a new tag; retry re-reads and preserves it.
	// T2: 503 on first update while user adds a manual note; retry skips as concurrent_edit.
	// T3: first update commits then drops response; retry sees matching text+tag and counts described.
	srv.FailUpdateOnce["T1"] = 1
	srv.FailUpdateOnce["T2"] = 1
	srv.DropUpdateResponseOnce["T3"] = true
	srv.OnBeforeUpdate = func(id string, rec *eaglefake.ItemRecord) {
		switch id {
		case "T1":
			if !slices.Contains(rec.Item.Tags, "user-tag") {
				rec.Item.Tags = append(rec.Item.Tags, "user-tag")
			}
		case "T2":
			rec.Item.Annotation = "User note added during retry backoff"
		}
	}

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Retries", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"retries": "2", "eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.Counts.Described != 2 || res.Counts.ConcurrentEdit != 1 || res.Counts.Failed != 0 {
		t.Fatalf("unexpected retry counts: %+v", res.Counts)
	}
	t1, _ := srv.SnapshotItem("T1")
	if !slices.Equal(t1.Item.Tags, []string{"orig", "user-tag", "ai-described"}) {
		t.Fatalf("T1 lost user-tag added during retry backoff: %v", t1.Item.Tags)
	}
	t2, _ := srv.SnapshotItem("T2")
	if t2.Item.Annotation != "User note added during retry backoff" || slices.Contains(t2.Item.Tags, "ai-described") {
		t.Fatalf("T2 overwrote user note added during retry backoff: %+v", t2)
	}
	t3, _ := srv.SnapshotItem("T3")
	if t3.UpdateCount != 1 || !slices.Contains(t3.Item.Tags, "ai-described") {
		t.Fatalf("T3 should not double-write after lost response: %+v", t3)
	}
}
