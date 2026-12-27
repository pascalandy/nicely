// Package client isolates each headless LibreOffice operation.
package client

import (
	"bytes"
	"context"
	"io"
	"net/url"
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

type Request struct {
	Input, Output    string
	Scripts, Preview bool
}
type Result struct {
	Text  string
	Bytes int64
}

func Run(ctx context.Context, call provider.Call, manifest []byte, r Request) (Result, *contract.Outcome) {
	fail := func(code contract.Code, key string) (Result, *contract.Outcome) {
		o := provider.Fail(call, code, "libreoffice."+key, "libreoffice.hint", nil)
		return Result{}, &o
	}
	if strings.Contains(r.Input, "://") || platform.CheckRegularInput(r.Input) != nil || !validInput(r.Input) {
		return fail("LIBREOFFICE_INVALID_INPUT", "invalid")
	}
	dest := platform.FileOutput{Path: r.Output}
	ext := strings.TrimPrefix(filepath.Ext(r.Output), ".")
	if r.Output != "" {
		switch ext {
		case "pdf", "docx", "odt", "rtf", "html", "txt", "epub", "xlsx", "ods", "csv", "pptx", "odp", "png", "jpg", "svg":
		default:
			return fail(contract.UsageInvalid, "usage")
		}
		if strings.Contains(r.Output, "://") || platform.CheckDistinctPaths(r.Input, r.Output) != nil {
			return fail(contract.UsageInvalid, "usage")
		}
		if _, err := os.Lstat(r.Output); err == nil {
			return fail("LIBREOFFICE_OCCUPIED", "occupied")
		}
		if dest.Check() != nil {
			return fail(contract.UsageInvalid, "usage")
		}
	}
	prog := wrap.Program{Name: "soffice", Manifest: manifest, Timeout: 90 * time.Second}
	for _, name := range []string{"basename", "dirname", "ls", "uname", "grep", "sed", "soffice"} {
		check := prog
		check.Name = name
		if _, bad := wrap.Check(ctx, call, check); bad != nil {
			return Result{}, bad
		}
	}
	if r.Preview {
		return Result{}, nil
	}
	dir, err := os.MkdirTemp("", "office-")
	if err != nil {
		return fail(contract.Runtime, "runtime")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	profile := url.URL{Scheme: "file", Path: filepath.Join(dir, "profile")}
	// LibreOffice otherwise changes the text encoding with the host locale.
	prog.Env = map[string]string{"LC_ALL": "C.UTF-8", "LANG": "C.UTF-8"}
	prog.Args = []string{"-env:UserInstallation=" + profile.String(), "--headless"}
	out := filepath.Join(dir, "out")
	switch {
	case r.Output != "":
		if os.Mkdir(out, 0o700) != nil {
			return fail(contract.Runtime, "runtime")
		}
		prog.Args = append(prog.Args, "--convert-to", ext, "--outdir", out)
	case r.Scripts:
		prog.Args = append(prog.Args, "--script-cat")
	default:
		prog.Args = append(prog.Args, "--cat")
	}
	prog.Args = append(prog.Args, platform.FileArg(r.Input))
	end, bad := wrap.Exec(ctx, call, prog)
	if bad != nil {
		return Result{}, bad
	}
	// See intake.toml, missing document probe. Fontconfig warnings are harmless.
	if bytes.Contains(end.Stderr, []byte("source file could not be loaded")) {
		return fail("LIBREOFFICE_INVALID_INPUT", "invalid")
	}
	if end.Exit != 0 {
		o := end.Failed()
		return Result{}, &o
	}
	if r.Output == "" {
		if !utf8.Valid(end.Stdout) || len(end.Stdout) == 0 || r.Scripts && !bytes.Contains(end.Stdout, []byte("Libraries:")) {
			o := end.Malformed()
			return Result{}, &o
		}
		return Result{Text: string(end.Stdout)}, nil
	}
	files, err := os.ReadDir(out)
	base := filepath.Base(r.Input)
	name := strings.TrimSuffix(base, filepath.Ext(base)) + "." + ext
	if err != nil || len(files) != 1 || files[0].Name() != name || !files[0].Type().IsRegular() {
		return fail(contract.Runtime, "runtime")
	}
	size, err := dest.Publish(func(stage string) error {
		src, err := os.Open(filepath.Join(out, name))
		if err != nil {
			return err
		}
		defer func() { _ = src.Close() }()
		dst, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(dst, src)
		closed := dst.Close()
		if err != nil {
			return err
		}
		return closed
	}, func(reader io.Reader) error { return verifyOutput(reader, ext) })
	if err != nil {
		return fail(contract.Runtime, "runtime")
	}
	return Result{Bytes: size}, nil
}
