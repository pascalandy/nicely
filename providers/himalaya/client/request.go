// Package client restricts Himalaya to a single generated local account.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Request struct {
	program           wrap.Program
	op, backend, root string
	Mailbox           string
	Change, Extract   bool
	output            platform.FileOutput
}

var messageID = regexp.MustCompile(`^[^./\\\p{C}\s-][^/\\\p{C}]*$`)

var name = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_ .,@:+-]*$`)

func fail(c provider.Call, code contract.Code, msg, hint string) *contract.Outcome {
	out := provider.Fail(c, code, "himalaya."+msg, "himalaya."+hint, nil)
	return &out
}

func invalid(c provider.Call) *contract.Outcome {
	return fail(c, contract.UsageInvalid, "invalid", "hint")
}

func runtimeFailure(c provider.Call) *contract.Outcome {
	return fail(c, contract.Runtime, "runtime", "retry")
}

func Prepare(ctx context.Context, c provider.Call, manifest []byte) (Request, *contract.Outcome) {
	r := Request{op: strings.TrimPrefix(c.Path, "himalaya ")}
	r.program = wrap.Program{Name: "himalaya", Manifest: manifest, Timeout: 30 * time.Second, Env: map[string]string{"HIMALAYA_CONFIG": "", "RUST_LOG": "off"}}
	check, problem := wrap.Check(ctx, c, r.program)
	if problem != nil {
		return r, problem
	}
	if check.Version != "2.2.1" {
		return r, fail(c, contract.PrereqMissing, "version", "install")
	}
	r.backend, r.root = c.Args[0], c.Args[1]
	if r.backend != "mbox" && r.backend != "maildir" || strings.ContainsAny(r.root, "$~\r\n") {
		return r, invalid(c)
	}
	info, err := os.Stat(r.root)
	if err != nil || !info.IsDir() {
		return r, invalid(c)
	}
	if !r.arguments(c) || !r.validMailboxes(c) {
		return r, invalid(c)
	}
	if r.Extract {
		if err := r.output.Check(); err != nil {
			if errors.Is(err, fs.ErrExist) {
				return r, fail(c, "HIMALAYA_OCCUPIED", "occupied", "new")
			}
			return r, invalid(c)
		}
	}
	return r, nil
}

func (r *Request) arguments(c provider.Call) bool {
	a := c.Args[2:]
	args := strings.Fields(r.op)
	if len(a) > 0 && r.op != "message compose" {
		r.Mailbox = a[0]
		if !name.MatchString(r.Mailbox) {
			return false
		}
		if r.op != "message copy" && r.op != "message move" {
			args = append(args, "--mailbox", r.Mailbox)
		}
		a = a[1:]
	}
	if len(a) > 0 && r.op != "message compose" && r.op != "message add" && r.op != "envelope search" && !messageID.MatchString(a[0]) {
		return false
	}
	switch r.op {
	case "message compose":
		args = append(args, "--to="+a[0], "--subject="+a[1], "--body="+a[2])
	case "envelope search":
		args = append(args, "--", a[0])
	case "message add":
		if platform.CheckRegularInput(a[0]) != nil || !validMail(a[0], false) {
			return false
		}
		args = append(args, "--", platform.FileArg(a[0]))
		r.Change = true
	case "message copy", "message move":
		if !name.MatchString(a[1]) || strings.EqualFold(a[1], r.Mailbox) {
			return false
		}
		args = append(args, "--from", r.Mailbox, "--to", a[1], a[0])
		r.Change = true
	case "flag add", "flag remove", "flag set":
		if !slices.Contains([]string{"seen", "answered", "flagged", "draft"}, a[1]) {
			return false
		}
		args = append(args, "--flag", a[1], a[0])
		r.Change = true
	case "attachment download":
		if !name.MatchString(a[1]) {
			return false
		}
		r.Extract = true
		r.output.Path = a[2]
		args = append(args, a[0], a[1])
	default:
		args = append(args, a...)
		r.Change = r.op == "message delete"
	}
	if save := c.Flags["save"]; save != "" {
		if !name.MatchString(save) {
			return false
		}
		args = append(args, "--save", save)
		r.Change = true
		r.Mailbox = save
	}
	if c.Flags["raw"] == "true" {
		args = append(args, "--raw")
	}
	r.program.Args = args
	return true
}
