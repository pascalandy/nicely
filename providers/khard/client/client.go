// Package client isolates Khard writes from the user's address books.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Result struct {
	Text, Output string
	Bytes        int64
	Overwrite    bool
}

func invalid(c provider.Call) *contract.Outcome {
	o := provider.Fail(c, contract.UsageInvalid, "khard.invalid", "khard.hint", nil)
	return &o
}

func failure(c provider.Call) *contract.Outcome {
	o := provider.Fail(c, contract.Runtime, "khard.failure", "khard.retry", nil)
	return &o
}

func Run(ctx context.Context, c provider.Call, manifest []byte) (Result, *contract.Outcome) {
	var r Result
	p := wrap.Program{Name: "khard", Manifest: manifest, Timeout: 30 * time.Second, Env: map[string]string{"LC_ALL": "C", "PYTHONUTF8": "1"}}
	if _, problem := wrap.Check(ctx, c, p); problem != nil {
		return r, problem
	}
	op := strings.TrimPrefix(c.Path, "khard ")
	if op == "move" || op == "remove" {
		return books(ctx, c, p, op)
	}
	if op != "template" && platform.CheckRegularInput(c.Args[0]) != nil {
		return r, invalid(c)
	}
	switch op {
	case "new", "copy", "export", "show", "pretty", "yaml", "template":
		return single(ctx, c, p, op)
	}
	p.Args = []string{"-c", platform.FileArg(c.Args[0]), op}
	if op != "filename" && op != "addressbooks" {
		p.Args = append(p.Args, "-p")
	}
	if op == "email" {
		p.Args = append(p.Args, "--remove-first-line")
	}
	if len(c.Args) > 1 {
		p.Args = append(p.Args, "--", c.Args[1])
	}
	end, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return r, problem
	}
	// sources/captures.txt distinguishes a silent miss from a broken book.
	if end.Exit == 1 && len(end.Stdout) == 0 && len(end.Stderr) == 0 && op != "addressbooks" {
		return r, nil
	}
	if end.Exit != 0 {
		return r, failed(c, end)
	}
	r.Text = string(end.Stdout)
	if !report(op, r.Text) {
		o := end.Malformed()
		return r, &o
	}
	return r, nil
}

func failed(c provider.Call, e wrap.Ended) *contract.Outcome {
	// sources/captures.txt
	if e.Exit == 1 && bytes.Contains(e.Stderr, []byte(" to the address book ")) && bytes.Contains(e.Stderr, []byte(" is not a directory")) {
		return invalid(c)
	}
	if c.Path == "khard new" && e.Exit == 1 && bytes.Contains(e.Stderr, []byte("You must either enter a name or an organisation")) {
		return invalid(c)
	}
	for _, pattern := range []struct {
		exit int
		text string
	}{{1, "Error: Could not parse file "}, {3, "Error in config file:"}} {
		if e.Exit == pattern.exit && bytes.Contains(e.Stderr, []byte(pattern.text)) {
			return invalid(c)
		}
	}
	o := e.Failed()
	return &o
}

// Preserve complete reports. Embedded tabs and newlines make row boundaries ambiguous.
func report(op, text string) bool {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) || !strings.HasSuffix(text, "\n") || strings.TrimSpace(text) == "" {
		return false
	}
	switch op {
	case "addressbooks":
		return true
	case "filename":
		return strings.HasSuffix(text, ".vcf\n")
	case "birthdays":
		return strings.Contains(text, "\t") && strings.Contains(text, ".")
	case "postaddress":
		return strings.HasPrefix(text, "{") && strings.Count(text, "\t") >= 2
	default:
		return strings.Count(text, "\t") >= 2
	}
}

func card(data []byte) bool {
	s := strings.ToUpper(strings.ReplaceAll(string(data), "\r\n", "\n"))
	s = strings.TrimSuffix(s, "\n")
	return utf8.Valid(data) && !strings.ContainsRune(s, 0) && strings.HasPrefix(s, "BEGIN:VCARD\n") && strings.HasSuffix(s, "\nEND:VCARD") && strings.Count(s, "BEGIN:VCARD") == 1 && strings.Count(s, "END:VCARD") == 1 && strings.Contains(s, "\nVERSION:") && (strings.Contains(s, "\nFN:") || strings.Contains(s, "\nFN;"))
}

func publish(c provider.Call, out platform.FileOutput, data []byte) (int64, *contract.Outcome) {
	size, err := out.Publish(func(path string) error { return os.WriteFile(path, data, 0o600) }, func(reader io.Reader) error {
		got, err := io.ReadAll(reader)
		if err != nil || !bytes.Equal(got, data) || !card(got) {
			return errors.New("invalid staged vCard")
		}
		return nil
	})
	if errors.Is(err, fs.ErrExist) && !out.Replace {
		c.Mode = contract.NonInteractive
		_, o := provider.ConfirmOverwrite(context.Background(), c, out.Path)
		return 0, &o
	}
	if errors.Is(err, fs.ErrInvalid) || errors.Is(err, fs.ErrNotExist) {
		return 0, invalid(c)
	}
	if errors.Is(err, platform.ErrOutputChanged) {
		o := provider.Fail(c, contract.Runtime, "khard.changed", "khard.retry", nil)
		return 0, &o
	}
	if err != nil {
		return 0, failure(c)
	}
	return size, nil
}
