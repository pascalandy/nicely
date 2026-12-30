package client

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func (r Request) Check(ctx context.Context, c provider.Call, m []byte) *contract.Outcome {
	for _, name := range []string{"ffsubsync", "ffmpeg"} {
		if _, out := wrap.Check(ctx, c, wrap.Program{Name: name, Manifest: m, Env: environment()}); out != nil {
			return out
		}
	}
	return nil
}

func (r Request) Write(ctx context.Context, c provider.Call, m []byte) (int64, *contract.Outcome, error) {
	var problem *contract.Outcome
	size, err := r.Output.PublishContext(ctx, func(stage string) error {
		problem = r.Check(ctx, c, m)
		if problem != nil {
			return os.ErrInvalid
		}
		dir, _ := filepath.Split(stage)
		args := []string{}
		if r.Reference != "" {
			ref := dir + "reference" + strings.ToLower(filepath.Ext(r.Reference))
			if err := copyLocal(r.Reference, ref); err != nil {
				return err
			}
			if r.Media {
				ended, out := wrap.Exec(ctx, c, wrap.Program{Name: "ffmpeg", Manifest: m, Env: environment(), Timeout: 105 * time.Second, Args: []string{"-nostdin", "-v", "error", "-xerror", "-protocol_whitelist", "file", "-i", ref, "-map", "0", "-c", "copy", "-f", "null", "-"}})
				problem = out
				// Some truncated containers emit error diagnostics but return success.
				if out != nil || ended.Exit != 0 || len(ended.Stderr) != 0 {
					return io.ErrUnexpectedEOF
				}
			}
			args = append(args, ref)
		}
		if r.Input != "" {
			if err := copyLocal(r.Input, dir+"input.srt"); err != nil {
				return err
			}
			args = append(args, "-i", dir+"input.srt")
		}
		// Six-digit SRT hours fit below this duration. Keep alignment to a constant shift.
		args = append(args, "--strict", "--max-subtitle-seconds", "3600000000", "--no-fix-framerate", "--skip-infer-framerate-ratio")
		if r.Kind != "serialize" {
			args = append(args, "-o", dir+"aligned.srt")
		}
		switch r.Kind {
		case "merge":
			args = append(args, "--merge-with-reference")
		case "offset":
			args = append(args, "--apply-offset-seconds", strconv.FormatFloat(r.Seconds, 'f', -1, 64))
		case "extract":
			args = append(args, "--extract-subs-from-stream", "0:s:0")
		case "serialize":
			args = append(args, "--serialize-speech")
		case "test-case":
			args = append(args, "--make-test-case", "--log-dir-path", dir)
		}
		ended, out := wrap.Exec(ctx, c, wrap.Program{Name: "ffsubsync", Manifest: m, Args: args, Timeout: 105 * time.Second, Env: environment()})
		problem = out
		if out != nil || ended.Exit != 0 {
			return io.ErrUnexpectedEOF
		}
		switch r.Kind {
		case "serialize":
			return copyLocal(dir+"reference.npz", stage)
		case "test-case":
			return r.diagnostic(dir, stage)
		default:
			return copyLocal(dir+"aligned.srt", stage)
		}
	}, r.verify)
	return size, problem, err
}

func environment() map[string]string {
	return map[string]string{"FFREPORT": "", "LC_ALL": "C", "OPENBLAS_NUM_THREADS": "1"}
}

func copyLocal(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}
