package eagle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestModelValidationAndPromptFileErrors(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Pics"}}
	srv.Models = append(srv.Models, client.LMModel{
		Key:          "text-only/model",
		Capabilities: &client.LMCapabilities{Vision: false},
	})

	baseFlags := func(extra map[string]string) map[string]string {
		f := map[string]string{
			"folder": "Pics", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}

	emptyPrompt := filepath.Join(t.TempDir(), "empty.txt")
	_ = os.WriteFile(emptyPrompt, []byte("   \n"), 0o600)

	cases := []struct {
		name  string
		flags map[string]string
		want  contract.Verdict
	}{
		{"model not found", baseFlags(map[string]string{"model": "missing/model"}), contract.Verdict{Lead: codeModelNotFound, Exit: contract.ExitUsage}},
		{"model no vision", baseFlags(map[string]string{"model": "text-only/model"}), contract.Verdict{Lead: codeModelNoVision, Exit: contract.ExitUsage}},
		{"reasoning unsupported", baseFlags(map[string]string{"reasoning": "medium"}), contract.Verdict{Lead: codeReasoningUnsupported, Exit: contract.ExitUsage}},
		{"empty prompt file", baseFlags(map[string]string{"prompt-file": emptyPrompt}), contract.Verdict{Lead: codePromptInvalid, Exit: contract.ExitUsage}},
		{"missing prompt file", baseFlags(map[string]string{"prompt-file": filepath.Join(t.TempDir(), "gone.txt")}), contract.Verdict{Lead: codePromptInvalid, Exit: contract.ExitUsage}},
		{"lm unreachable", baseFlags(map[string]string{"lm-url": "http://127.0.0.1:1"}), contract.Verdict{Lead: codeLMUnreachable, Exit: contract.ExitHuman}},
		{"eagle unreachable", baseFlags(map[string]string{"eagle-url": "http://127.0.0.1:1"}), contract.Verdict{Lead: codeUnreachable, Exit: contract.ExitHuman}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			providertest.Refuses(t, Provider, provider.Call{
				Path:    "eagle describe",
				Flags:   tc.flags,
				Printer: printer,
			}, tc.want, srv.LibraryPath)
		})
	}

	dryOut := handleDescribe(t.Context(), provider.Call{
		Path:    "eagle describe",
		Flags:   baseFlags(map[string]string{"dry-run": "true"}),
		JSON:    true,
		Printer: printer,
	})
	if _, err := json.Marshal(dryOut.Data); err != nil {
		t.Fatal(err)
	}
}

func TestConsecutiveFailureStopLimitThinkAndEnvTokens(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.EagleToken = "secret-eagle-tok"
	srv.LMToken = "secret-lm-tok"
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Guarded", ImageCount: 5, DescendantImageCount: 5}}
	for _, id := range []string{"G1", "G2", "G3", "G4", "G5"} {
		_ = srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)
	}

	t.Setenv("EAGLE_API_TOKEN", "wrong-secret-token")
	t.Setenv("LM_STUDIO_API_TOKEN", "secret-lm-tok")
	authOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Guarded", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(authOut.Errors) != 1 || authOut.Errors[0].Code != codeUnreachable {
		t.Fatalf("expected EAGLE_UNREACHABLE on bad token, got %+v", authOut.Errors)
	}
	if strings.Contains(authOut.Errors[0].Message, "wrong-secret-token") {
		t.Fatalf("token leaked into error message: %s", authOut.Errors[0].Message)
	}

	t.Setenv("EAGLE_API_TOKEN", "secret-eagle-tok")
	srv.UnclosedThinkItem["call:0"] = true
	srv.FailItemPermanent["call:1"] = "context length exceeded"
	stopOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Guarded", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"retries": "0", "max-consecutive-failures": "2",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(stopOut.Errors) != 1 || stopOut.Errors[0].Code != codePartialFailure {
		t.Fatalf("expected EAGLE_PARTIAL_FAILURE, got %+v", stopOut.Errors)
	}
	stopRes := stopOut.Data.(batch.RunResult)
	if !stopRes.StoppedEarly || stopRes.Counts.Failed != 2 || stopRes.Counts.Remaining != 3 {
		t.Fatalf("expected stopped_early=true failed=2 remaining=3, got %+v", stopRes)
	}

	srv.ClearFaults()
	pilotOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "Guarded", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"limit": "2", "eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(pilotOut.Errors) != 0 {
		t.Fatalf("pilot failed: %+v", pilotOut.Errors)
	}
	pilotRes := pilotOut.Data.(batch.RunResult)
	if pilotRes.Counts.Described != 2 || pilotRes.Counts.SkippedLimit != 3 {
		t.Fatalf("unexpected pilot counts: %+v", pilotRes.Counts)
	}
}
