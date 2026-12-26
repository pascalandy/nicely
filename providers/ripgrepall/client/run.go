// Package client runs local ripgrepall searches with a private configuration.
package client

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Result struct {
	Count   int
	Entries []string
	Matches int
	Files   int
	Bytes   int
}

var options = map[string][]string{
	"search": {"--json", "--line-number"}, "stats": {"--json", "--stats"},
	"count": {"--count"}, "occurrences": {"--count-matches"},
	"matching": {"--files-with-matches"}, "unmatched": {"--files-without-match"},
	"exists": {"--quiet"}, "files": {"--files"}, "types": {"--type-list"},
	"adapters": {"--rga-list-adapters"}, "schema": {"--rga-print-config-schema"},
}

func Run(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	job := strings.TrimPrefix(call.Path, "ripgrepall ")
	p := wrap.Program{Name: "rga", Manifest: manifest, Timeout: 90 * time.Second, OutputLimit: 16_000_000}
	bins := []string{"rga"}
	if job != "schema" && job != "adapters" {
		bins = append(bins, "rg")
	}
	if len(call.Args) == 2 {
		bins = append(bins, "pandoc", "pdftotext", "ffmpeg", "ffprobe")
	}
	for _, name := range bins {
		check := p
		check.Name = name
		if _, problem := wrap.Check(ctx, call, check); problem != nil {
			return Result{}, problem
		}
	}
	dir, err := os.MkdirTemp("", "ncly-rga-")
	if err != nil {
		return failure(call, contract.Runtime, "scratch")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	config := dir + "/config.json"
	if os.WriteFile(config, []byte("{}"), 0o600) != nil {
		return failure(call, contract.Runtime, "scratch")
	}
	// 0.10.10 cannot decompress with --rga-no-cache. Keep its database private.
	p.Env = map[string]string{"HOME": dir, "XDG_CONFIG_HOME": dir, "XDG_CACHE_HOME": dir, "LC_ALL": "C", "RIPGREP_CONFIG_PATH": "", "RGA_CONFIG": "{}"}
	p.Args = []string{"--rga-config-file=" + config, "--rga-cache-path=" + dir + "/cache", "--no-config"}
	p.Args = append(p.Args, options[job]...)
	if len(call.Args) > 0 {
		path := call.Args[len(call.Args)-1]
		info, err := os.Stat(path)
		if err != nil || (!info.IsDir() && platform.CheckRegularInput(path) != nil) {
			return failure(call, contract.UsageInvalid, "path")
		}
		p.Input = path
		p.Args = append(p.Args, "--with-filename", "--null", "--")
		if len(call.Args) == 2 {
			p.Args = append(p.Args, call.Args[0])
		}
		p.Args = append(p.Args, platform.FileArg(path))
	}
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return Result{}, problem
	}
	// sources/probes.txt captures rg's regex diagnostic and the no-result exit.
	if end.Exit == 2 && strings.HasPrefix(string(end.Stderr), "rg: regex parse error:") {
		return failure(call, contract.UsageInvalid, "pattern")
	}
	if end.Exit > 1 || len(end.Stderr) > 0 || end.Exit == 1 && len(call.Args) == 0 {
		out := end.Failed()
		return Result{}, &out
	}
	result, ok := decode(job, string(end.Stdout), end.Exit)
	if !ok {
		out := end.Malformed()
		return Result{}, &out
	}
	return result, nil
}

func failure(call provider.Call, code contract.Code, key string) (Result, *contract.Outcome) {
	out := provider.Fail(call, code, "ripgrepall."+key, "ripgrepall."+key+"_hint", nil)
	return Result{}, &out
}
