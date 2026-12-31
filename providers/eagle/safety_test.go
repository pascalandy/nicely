package eagle

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestModelWithoutReasoningConfigOmitsFieldAndRefusesExplicit(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "PlainVLM"}}
	srv.Models = append(srv.Models, client.LMModel{
		Key:          "qwen/qwen3-vl-8b",
		Capabilities: &client.LMCapabilities{Vision: true, Reasoning: nil},
	})
	_ = srv.AddItem(client.EagleItem{ID: "V1", Name: "v1", Ext: "png", Folders: []string{"F1"}}, 0, "", 32, 32, false)

	refuseOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "PlainVLM", "tag": "ai-described", "model": "qwen/qwen3-vl-8b",
			"reasoning": "off", "eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(refuseOut.Errors) != 1 || refuseOut.Errors[0].Code != codeReasoningUnsupported {
		t.Fatalf("expected EAGLE_REASONING_UNSUPPORTED on explicit --reasoning, got %+v", refuseOut.Errors)
	}

	okOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "PlainVLM", "tag": "ai-described", "model": "qwen/qwen3-vl-8b",
			"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(okOut.Errors) != 0 {
		t.Fatalf("default run on non-reasoning VLM failed: %+v", okOut.Errors)
	}
	res := okOut.Data.(batch.RunResult)
	if res.Reasoning != "" || res.Counts.Described != 1 {
		t.Fatalf("expected empty effective reasoning and 1 described, got %+v", res)
	}
	chats := srv.RecordedChats()
	if len(chats) != 1 || chats[0].Reasoning != "" {
		t.Fatalf("expected reasoning omitted from chat body, got %+v", chats)
	}
}

func TestMalformedRereadTruncationCredentialsAndTerminalEscaping(t *testing.T) {
	isolateEnv(t)
	printer := testPrinter(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Evil\x1b[31m\nFolder"}}
	_ = srv.AddItem(client.EagleItem{ID: "M1", Name: "m1", Ext: "png", Tags: []string{"keep"}, Folders: []string{"F1"}}, 0, "", 32, 32, false)
	_ = srv.AddItem(client.EagleItem{ID: "M2", Name: "m2", Ext: "png", Tags: []string{"keep"}, Folders: []string{"F1"}}, 0, "", 32, 32, false)

	// m1: malformed reread omitting tags fails without erasing keep tag.
	// m2: output truncated at max_output_tokens fails without writing or tagging.
	srv.MalformedItemGet["M1"] = "omit-tags"
	srv.TruncateItem["call:1"] = true

	out := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "F1", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"retries": "0", "item-attempts": "1", "eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
		},
		JSON: true, Printer: printer,
	})
	if len(out.Errors) != 1 || out.Errors[0].Code != codePartialFailure {
		t.Fatalf("expected EAGLE_PARTIAL_FAILURE, got %+v", out.Errors)
	}
	res := out.Data.(batch.RunResult)
	if res.Counts.Failed != 2 || res.Counts.Described != 0 {
		t.Fatalf("expected 2 failures, got %+v", res.Counts)
	}
	m1, _ := srv.SnapshotItem("M1")
	m2, _ := srv.SnapshotItem("M2")
	if !slices.Equal(m1.Item.Tags, []string{"keep"}) || m1.UpdateCount != 0 {
		t.Fatalf("malformed reread mutated M1: %+v", m1)
	}
	if m2.Item.Annotation != "" || m2.UpdateCount != 0 {
		t.Fatalf("truncated description was saved on M2: %+v", m2)
	}

	// Reject URL userinfo without echoing the password.
	urlOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "F1", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"eagle-url": "http://user:hunter2@127.0.0.1:41595",
		},
		JSON: true, Printer: printer,
	})
	if len(urlOut.Errors) != 1 || urlOut.Errors[0].Code != contract.UsageInvalid {
		t.Fatalf("expected USAGE_INVALID on credentialed URL, got %+v", urlOut.Errors)
	}
	if strings.Contains(urlOut.Errors[0].Message, "hunter2") || strings.Contains(urlOut.Errors[0].Hint, "hunter2") {
		t.Fatalf("password leaked into error: %+v", urlOut.Errors[0])
	}

	// Reject empty --prompt explicitly.
	emptyPromptOut := handleDescribe(t.Context(), provider.Call{
		Path: "eagle describe",
		Flags: map[string]string{
			"folder": "F1", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
			"prompt": "   ",
		},
		JSON: true, Printer: printer,
	})
	if len(emptyPromptOut.Errors) != 1 || emptyPromptOut.Errors[0].Code != contract.UsageInvalid {
		t.Fatalf("expected USAGE_INVALID on empty --prompt, got %+v", emptyPromptOut.Errors)
	}

	// Escape ANSI control codes and newlines in folder names on terminal output.
	var stdout bytes.Buffer
	fOut := handleFolders(t.Context(), provider.Call{
		Path:    "eagle folders",
		Flags:   map[string]string{"eagle-url": srv.EagleServer.URL},
		Stdout:  &stdout,
		Printer: printer,
	})
	if len(fOut.Errors) != 0 {
		t.Fatalf("folders failed: %+v", fOut.Errors)
	}
	if strings.Contains(stdout.String(), "\x1b") || strings.Contains(stdout.String(), "Evil\x1b") {
		t.Fatalf("raw ANSI escape reached terminal output: %q", stdout.String())
	}

	// Reject credentialed URL in config.toml without echoing password.
	cfgDir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "nicely")
	_ = os.MkdirAll(cfgDir, 0o700)
	_ = os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("[eagle]\nurl = \"http://u:supersecret@127.0.0.1:41595\"\n"), 0o600)
	cfgOut := handleStatus(t.Context(), provider.Call{Path: "eagle status", Flags: map[string]string{}, JSON: true, Printer: printer})
	if len(cfgOut.Errors) != 1 || cfgOut.Errors[0].Code != contract.ConfigInvalid || strings.Contains(cfgOut.Errors[0].Message, "supersecret") {
		t.Fatalf("config credential check failed: %+v", cfgOut.Errors)
	}
}
