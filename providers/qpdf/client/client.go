// Package client owns qpdf invocation, decoding, and its error map.
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Failure is a typed qpdf or preparation failure with one stable code.
type Failure struct {
	Code   contract.Code
	Detail string
}

func (f *Failure) Error() string { return f.Detail }

func problem(call provider.Call, code contract.Code, detail string) contract.Outcome {
	data := map[string]any{"Detail": detail}
	return contract.Outcome{Errors: []contract.Problem{{
		Code:    code,
		Message: call.Printer.T("qpdf.failure", data), Hint: call.Printer.T("qpdf.failure_hint"),
	}}}
}

// Run invokes one bounded operation. Arguments come only from typed declarations.
// Argument files keep document passwords out of the process argument list.
func invoke(ctx context.Context, call provider.Call, args []string, decode func(wrap.Ended) contract.Outcome) contract.Outcome {
	file, err := os.CreateTemp("", "ncly-qpdf-args-*")
	if err != nil {
		return problem(call, contract.Runtime, err.Error())
	}
	defer func() { _ = os.Remove(file.Name()) }()
	for _, arg := range args {
		if strings.ContainsAny(arg, "\r\n\x00") || strings.HasPrefix(arg, "@") {
			_ = file.Close()
			return problem(call, contract.UsageInvalid, call.Printer.T("qpdf.argument"))
		}
		if _, err = fmt.Fprintln(file, arg); err != nil {
			break
		}
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return problem(call, contract.Runtime, err.Error())
	}
	return wrap.Run(ctx, call, wrap.Program{
		Name: "qpdf", Args: []string{"@" + file.Name()},
		Env: map[string]string{"LC_ALL": "C", "QPDF_ZOPFLI": ""}, Timeout: 60 * time.Second,
		OutputLimit: 16_000_000, Input: call.Flags["input"],
	}, decode)
}

// Error patterns are confined to this table. Evidence: TestLiveFailures.
var errorPatterns = []struct {
	pattern *regexp.Regexp
	code    contract.Code
}{
	{regexp.MustCompile(`invalid password`), "QPDF_PASSWORD_REJECTED"},
	{regexp.MustCompile(`attachment .* not found`), "QPDF_ATTACHMENT_MISSING"},
}

// mapped follows intake exits. Every unmapped exit becomes RUNTIME, never a pass-through.
func mapped(call provider.Call, end wrap.Ended) *contract.Outcome {
	if end.Exit == 0 {
		return nil
	}
	code := contract.Runtime
	detail := call.Printer.T("qpdf.tool_failed")
	if end.Exit == 2 {
		code = "QPDF_FAILED"
		for _, row := range errorPatterns {
			if row.pattern.Match(end.Stderr) {
				code = row.code
				break
			}
		}
	}
	if end.Exit == 3 {
		code = "QPDF_WARNINGS"
	}
	o := problem(call, code, detail)
	return &o
}

func regular(name string) (string, error) {
	path, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", &Failure{contract.UsageInvalid, path}
	}
	return path, nil
}

func input(call provider.Call) ([]string, error) {
	path, err := regular(call.Flags["input"])
	if err != nil {
		return nil, err
	}
	args := []string{path}
	if file := call.Flags["password-file"]; file != "" {
		path, err = regular(file)
		if err != nil {
			return nil, err
		}
		args = append(args, "--password-file="+path)
	}
	return args, nil
}

// Pages decodes a count rather than exposing qpdf's human output as data.
func Pages(ctx context.Context, call provider.Call) contract.Outcome {
	args, err := input(call)
	if err != nil {
		return problem(call, contract.UsageInvalid, err.Error())
	}
	return invoke(ctx, call, append(args, "--show-npages"), func(end wrap.Ended) contract.Outcome {
		if o := mapped(call, end); o != nil {
			return *o
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(end.Stdout)))
		if err != nil || n < 0 {
			return end.Malformed()
		}
		return contract.Outcome{Data: struct {
			Pages int `json:"pages"`
		}{n}}
	})
}

// Password distinguishes qpdf's status exits from ordinary failures.
func Password(ctx context.Context, call provider.Call, encryptedOnly bool) contract.Outcome {
	args, err := input(call)
	if err != nil {
		return problem(call, contract.UsageInvalid, err.Error())
	}
	flag := "--requires-password"
	if encryptedOnly {
		flag = "--is-encrypted"
	}
	return invoke(ctx, call, append(args, flag), func(end wrap.Ended) contract.Outcome {
		if len(end.Stderr) != 0 {
			if o := mapped(call, end); o != nil {
				return *o
			}
		}
		if end.Exit != 0 && end.Exit != 2 && (encryptedOnly || end.Exit != 3) {
			return end.Failed()
		}
		return contract.Outcome{Data: struct {
			Encrypted bool `json:"encrypted"`
			Required  bool `json:"requires_password"`
		}{
			end.Exit != 2, !encryptedOnly && end.Exit == 0,
		}}
	})
}

// Inspect returns the documented JSON object. PDF objects remain JSON values.
func Inspect(ctx context.Context, call provider.Call) contract.Outcome {
	if _, err := selectedObjects(call.Lists["object"]); err != nil {
		return problem(call, contract.UsageInvalid, err.Error())
	}
	args, err := input(call)
	if err != nil {
		return problem(call, contract.UsageInvalid, err.Error())
	}
	args = append(args, "--json=2")
	needsDates := len(call.Lists["key"]) == 0 || slices.Contains(call.Lists["key"], "attachments")
	for _, key := range call.Lists["key"] {
		args = append(args, "--json-key="+key)
	}
	addedObjects := needsDates && len(call.Lists["key"]) > 0 && !slices.Contains(call.Lists["key"], "qpdf")
	if addedObjects {
		args = append(args, "--json-key=qpdf")
	}
	for _, obj := range call.Lists["object"] {
		args = append(args, "--json-object="+obj)
	}
	if call.Flags["show-key"] == "true" {
		args = append(args, "--show-encryption-key")
	}
	if call.Flags["validate-schema"] == "true" {
		args = append(args, "--test-json-schema")
	}
	return invoke(ctx, call, args, func(end wrap.Ended) contract.Outcome {
		if o := mapped(call, end); o != nil {
			return *o
		}
		var data map[string]json.RawMessage
		if err := json.Unmarshal(end.Stdout, &data); err != nil || data == nil {
			return end.Malformed()
		}
		var header struct {
			Version    int `json:"version"`
			Parameters *struct {
				DecodeLevel string `json:"decodelevel"`
			} `json:"parameters"`
		}
		if json.Unmarshal(end.Stdout, &header) != nil || header.Version != 2 || header.Parameters == nil || header.Parameters.DecodeLevel == "" {
			return end.Malformed()
		}
		for _, key := range call.Lists["key"] {
			if _, ok := data[key]; !ok {
				return end.Malformed()
			}
		}
		if needsDates {
			original := data["qpdf"]
			if len(call.Lists["object"]) > 0 {
				base, e := input(call)
				if e != nil {
					return end.Malformed()
				}
				lookup := invoke(ctx, call, append(base, "--json=2", "--json-key=qpdf"), func(objects wrap.Ended) contract.Outcome {
					if o := mapped(call, objects); o != nil {
						return *o
					}
					var table map[string]json.RawMessage
					if json.Unmarshal(objects.Stdout, &table) != nil {
						return objects.Malformed()
					}
					data["qpdf"] = table["qpdf"]
					return contract.Outcome{}
				})
				if len(lookup.Errors) > 0 || lookup.Signal != contract.NoSignal {
					return lookup
				}
			}
			if attachmentDates(data) != nil {
				return end.Malformed()
			}
			if addedObjects {
				delete(data, "qpdf")
			} else {
				data["qpdf"] = original
			}
		}
		return contract.Outcome{Data: struct {
			Document map[string]json.RawMessage `json:"document"`
		}{data}}
	})
}

// Report preserves a diagnostic as text. It never interprets that text as state.
func Report(ctx context.Context, call provider.Call, flag string) contract.Outcome {
	args, err := input(call)
	if err != nil {
		return problem(call, contract.UsageInvalid, err.Error())
	}
	if flag == "show-object" {
		if _, err := selectedObjects([]string{call.Flags["object"]}); err != nil {
			return problem(call, contract.UsageInvalid, err.Error())
		}
		flag += "=" + call.Flags["object"]
	}
	args = append(args, "--"+flag)
	if call.Flags["with-images"] == "true" {
		args = append(args, "--with-images")
	}
	if call.Flags["show-key"] == "true" {
		args = append(args, "--show-encryption-key")
	}
	if call.Flags["stream"] != "" {
		args = append(args, "--"+call.Flags["stream"]+"-stream-data")
	}
	return invoke(ctx, call, args, func(end wrap.Ended) contract.Outcome {
		if o := mapped(call, end); o != nil {
			return *o
		}
		_, err := call.Stdout.Write(end.Stdout)
		if err != nil {
			return problem(call, contract.Runtime, err.Error())
		}
		return contract.Outcome{}
	})
}
