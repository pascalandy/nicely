// Package client runs file and GNU sha256sum on local inputs.
package client

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	digest  = regexp.MustCompile("^[0-9a-f]{64}  .+$")
	media   = regexp.MustCompile("^[a-zA-Z0-9.+_-]+/[a-zA-Z0-9.+_-]+$")
	charset = regexp.MustCompile("^[a-zA-Z0-9._-]+$")
	options = map[string][]string{
		"identify": nil, "mime": {"--mime-type"}, "encoding": {"--mime-encoding"}, "extensions": {"--extension"}, "inside": {"-S", "-z"}, "apple": {"--apple"},
	}
)

// Read returns the requested result or the SDK outcome for a rejected call.
func Read(ctx context.Context, call provider.Call, manifest []byte, job, path string) (string, *contract.Outcome) {
	p := wrap.Program{Name: "file", Manifest: manifest, Input: path, Timeout: 60 * time.Second, Env: map[string]string{"LC_ALL": "C", "MAGIC": "", "POSIXLY_CORRECT": "", "XZ_OPT": "", "XZ_DEFAULTS": "", "GZIP": "", "BZIP": "", "BZIP2": ""}}
	if job == "sum" || job == "check" {
		p.Name = "sha256sum"
		if job == "check" {
			p.Args = []string{"--strict", "-c"}
		}
	} else {
		p.Args = append([]string{"-E", "-L", "-b"}, options[job]...)
	}
	if _, bad := wrap.Check(ctx, call, p); bad != nil {
		return "", bad
	}
	if platform.CheckRegularInput(path) != nil {
		return "", reject(call, "FILE_INPUT", "input")
	}
	if job == "inside" {
		if bad := integrity(ctx, call, p); bad != nil {
			return "", bad
		}
	}
	p.Args = append(p.Args, "--", platform.FileArg(path))
	end, bad := wrap.Exec(ctx, call, p)
	if bad != nil {
		return "", bad
	}
	if end.Exit != 0 {
		if job == "check" && end.Exit == 1 {
			if d := diagnostic(job, string(end.Stderr)); d != nil {
				return "", reject(call, d.code, d.key)
			}
		}
		out := end.Failed()
		return "", &out
	}
	if !strings.HasSuffix(string(end.Stdout), "\n") {
		out := end.Malformed()
		return "", &out
	}
	value := strings.TrimSuffix(string(end.Stdout), "\n")
	if job == "inside" {
		if d := diagnostic(job, value); d != nil && d.code != contract.Runtime {
			return "", reject(call, d.code, d.key)
		}
	}
	if v, ok := decode(job, value); ok {
		return v, nil
	}
	out := end.Malformed()
	return "", &out
}

func reject(call provider.Call, code contract.Code, key string) *contract.Outcome {
	out := provider.Fail(call, code, "file.error."+key, "file.hint."+key, nil)
	return &out
}

func decode(job, s string) (string, bool) {
	if s == "" || !utf8.ValidString(s) || strings.ContainsAny(s, "\x00\r") {
		return "", false
	}
	if job == "check" {
		for _, line := range strings.Split(s, "\n") {
			if !strings.HasSuffix(line, ": OK") || len(line) <= 4 {
				return "", false
			}
		}
		return s, true
	}
	if strings.Contains(s, "\n") {
		return "", false
	}
	switch job {
	case "sum":
		s = strings.TrimPrefix(s, "\\")
		if !digest.MatchString(s) {
			return "", false
		}
		return s[:64], true
	case "mime":
		return s, media.MatchString(s)
	case "encoding":
		return s, charset.MatchString(s)
	case "apple":
		return s, len(s) == 8
	case "inside":
		return s, diagnostic(job, s) == nil
	default:
		return s, strings.TrimSpace(s) != ""
	}
}
