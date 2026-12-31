package eagle

import (
	"context"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

type statusCheck struct {
	ID        string `json:"id"`
	Component string `json:"component"`
	Status    string `json:"status"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
}

type statusReport struct {
	Checks []statusCheck `json:"checks"`
}

func handleStatus(ctx context.Context, call provider.Call) contract.Outcome {
	cfg, prob := loadSettings(call)
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	limit, _, prob := parseDurationFlag(call, "timeout", "10s")
	if prob != nil {
		return contract.Outcome{Errors: []contract.Problem{*prob}}
	}
	p := call.Printer
	checks := []statusCheck{{
		ID:        "eagle.config",
		Component: "eagle",
		Status:    "pass",
		Message:   p.T("eagle.status.config_ok", fields{"EagleURL": cfg.eagleURL, "LMURL": cfg.lmURL}),
	}}
	humanNeeded := false
	if call.Flags["live"] == "true" {
		probeCtx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		eagleClient, lmClient := newClients(cfg.eagleURL, cfg.lmURL, limit)

		appInfo, appErr := eagleClient.AppInfo(probeCtx)
		libInfo, libErr := eagleClient.LibraryInfo(probeCtx)
		switch {
		case appErr != nil:
			humanNeeded = true
			checks = append(checks, statusCheck{
				ID:        "eagle.api",
				Component: "eagle",
				Status:    "fail",
				Code:      string(codeUnreachable),
				Message:   p.T("eagle.status.eagle_fail", fields{"URL": cfg.eagleURL, "Detail": i18n.Clip(appErr.Error())}),
				Hint:      p.T("eagle.status.eagle_hint", nil),
			})
		case libErr != nil:
			humanNeeded = true
			checks = append(checks, statusCheck{
				ID:        "eagle.api",
				Component: "eagle",
				Status:    "fail",
				Code:      string(codeUnreachable),
				Message:   p.T("eagle.status.eagle_fail", fields{"URL": cfg.eagleURL, "Detail": i18n.Clip(libErr.Error())}),
				Hint:      p.T("eagle.status.eagle_hint", nil),
			})
		default:
			checks = append(checks, statusCheck{
				ID:        "eagle.api",
				Component: "eagle",
				Status:    "pass",
				Message:   p.T("eagle.status.eagle_ok", fields{"Version": provider.Display(appInfo.Version), "URL": cfg.eagleURL, "Library": provider.DisplayPath(libInfo.Path)}),
			})
		}

		models, lmErr := lmClient.ListModels(probeCtx)
		if lmErr != nil {
			humanNeeded = true
			checks = append(checks, statusCheck{
				ID:        "eagle.lmstudio",
				Component: "eagle",
				Status:    "fail",
				Code:      string(codeLMUnreachable),
				Message:   p.T("eagle.status.lm_fail", fields{"URL": cfg.lmURL, "Detail": i18n.Clip(lmErr.Error())}),
				Hint:      p.T("eagle.status.lm_hint", nil),
			})
		} else {
			loaded := 0
			for _, m := range models {
				if len(m.LoadedInstances) > 0 {
					loaded++
				}
			}
			checks = append(checks, statusCheck{
				ID:        "eagle.lmstudio",
				Component: "eagle",
				Status:    "pass",
				Message:   p.T("eagle.status.lm_ok", fields{"URL": cfg.lmURL, "Models": len(models), "Loaded": loaded}),
			})
		}
	}

	if !call.JSON {
		for _, chk := range checks {
			key := "eagle.status.row_pass"
			if chk.Status != "pass" {
				key = "eagle.status.row_fail"
			}
			provider.PrintLine(call, p.T(key, fields{"ID": chk.ID, "Message": chk.Message}))
		}
	}
	return contract.Outcome{
		Data:        statusReport{Checks: checks},
		HumanNeeded: humanNeeded,
	}
}
