package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

func (r Request) extract(ctx context.Context, c provider.Call, dir string) (result, int, *contract.Outcome) {
	// Check the untrusted MIME filename before giving the tool a staging directory.
	list := r
	list.op = "attachment list"
	list.program.Args = []string{"--config", filepath.Join(dir, "config.toml"), "--json", "attachment", "list", "--mailbox", r.Mailbox, c.Args[3]}
	metadata, _, problem := list.execute(ctx, c)
	if problem != nil {
		return nil, 0, problem
	}
	var filename string
	var size float64
	var sized bool
	for _, entry := range metadata["attachments"].([]any) {
		item := entry.(result)
		if item["id"] == c.Args[4] {
			filename, _ = item["filename"].(string)
			size, sized = item["size"].(float64)
		}
	}
	if filename == "" || filename == "." || filename == ".." || strings.ContainsAny(filename, "/\\") || !sized || size < 0 {
		return nil, 0, invalid(c)
	}
	stage := filepath.Join(dir, "parts")
	if os.Mkdir(stage, 0o700) != nil {
		return nil, 0, runtimeFailure(c)
	}
	r.program.Args = append(r.program.Args, "--dir", stage)
	data, n, problem := r.execute(ctx, c)
	if problem != nil {
		return nil, 0, problem
	}
	if n != 1 {
		return nil, 0, runtimeFailure(c)
	}
	item := data["attachments"].([]any)[0].(result)
	path := filepath.Join(stage, filename)
	if item["id"] != c.Args[4] || item["path"] != path || platform.CheckRegularInput(path) != nil {
		return nil, 0, runtimeFailure(c)
	}
	payload, err := os.ReadFile(path)
	if err != nil || float64(len(payload)) != size {
		return nil, 0, runtimeFailure(c)
	}
	err = r.publish(payload)
	if errors.Is(err, fs.ErrExist) {
		return nil, 0, fail(c, "HIMALAYA_OCCUPIED", "occupied", "new")
	}
	if err != nil {
		return nil, 0, runtimeFailure(c)
	}
	item["path"] = r.output.Path
	return data, n, nil
}

func (r Request) publish(payload []byte) error {
	if len(payload) == 0 {
		// FileOutput.Publish requires nonempty data. Exclusive creation commits the entire empty file.
		f, err := os.OpenFile(r.output.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		return f.Close()
	}
	_, err := r.output.Publish(func(dst string) error { return os.WriteFile(dst, payload, 0o600) }, func(reader io.Reader) error {
		actual, err := io.ReadAll(reader)
		if err == nil && !bytes.Equal(payload, actual) {
			return io.ErrUnexpectedEOF
		}
		return err
	})
	return err
}
