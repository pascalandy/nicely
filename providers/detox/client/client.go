// Package client runs Detox and validates its line-oriented replies.
package client

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Result holds a sequence listing, cleaned lines or a single rename.
type Result struct {
	Lines          []string
	Count, Changed int
	From, To       string
}

// Occupied means that a destination must be freed before a rename.
const Occupied contract.Code = "DETOX_OCCUPIED"

func failure(call provider.Call, code contract.Code) *contract.Outcome {
	message, hint := "runtime", "check"
	switch code {
	case contract.UsageInvalid:
		message, hint = "invalid", "fix"
	case Occupied:
		message, hint = "occupied", "move"
	}
	out := provider.Fail(call, code, "detox."+message, "detox."+hint, nil)
	return &out
}

// Run obtains a read-only result before any change to a file.
func Run(ctx context.Context, call provider.Call, manifest []byte) (Result, *contract.Outcome) {
	var r Result
	p := wrap.Program{Name: "detox", Manifest: manifest, Timeout: 30 * time.Second, Env: map[string]string{"LC_ALL": "C"}}
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return r, problem
	}
	if rules := call.Flags["rules"]; rules != "" {
		if platform.CheckRegularInput(rules) != nil {
			return r, failure(call, contract.UsageInvalid)
		}
		p.Args = []string{"-f", platform.FileArg(rules)}
	}
	var original string
	var info os.FileInfo
	switch call.Path {
	case "detox list":
		p.Args = append(p.Args, "-L")
	case "detox inspect":
		p.Args = append(p.Args, "-L", "-v")
	default:
		if len(call.Args) != 1 || !valid(call.Args[0]) || platform.CheckRegularInput(call.Args[0]) != nil {
			return r, failure(call, contract.UsageInvalid)
		}
		file := call.Args[0]
		if seq := call.Flags["sequence"]; seq != "" {
			p.Args = append(p.Args, "-s", seq)
		}
		if call.Path == "detox clean" {
			original = readNames(file)
			if len(original) == 0 {
				return r, failure(call, contract.UsageInvalid)
			}
			p.Args = append(p.Args, "--inline", platform.FileArg(file))
		} else {
			info, _ = os.Lstat(file)
			if info == nil || !info.Mode().IsRegular() {
				return r, failure(call, contract.UsageInvalid)
			}
			r.From = file
			p.Args = append(p.Args, "-n", platform.FileArg(file))
		}
	}
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return r, problem
	}
	if ended.Exit != 0 || len(ended.Stderr) > 0 {
		// sources/probes.txt: collisions can exit zero, unknown sequences exit one.
		diagnostic := strings.TrimSuffix(string(ended.Stderr), "\n")
		switch {
		case diagnostic == "detox: no sequence to work with", strings.HasPrefix(diagnostic, "detox: error parsing config file "):
			return r, failure(call, contract.UsageInvalid)
		case r.From != "" && strings.HasPrefix(diagnostic, "Cannot rename "+platform.FileArg(r.From)+" to ") && strings.HasSuffix(diagnostic, ": file already exists"):
			return r, failure(call, Occupied)
		}
		out := ended.Failed()
		return r, &out
	}
	text := string(ended.Stdout)
	if r.From != "" {
		return rename(ctx, call, r, info, text, ended)
	}
	if !parse(&r, call.Path, text, original) {
		out := ended.Malformed()
		return r, &out
	}
	return r, nil
}

func valid(s string) bool {
	return s != "" && utf8.ValidString(s) && !strings.ContainsAny(s, "\x00\r\n")
}

func readNames(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if closeErr := f.Close(); err != nil || closeErr != nil || len(b) > limit {
		return ""
	}
	text := string(b)
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for _, line := range lines {
		if !valid(line) || len(line) > 255 {
			return ""
		}
	}
	return text
}

func rename(ctx context.Context, call provider.Call, r Result, info os.FileInfo, text string, ended wrap.Ended) (Result, *contract.Outcome) {
	r.To = r.From
	if text == "" {
		return r, nil
	}
	dir, _ := filepath.Split(r.From)
	prefix, _ := filepath.Split(platform.FileArg(r.From))
	base, ok := strings.CutPrefix(text, platform.FileArg(r.From)+" -> "+prefix)
	base, newline := strings.CutSuffix(base, "\n")
	if !ok || !newline || !valid(base) || strings.Contains(base, "/") || base == "." || base == ".." || len(base) > 255 || dir+base == r.From {
		out := ended.Malformed()
		return r, &out
	}
	r.To = dir + base
	if _, err := os.Lstat(r.To); err == nil || platform.CheckDistinctPaths(r.From, r.To) != nil {
		return r, failure(call, Occupied)
	} else if !errors.Is(err, os.ErrNotExist) {
		return r, failure(call, contract.Runtime)
	}
	if call.Flags["dry-run"] == "true" {
		return r, nil
	}
	now, err := os.Lstat(r.From)
	if err != nil || !os.SameFile(info, now) || ctx.Err() != nil {
		return r, failure(call, contract.Runtime)
	}
	if err := move(r.From, r.To); errors.Is(err, os.ErrExist) {
		return r, failure(call, Occupied)
	} else if err != nil {
		return r, failure(call, contract.Runtime)
	}
	after, err := os.Lstat(r.To)
	if err != nil || !os.SameFile(info, after) {
		return r, failure(call, contract.Runtime)
	}
	return r, nil
}
