// Package uv exposes offline Python project and installation inspection.
package uv

import (
	"context"
	"embed"
	"encoding/json"
	"strings"

	"github.com/pascalandy/nicely/providers/uv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the offline uv commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"uv python uninstall":    action,
	"uv python update-shell": action,
	"uv tool update-shell":   action,
	"uv cache prune":         action,
	"uv cache clean":         action,
	"uv pip uninstall":       action,
	"uv environment check":   query,
	"uv tool outdated":       query,
	"uv outdated":            query,
	"uv pip outdated":        query,
	"uv build sdist":         action,
	"uv build wheel":         action,
	"uv build all":           action,
	"uv tool run":            action,
	"uv run":                 action,
	"uv pip check":           read("pip-check", "compatible"),
	"uv pip tree":            read("pip-tree", "tree"),
	"uv inline metadata":     read("workspace-metadata-script", "metadata"),
	"uv lock check":          read("lock-check", "current"),
	"uv pip compile":         write,
	"uv pip sync":            directory,
	"uv pip install":         directory,
	"uv python pin":          write,
	"uv inline lock":         write,
	"uv inline remove":       write,
	"uv inline add":          write,
	"uv remove":              write,
	"uv add":                 write,
	"uv python list":         read("python-list", "builds"),
	"uv python find":         read("python-find", "path"),
	"uv pip show":            read("pip-show", "distribution"),
	"uv pip freeze":          read("pip-freeze", "requirements"),
	"uv pip list":            read("pip-list", "packages"),
	"uv bump":                write,
	"uv lock create":         write,
	"uv script":              write,
	"uv init":                write,
	"uv workspace scripts":   read("workspace-list-scripts", "scripts"),
	"uv tree":                read("tree", "tree"),
	"uv self version":        read("self-version", "version"),
	"uv version":             read("version", "version"),
	"uv workspace list":      read("workspace-list", "members"),
	"uv workspace dir":       read("workspace-dir", "path"),
	"uv workspace metadata":  read("workspace-metadata", "metadata"),
	"uv lock validate":       read("lock-check-exists", "valid"),
	"uv export":              read("export", "requirements"),
	"uv cache size":          read("cache-size", "bytes"),
	"uv tool list":           read("tool-list", "tools"),
	"uv manual":              read("help", "manual"),
	"uv completion":          read("generate-shell-completion", "script"),
	"uv auth dir":            read("auth-dir", "path"),
	"uv cache dir":           read("cache-dir", "path"),
	"uv python dir":          read("python-dir", "path"),
	"uv python bin":          read("python-dir-bin", "path"),
	"uv tool dir":            read("tool-dir", "path"),
	"uv tool bin":            read("tool-dir-bin", "path"),
}}

func read(job, key string) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		value, problem := client.Read(ctx, call, manifest, job)
		if problem != nil {
			return *problem
		}
		if !call.JSON {
			text, ok := value.(string)
			if !ok {
				b, _ := json.MarshalIndent(value, "", "  ")
				text = string(b)
			}
			if strings.Contains(text, "\n") {
				provider.PrintLine(call, strings.TrimSuffix(text, "\n"))
			} else {
				provider.PrintLine(call, call.Printer.T("uv.result."+job, map[string]any{"Value": text}))
			}
		}
		data := map[string]any{key: value}
		if job == "tool-list" {
			count := 0
			for _, line := range value.([]string) {
				if !strings.HasPrefix(line, "- ") {
					count++
				}
			}
			data["count"] = count
		}
		return contract.Outcome{Data: data}
	}
}

func write(ctx context.Context, c provider.Call) contract.Outcome {
	p, problem := client.Prepare(ctx, c, manifest)
	if problem != nil {
		return *problem
	}
	path := p.Output.Path
	fields := map[string]any{"Path": provider.Display(path)}
	if c.Flags["dry-run"] == "true" {
		provider.PrintLine(c, c.Printer.T("uv.plan", fields))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "output": path, "overwrite": p.Overwrite, "pending_checks": provider.PendingWrite(c.Printer, p.Overwrite)}}
	}
	size, problem := p.Save(ctx, c)
	if problem != nil {
		return *problem
	}
	provider.PrintLine(c, c.Printer.T("uv.saved", fields))
	return contract.Outcome{Data: map[string]any{"output": path, "bytes_written": size}}
}

func directory(ctx context.Context, c provider.Call) contract.Outcome {
	if problem := client.Directory(ctx, c, manifest); problem != nil {
		return *problem
	}
	path := c.Args[len(c.Args)-1]
	fields := map[string]any{"Path": provider.Display(path)}
	if c.Flags["dry-run"] == "true" {
		provider.PrintLine(c, c.Printer.T("uv.plan", fields))
		return contract.Outcome{Data: map[string]any{"dry_run": true, "output": path, "overwrite": false, "pending_checks": []provider.PendingCheck{{ID: "publication.rename-noreplace", Message: c.Printer.T("uv.rename")}}}}
	}
	provider.PrintLine(c, c.Printer.T("uv.saved", fields))
	return contract.Outcome{Data: map[string]any{"output": path, "created": true}}
}

func action(ctx context.Context, c provider.Call) contract.Outcome {
	a, issue := client.PrepareAction(ctx, c, manifest)
	if issue != nil {
		return *issue
	}
	b, _ := json.Marshal(a.Words)
	operation := string(b)
	data := map[string]any{"operation": operation, "output": a.Output}
	fields := map[string]any{"Operation": operation}
	if c.Flags["dry-run"] == "true" {
		data["dry_run"] = true
		data["pending_checks"] = []provider.PendingCheck{{ID: "execution", Message: c.Printer.T("uv.execute")}}
		provider.PrintLine(c, c.Printer.T("uv.preview", fields))
		return contract.Outcome{Data: data}
	}
	if c.Flags["force"] != "true" {
		if c.Mode != contract.Interactive || (c.Path != "uv run" && c.Path != "uv tool run" && !strings.HasPrefix(c.Path, "uv build ")) {
			return provider.Fail(c, contract.ConfirmationRequired, "uv.need", "uv.allow", nil)
		}
		if yes, denied := provider.ConfirmOverwrite(ctx, c, operation); !yes {
			return denied
		}
	}
	if failure := a.Apply(); failure != nil {
		return *failure
	}
	data["changed"] = true
	provider.PrintLine(c, c.Printer.T("uv.complete", fields))
	return contract.Outcome{Data: data}
}

func query(ctx context.Context, c provider.Call) contract.Outcome {
	text, n, issue := client.Query(ctx, c, manifest)
	if issue != nil {
		return *issue
	}
	provider.PrintLine(c, c.Printer.T("uv.answer", map[string]any{"Result": text}))
	return contract.Outcome{Data: map[string]any{"result": text, "count": n}}
}
