// Package client runs unar on trusted local archives.
package client

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	Invalid  contract.Code = "UNAR_INVALID"
	Occupied contract.Code = "UNAR_OCCUPIED"
)

type Result struct {
	Bytes []byte
	Names []string
	Files int
}

func refusal(c provider.Call, code contract.Code) *contract.Outcome {
	key := map[contract.Code]string{Invalid: "unar.invalid", Occupied: "unar.occupied", contract.Runtime: "unar.failed"}[code]
	o := provider.Fail(c, code, key, "unar.hint", nil)
	return &o
}

func Run(ctx context.Context, c provider.Call, manifest []byte) (Result, *contract.Outcome) {
	var before *platform.OutputListing
	if c.Path == "unar extract" && len(c.Args) >= 2 && c.Flags["overwrite"] == "true" && c.Flags["dry-run"] != "true" {
		before = platform.OutputTree(ctx, c.Args[1])
	}
	p := wrap.Program{Name: "unar", Manifest: manifest, Timeout: time.Minute}
	if _, bad := wrap.Check(ctx, c, p); bad != nil {
		return Result{}, bad
	}
	if c.Path == "unar encodings" {
		p.Args = []string{"-e", "list"}
		e, bad := wrap.Exec(ctx, c, p)
		if bad != nil {
			return Result{}, bad
		}
		if e.Exit != 0 {
			return Result{}, refusal(c, contract.Runtime)
		}
		lines := strings.Split(strings.TrimSpace(string(e.Stdout)), "\n")
		if len(lines) < 2 || lines[0] != "Available encodings are:" {
			return Result{}, refusal(c, contract.Runtime)
		}
		var names []string
		for _, line := range lines[1:] {
			name, ok := strings.CutPrefix(strings.TrimSpace(line), "* ")
			if !ok || name == "" {
				return Result{}, refusal(c, contract.Runtime)
			}
			names = append(names, name)
		}
		return Result{Names: names}, nil
	}
	dest := "-"
	if c.Path == "unar extract" {
		stage, err := os.MkdirTemp("", "ncly-unar-")
		if err != nil {
			return Result{}, refusal(c, contract.Runtime)
		}
		defer func() { _ = os.RemoveAll(stage) }()
		dest = stage
	}
	args, ok := arguments(ctx, c, dest)
	if !ok {
		return Result{}, refusal(c, Invalid)
	}
	p.Args = args
	e, bad := wrap.Exec(ctx, c, p)
	if bad != nil {
		return Result{}, bad
	}
	if e.Exit != 0 {
		// unar has only touched private staging. A rejected archive or password
		// has the same outcome for read, dry-run and extract.
		return Result{}, refusal(c, Invalid)
	}
	if dest == "-" {
		if len(e.Stdout) == 0 {
			return Result{}, refusal(c, Invalid)
		}
		return Result{Bytes: e.Stdout}, nil
	}
	return publish(ctx, c, dest, before)
}

func arguments(ctx context.Context, c provider.Call, dest string) ([]string, bool) {
	f := c.Flags
	if platform.CheckRegularInput(c.Args[0]) != nil || !intact(ctx, c.Args[0], f["no-recursion"] != "true") || c.Path == "unar extract" && c.Args[1] == "" {
		return nil, false
	}
	policy := "-s"
	count := 0
	for _, opt := range [][2]string{{"skip", "-s"}, {"rename", "-r"}, {"overwrite", "-f"}} {
		if f[opt[0]] == "true" {
			policy = opt[1]
			count++
		}
	}
	if count > 1 {
		return nil, false
	}
	layout := "-D"
	if f["directory"] == "true" {
		layout = "-d"
	}
	a := []string{"-q", policy, layout, "-o", dest}
	for _, opt := range [][2]string{{"index", "-i"}, {"copy-time", "-t"}, {"no-recursion", "-nr"}} {
		if f[opt[0]] == "true" {
			a = append(a, opt[1])
		}
	}
	switch f["forks"] {
	case "", "skip", "visible", "hidden":
	default:
		return nil, false
	}
	for _, opt := range [][2]string{{"encoding", "-e"}, {"password-encoding", "-E"}, {"forks", "-k"}} {
		if v := f[opt[0]]; v != "" {
			if strings.HasPrefix(v, "-") || strings.EqualFold(v, "list") || strings.EqualFold(v, "help") {
				return nil, false
			}
			a = append(a, opt[1], v)
		}
	}
	if path := f["password-file"]; path != "" {
		if platform.CheckRegularInput(path) != nil {
			return nil, false
		}
		b, err := os.ReadFile(path)
		pass := strings.TrimRight(string(b), "\r\n")
		if err != nil || pass == "" || strings.ContainsAny(pass, "\x00\r\n") {
			return nil, false
		}
		a = append(a, "-p", pass)
	}
	a = append(a, platform.FileArg(c.Args[0]))
	for _, v := range c.Lists["entry"] {
		if v == "" || strings.HasPrefix(v, "-") {
			return nil, false
		}
		if f["index"] == "true" {
			if _, err := strconv.ParseUint(v, 10, 32); err != nil {
				return nil, false
			}
		}
		a = append(a, v)
	}
	return a, true
}
