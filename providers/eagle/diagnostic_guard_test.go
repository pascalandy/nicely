package eagle

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestDiagnosticGuard(t *testing.T) {
	printer := testPrinter(t)
	providertest.Diagnostic(t, Provider, "eagle describe", providertest.ToolError{
		Message: "invalid API token",
		Want:    contract.Verdict{Lead: codeUnreachable, Exit: contract.ExitHuman},
	}, func(t *testing.T, text string) providertest.FileCase {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		t.Setenv("EAGLE_API_TOKEN", "")
		t.Setenv("LM_STUDIO_API_TOKEN", "")

		libDir := t.TempDir()
		srv := eaglefake.New(libDir)
		t.Cleanup(srv.Close)
		srv.FolderError = text

		return providertest.FileCase{
			Call: provider.Call{
				Path: "eagle describe",
				Flags: map[string]string{
					"folder":    "Photos",
					"tag":       "ai-described",
					"model":     "qwen/qwen4-35b-a3b",
					"eagle-url": srv.EagleServer.URL,
					"lm-url":    srv.LMServer.URL,
				},
				Printer: printer,
			},
			Protected: []string{libDir},
		}
	})
}
