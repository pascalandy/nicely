package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func destination(ctx context.Context, c provider.Call) (platform.FileOutput, *contract.Outcome) {
	out := platform.FileOutput{Path: c.Args[1]}
	if out.Path == "-" || platform.CheckDistinctPaths(c.Args[0], out.Path) != nil {
		return out, invalid(c)
	}
	err := out.Check()
	if errors.Is(err, fs.ErrExist) {
		if c.Flags["force"] != "true" {
			if c.Flags["dry-run"] == "true" {
				c.Mode = contract.NonInteractive
			}
			if ok, o := provider.ConfirmOverwrite(ctx, c, out.Path); !ok {
				return out, &o
			}
		}
		out.Replace = true
		err = out.Check()
	}
	if err != nil {
		return out, invalid(c)
	}
	return out, nil
}

func single(ctx context.Context, c provider.Call, p wrap.Program, op string) (Result, *contract.Outcome) {
	var r Result
	dir, err := os.MkdirTemp("", "khard-")
	if err != nil {
		return r, failure(c)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	source, target := dir+"/source", dir+"/target"
	if os.Mkdir(source, 0o700) != nil || os.Mkdir(target, 0o700) != nil {
		return r, failure(c)
	}
	if config(dir, source, target) != nil {
		return r, failure(c)
	}
	p.Args = []string{"-c", dir + "/config"}
	var srcUID string
	if op != "template" {
		data, err := os.ReadFile(c.Args[0])
		if err != nil || !utf8.Valid(data) || strings.TrimSpace(string(data)) == "" {
			return r, invalid(c)
		}
		if op != "new" && !card(data) {
			return r, invalid(c)
		}
		if op == "copy" {
			srcUID = vcardUID(string(data))
		}
		input := source + "/input.vcf"
		if op == "new" {
			// Khard expects a mapping and raises an exception on scalar YAML.
			var fields map[string]any
			if yaml.Unmarshal(data, &fields) != nil || len(fields) == 0 {
				return r, invalid(c)
			}
			input = dir + "/input.yaml"
		}
		if os.WriteFile(input, data, 0o600) != nil {
			return r, failure(c)
		}
	}
	var out platform.FileOutput
	if op == "new" || op == "copy" || op == "export" {
		var problem *contract.Outcome
		out, problem = destination(ctx, c)
		if problem != nil {
			return r, problem
		}
		r.Output, r.Overwrite = out.Path, out.Replace
	}
	switch op {
	case "new":
		p.Args = append(p.Args, "new", "-a", "Target", "-i", dir+"/input.yaml")
	case "copy":
		p.Args = append(p.Args, "copy", "-a", "Local", "-A", "Target")
	case "template":
		p.Args = append(p.Args, "template")
	default:
		format := op
		if op == "show" || op == "export" {
			format = "vcard"
		}
		p.Args = append(p.Args, "show", "-a", "Local", "--format", format)
		if op == "export" {
			p.Args = append(p.Args, "-o", dir+"/export.vcf")
		}
	}
	end, problem := wrap.Exec(ctx, c, p)
	if problem != nil {
		return r, problem
	}
	if end.Exit != 0 {
		return r, failed(c, end)
	}
	if r.Output == "" {
		r.Text = string(end.Stdout)
		if !validView(op, r.Text) {
			o := end.Malformed()
			return r, &o
		}
		return r, nil
	}
	path := dir + "/export.vcf"
	if op != "export" {
		files, err := os.ReadDir(target)
		if err != nil || len(files) != 1 || !files[0].Type().IsRegular() || !strings.HasSuffix(files[0].Name(), ".vcf") {
			return r, failure(c)
		}
		path = target + "/" + files[0].Name()
	}
	data, err := os.ReadFile(path)
	if err != nil || !card(data) {
		return r, failure(c)
	}
	if op == "new" || op == "copy" {
		newUID := vcardUID(string(data))
		if newUID == "" || (srcUID != "" && newUID == srcUID) {
			return r, failure(c)
		}
	}
	if c.Flags["dry-run"] != "true" {
		r.Bytes, problem = publish(c, out, data)
	}
	return r, problem
}

func validView(op, s string) bool {
	if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return false
	}
	switch op {
	case "show":
		return card([]byte(s))
	case "pretty":
		return strings.HasPrefix(s, "Name: ") && strings.Contains(s, "\nAddress book: ")
	default:
		return strings.HasPrefix(s, "# Contact template for khard version ") && strings.Contains(s, "\nFormatted name") && strings.Contains(s, "\nNote")
	}
}

func config(dir, source, target string) error {
	cfg := "[addressbooks]\n[[Local]]\npath = " + source + "\n[[Target]]\npath = " + target + "\n[general]\neditor = /usr/bin/false\nmerge_editor = /usr/bin/false\n"
	return os.WriteFile(dir+"/config", []byte(cfg), 0o600)
}
