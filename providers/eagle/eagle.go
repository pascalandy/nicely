// Package eagle provides Eagle 4 folder inspection and resumable LM Studio
// image description commands through Nicely.
package eagle

import (
	"context"
	"embed"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/config"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the eagle commands and their embedded sidecars.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"eagle status":   handleStatus,
		"eagle folders":  handleFolders,
		"eagle describe": handleDescribe,
	},
}

type fields = map[string]any

type settings struct {
	eagleURL string
	lmURL    string
}

type foldersAnswer struct {
	LibraryPath  string                `json:"library_path"`
	TotalFolders int                   `json:"total_folders"`
	Folders      []batch.FolderSummary `json:"folders"`
}

func loadSettings(call provider.Call) (settings, *contract.Problem) {
	s := settings{
		eagleURL: client.DefaultEagleURL,
		lmURL:    client.DefaultLMURL,
	}
	home, _ := os.UserHomeDir()
	paths := config.Locate(home, os.LookupEnv)
	values, err := config.LoadValues(paths)
	if err != nil {
		return s, &contract.Problem{
			Code:    contract.ConfigInvalid,
			Message: call.Printer.T("eagle.error.config_invalid", fields{"Detail": i18n.Clip(err.Error())}),
			Hint:    call.Printer.T("eagle.hint.config_invalid", nil),
		}
	}
	var cfgEagle, cfgLM string
	if _, err := values.Decode("eagle.url", &cfgEagle); err != nil {
		return s, &contract.Problem{
			Code:    contract.ConfigInvalid,
			Message: call.Printer.T("eagle.error.config_invalid", fields{"Detail": "eagle.url must be a string"}),
			Hint:    call.Printer.T("eagle.hint.config_invalid", nil),
		}
	}
	if _, err := values.Decode("eagle.lm_url", &cfgLM); err != nil {
		return s, &contract.Problem{
			Code:    contract.ConfigInvalid,
			Message: call.Printer.T("eagle.error.config_invalid", fields{"Detail": "eagle.lm_url must be a string"}),
			Hint:    call.Printer.T("eagle.hint.config_invalid", nil),
		}
	}
	if strings.TrimSpace(cfgEagle) != "" {
		validated, err := client.ValidateHTTPURL(cfgEagle)
		if err != nil {
			return s, &contract.Problem{
				Code:    contract.ConfigInvalid,
				Message: call.Printer.T("eagle.error.config_invalid", fields{"Detail": "eagle.url: " + err.Error()}),
				Hint:    call.Printer.T("eagle.hint.config_invalid", nil),
			}
		}
		s.eagleURL = validated
	}
	if strings.TrimSpace(cfgLM) != "" {
		validated, err := client.ValidateHTTPURL(cfgLM)
		if err != nil {
			return s, &contract.Problem{
				Code:    contract.ConfigInvalid,
				Message: call.Printer.T("eagle.error.config_invalid", fields{"Detail": "eagle.lm_url: " + err.Error()}),
				Hint:    call.Printer.T("eagle.hint.config_invalid", nil),
			}
		}
		s.lmURL = validated
	}
	return s, nil
}

func resolveURLFlag(call provider.Call, flagName, fallback string) (string, *contract.Problem) {
	raw, given := call.Flags[flagName]
	if !given {
		return fallback, nil
	}
	validated, err := client.ValidateHTTPURL(raw)
	if err != nil {
		return "", &contract.Problem{
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("eagle.error.usage", fields{"Detail": fmt.Sprintf("--%s: %s", flagName, err.Error())}),
			Hint:    call.Printer.T("eagle.hint.usage", nil),
		}
	}
	return validated, nil
}

func parseDurationFlag(call provider.Call, flagName, fallback string) (time.Duration, bool, *contract.Problem) {
	raw, given := call.Flags[flagName]
	if !given {
		if fallback == "" {
			return 0, false, nil
		}
		raw = fallback
	}
	d, ok := command.Duration(raw)
	if !ok || d <= 0 {
		return 0, false, &contract.Problem{
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("eagle.error.usage", fields{"Detail": fmt.Sprintf("invalid --%s %q", flagName, i18n.Clip(raw))}),
			Hint:    call.Printer.T("eagle.hint.usage", nil),
		}
	}
	return d, true, nil
}

func parseIntFlag(call provider.Call, flagName string, fallback, minVal, maxVal int) (int, bool, *contract.Problem) {
	raw, given := call.Flags[flagName]
	if !given {
		return fallback, false, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < minVal || n > maxVal {
		return 0, false, &contract.Problem{
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("eagle.error.usage", fields{"Detail": fmt.Sprintf("--%s must be between %d and %d", flagName, minVal, maxVal)}),
			Hint:    call.Printer.T("eagle.hint.usage", nil),
		}
	}
	return n, true, nil
}

func parseFloatFlag(call provider.Call, flagName string, fallback, minVal, maxVal float64) (float64, *contract.Problem) {
	raw, given := call.Flags[flagName]
	if !given {
		return fallback, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v < minVal || v > maxVal {
		return 0, &contract.Problem{
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("eagle.error.usage", fields{"Detail": fmt.Sprintf("--%s must be between %g and %g", flagName, minVal, maxVal)}),
			Hint:    call.Printer.T("eagle.hint.usage", nil),
		}
	}
	return v, nil
}

func newClients(eagleURL, lmURL string) (*client.EagleClient, *client.LMClient) {
	httpClient := &http.Client{}
	return &client.EagleClient{
		BaseURL:    eagleURL,
		Token:      strings.TrimSpace(os.Getenv("EAGLE_API_TOKEN")),
		HTTPClient: httpClient,
	}, &client.LMClient{
		BaseURL:    lmURL,
		Token:      strings.TrimSpace(os.Getenv("LM_STUDIO_API_TOKEN")),
		HTTPClient: httpClient,
	}
}

func handleFolders(ctx context.Context, call provider.Call) contract.Outcome {
	cfg, prob := loadSettings(call)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	eagleURL, prob := resolveURLFlag(call, "eagle-url", cfg.eagleURL)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	limit, _, prob := parseDurationFlag(call, "timeout", "30s")
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	callCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	eagleClient, _ := newClients(eagleURL, cfg.lmURL)
	lib, err := eagleClient.LibraryInfo(callCtx)
	if err != nil {
		return mapError(call, err)
	}
	roots, err := eagleClient.ListFolders(callCtx)
	if err != nil {
		return mapError(call, err)
	}
	flat := batch.FlattenFolders(roots)
	if flat == nil {
		flat = []batch.FolderSummary{}
	}
	if !call.JSON {
		if len(flat) == 0 {
			provider.PrintLine(call, call.Printer.T("eagle.text.folders_empty", fields{"Library": lib.Path}))
		} else {
			for _, f := range flat {
				key := "eagle.text.folder_row"
				if f.AmbiguousName {
					key = "eagle.text.folder_row_ambiguous"
				}
				provider.PrintLine(call, call.Printer.T(key, fields{
					"Path":   f.Path,
					"ID":     f.ID,
					"Direct": f.ImageCount,
					"Total":  f.DescendantImageCount,
				}))
			}
		}
	}
	return contract.Outcome{Data: foldersAnswer{
		LibraryPath:  lib.Path,
		TotalFolders: len(flat),
		Folders:      flat,
	}}
}
