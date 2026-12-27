package client

import (
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

//go:embed local.py
var localReader string

func binaryFormat(format string) bool {
	switch format {
	case "xlsx", "arrow", "parquet", "npy":
		return true
	}
	return false
}

func localRows(ctx context.Context, call provider.Call, manifest []byte, format, path string) ([][]string, error) {
	p := program(manifest)
	p.Name = "python3"
	p.Args = []string{"-I", "-c", localReader, format, path}
	p.Env["OPENBLAS_NUM_THREADS"] = "1"
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &Failure{*problem}
	}
	if end.Exit == 78 {
		return nil, &Failure{provider.Fail(call, contract.PrereqMissing, "visidata.modules", "visidata.modules.hint", nil)}
	}
	var rows [][]string
	if end.Exit != 0 || len(end.Stderr) != 0 || json.Unmarshal(end.Stdout, &rows) != nil {
		return nil, ErrInvalid
	}
	return rows, nil
}

func markupRows(ctx context.Context, call provider.Call, manifest []byte, path, format string) ([][]string, error) {
	rows, err := localRows(ctx, call, manifest, format, path)
	if err != nil {
		return nil, err
	}
	p := program(manifest)
	p.Args = []string{"-N", "--motd-url=", "-b", "-f", format, path}
	if format == "html" {
		log := filepath.Join(filepath.Dir(path), "commands.vdj")
		if err := os.WriteFile(log, []byte("{\"longname\":\"open-row\"}\n"), 0o600); err != nil {
			return nil, err
		}
		p.Args = append(p.Args, "-p", log)
	}
	p.Args = append(p.Args, "-of", "tsv", "-o", "-")
	end, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &Failure{*problem}
	}
	if end.Exit != 0 || len(end.Stderr) != 0 || string(end.Stdout) != (Request{Rows: rows}).expected() {
		return nil, ErrInvalid
	}
	return rows, nil
}
