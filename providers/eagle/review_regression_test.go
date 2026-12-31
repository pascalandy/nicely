package eagle

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestContentFailuresDoNotBlockResumePastBadItems(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Trunc"}}
	for _, id := range []string{"X1", "X2", "X3", "X4", "X5", "GOOD"} {
		_ = srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)
	}
	srv.TruncateItem["call:0"] = true
	srv.UnclosedThinkItem["call:1"] = true
	srv.FailItemPermanent["call:2"] = "bad image payload"
	srv.TruncateItem["call:3"] = true
	srv.TruncateItem["call:4"] = true

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Trunc", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"retries": "0", "max-consecutive-failures": "5", "item-attempts": "1",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 1 || out.Errors[0].Code != codePartialFailure {
		t.Fatalf("expected EAGLE_PARTIAL_FAILURE, got %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.StoppedEarly || res.Counts.Described != 1 || res.Counts.Failed != 5 || res.Counts.Remaining != 0 {
		t.Fatalf("per-item content failures blocked GOOD: %+v", res)
	}
	goodRec, _ := srv.SnapshotItem("GOOD")
	if !slices.Contains(goodRec.Item.Tags, "ai-described") {
		t.Fatalf("GOOD was not tagged: %+v", goodRec)
	}
}

func TestHungThumbnailLookupTriggersEarlyStopAndHumanDetail(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "HungThumb"}}
	for _, id := range []string{"H1", "H2", "H3", "H4"} {
		_ = srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "heic", Folders: []string{"F1"}}, 0, "", 0, 0, false)
	}
	srv.HangEagle["/api/item/thumbnail"] = 2 * time.Second

	var stdout, stderr bytes.Buffer
	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "HungThumb", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"request-timeout": "60ms", "retries": "0", "max-consecutive-failures": "2", "recovery-wait": "1ms",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		Stdout: &stdout, Stderr: &stderr, Printer: printer,
	})
	if len(out.Errors) != 1 || out.Errors[0].Code != codePartialFailure {
		t.Fatalf("expected EAGLE_PARTIAL_FAILURE, got %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if !res.StoppedEarly || res.Counts.Failed != 2 || res.Counts.Remaining != 2 {
		t.Fatalf("hung thumbnail did not trigger early stop at 2: %+v", res)
	}
	if res.Failures[0].Stage != "thumbnail" {
		t.Fatalf("expected thumbnail failure stage, got %+v", res.Failures[0])
	}
	if !strings.Contains(stderr.String(), "thumbnail") || !strings.Contains(stdout.String(), "Stopped early") {
		t.Fatalf("human mode missed failure cause or early stop: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestScanRetriesServerErrorEscapingAndLimitConfirmCount(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Scoped"}}
	_ = srv.AddItem(client.EagleItem{ID: "B1", Name: "blank", Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)
	_ = srv.AddItem(client.EagleItem{ID: "R1", Name: "old1", Ext: "png", Annotation: "Old 1", Folders: []string{"F1"}}, 0, "", 32, 32, false)
	_ = srv.AddItem(client.EagleItem{ID: "R2", Name: "old2", Ext: "png", Annotation: "Old 2", Folders: []string{"F1"}}, 0, "", 32, 32, false)
	_ = srv.AddItem(client.EagleItem{ID: "R3", Name: "old3", Ext: "png", Annotation: "Old 3", Folders: []string{"F1"}}, 0, "", 32, 32, false)

	// N1: single 503 during folder scan succeeds via retry.
	srv.FailFolderOnce = 1
	dryOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Scoped", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"dry-run": "true", "retries": "2",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(dryOut.Errors) != 0 {
		t.Fatalf("transient folder scan 503 should succeed on retry, got %+v", dryOut.Errors)
	}

	// N4: --limit 1 covers only blank B1 (0 planned replacements), so no confirmation needed.
	limitBlank := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Scoped", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"replace-existing": "true", "limit": "1",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(limitBlank.Errors) != 0 {
		t.Fatalf("expected no confirmation when limit plans 0 replacements, got %+v", limitBlank.Errors)
	}

	// N4: now --limit 1 covers only R1 (1 planned replacement, not 3).
	limitOneReplace := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Scoped", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"replace-existing": "true", "limit": "1",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(limitOneReplace.Errors) != 1 || limitOneReplace.Errors[0].Code != contract.ConfirmationRequired {
		t.Fatalf("expected CONFIRMATION_REQUIRED, got %+v", limitOneReplace.Errors)
	}
	if !strings.Contains(limitOneReplace.Errors[0].Message, "1 existing description ") {
		t.Fatalf("expected singular count 1 in confirmation message, got %q", limitOneReplace.Errors[0].Message)
	}

	// I3: ANSI escape codes in server error responses are escaped before reaching output.
	srv.FolderError = "\x1b[31mEvil\nServerError"
	errOut := handleFolders(t.Context(), provider.Call{
		Path:    "eagle folders",
		Flags:   map[string]string{"eagle-url": srv.EagleServer.URL},
		Printer: printer,
	})
	if len(errOut.Errors) != 1 || strings.Contains(errOut.Errors[0].Message, "\x1b") {
		t.Fatalf("raw ANSI escape leaked from server error: %+v", errOut.Errors)
	}
}
