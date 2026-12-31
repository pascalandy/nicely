package eagle

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestTransientFailureHungRequestAndResume(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Batch", ImageCount: 4, DescendantImageCount: 4}}
	for _, id := range []string{"A1", "A2", "A3", "A4"} {
		_ = srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)
	}

	srv.FailItemOnce["call:0"] = 1
	srv.HangItem["call:2"] = 500 * time.Millisecond
	srv.HangItem["call:3"] = 500 * time.Millisecond

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Batch", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"request-timeout": "80ms", "retries": "1", "item-attempts": "1", "recovery-wait": "1ms",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 1 || out.Errors[0].Code != codePartialFailure {
		t.Fatalf("expected EAGLE_PARTIAL_FAILURE, got %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.Counts.Described != 3 || res.Counts.Failed != 1 || len(res.Failures) != 1 || res.Failures[0].ID != "A2" {
		t.Fatalf("unexpected partial failure result: %+v", res)
	}
	a2, _ := srv.SnapshotItem("A2")
	if slices.Contains(a2.Item.Tags, "ai-described") || a2.Item.Annotation != "" {
		t.Fatalf("failed item A2 was modified or tagged: %+v", a2)
	}

	srv.ClearFaults()
	chatsBeforeResume := len(srv.RecordedChats())
	resumeOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Batch", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"request-timeout": "2s", "retries": "1",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(resumeOut.Errors) != 0 {
		t.Fatalf("resume failed: %+v", resumeOut.Errors)
	}
	resumeRes := resumeOut.Data.(batch.RunResult)
	if resumeRes.Counts.Described != 1 || resumeRes.Counts.AlreadyTagged != 3 || len(srv.RecordedChats())-chatsBeforeResume != 1 {
		t.Fatalf("unexpected resume result: %+v extraChats=%d", resumeRes, len(srv.RecordedChats())-chatsBeforeResume)
	}
}

func TestInterruptionAndCleanResume(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Interrupt", ImageCount: 5, DescendantImageCount: 5}}
	for _, id := range []string{"P1", "P2", "P3", "P4", "P5"} {
		_ = srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var seen atomic.Int32
	srv.OnChatStart = func(callIndex int, _ eaglefake.ChatCall) {
		if seen.Add(1) == 3 {
			cancel()
		}
	}

	out := handleDescribe(ctx, provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Interrupt", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	res := out.Data.(batch.RunResult)
	if !res.Interrupted || res.Counts.Described != 2 || res.Counts.Remaining != 3 {
		t.Fatalf("unexpected interrupted state: %+v", res)
	}
	p3, _ := srv.SnapshotItem("P3")
	if slices.Contains(p3.Item.Tags, "ai-described") || p3.Item.Annotation != "" {
		t.Fatalf("interrupted item P3 was written: %+v", p3)
	}

	srv.OnChatStart = nil
	resumed := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Interrupt", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(resumed.Errors) != 0 {
		t.Fatalf("resume failed: %+v", resumed.Errors)
	}
	resumedData := resumed.Data.(batch.RunResult)
	if resumedData.Counts.AlreadyTagged != 2 || resumedData.Counts.Described != 3 || resumedData.Counts.Remaining != 0 {
		t.Fatalf("unexpected resume counts: %+v", resumedData.Counts)
	}
}

func TestConcurrentEditProtectsUserAnnotation(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Race", ImageCount: 1, DescendantImageCount: 1}}
	_ = srv.AddItem(client.EagleItem{ID: "R1", Name: "race", Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)

	srv.OnChatStart = func(_ int, _ eaglefake.ChatCall) {
		srv.MutateItem("R1", func(rec *eaglefake.ItemRecord) {
			rec.Item.Annotation = "Manual note typed mid-run"
		})
	}

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Race", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.Counts.ConcurrentEdit != 1 || res.Counts.Described != 0 {
		t.Fatalf("expected concurrent_edit=1, got %+v", res.Counts)
	}
	r1, _ := srv.SnapshotItem("R1")
	if r1.Item.Annotation != "Manual note typed mid-run" || slices.Contains(r1.Item.Tags, "ai-described") || r1.UpdateCount != 0 {
		t.Fatalf("concurrent edit was overwritten or tagged: %+v", r1)
	}
}
