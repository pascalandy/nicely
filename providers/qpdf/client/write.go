package client

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type publication struct {
	Output  string `json:"output"`
	Changed bool   `json:"changed"`
}
type pending struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}
type plan struct {
	DryRun  bool      `json:"dry_run"`
	Output  string    `json:"output"`
	Pending []pending `json:"pending_checks"`
}

// Write stages every output beside its destination and publishes only a complete result.
// A split or external stream export publishes one directory, so no partial set is reusable.
func Write(ctx context.Context, call provider.Call) contract.Outcome {
	args, err := writeOptions(call)
	if err != nil {
		return problem(call, contract.UsageInvalid, err.Error())
	}
	output := call.Flags["output"]
	folder := call.Flags["output-dir"] != ""
	if folder {
		output = call.Flags["output-dir"]
	}
	if call.Flags["output"] != "" && folder {
		return problem(call, contract.UsageInvalid, call.Printer.T("qpdf.output"))
	}
	output, failure := prepareOutput(call, output, folder)
	if failure != nil {
		return problem(call, failure.Code, failure.Detail)
	}
	force := call.Flags["force"] == "true"
	if needsConfirmation(call) && !force {
		return problem(call, contract.ConfirmationRequired, call.Printer.T("qpdf.confirm"))
	}
	if (call.Flags["split-pages"] != "" || call.Flags["json-stream-data"] == "file" || call.Flags["linearize-pass1"] == "true") && !folder {
		return problem(call, contract.UsageInvalid, call.Printer.T("qpdf.folder"))
	}
	if folder && call.Flags["replace-input"] == "true" {
		return problem(call, contract.UsageInvalid, call.Printer.T("qpdf.output"))
	}
	var source string
	if call.Flags["empty"] != "true" {
		var readErr error
		source, readErr = regular(call.Flags["input"])
		if readErr != nil {
			return problem(call, contract.UsageInvalid, readErr.Error())
		}
	}
	if call.Flags["replace-input"] == "true" && source != output {
		return problem(call, contract.UsageInvalid, call.Printer.T("qpdf.in_place"))
	}
	if call.Flags["dry-run"] == "true" {
		return invoke(ctx, call, []string{"--version"}, func(end wrap.Ended) contract.Outcome {
			if o := mapped(call, end); o != nil {
				return *o
			}
			return contract.Outcome{Data: plan{true, output, []pending{{"qpdf.write", call.Printer.T("qpdf.pending")}}}}
		})
	}
	stage, err := os.MkdirTemp(filepath.Dir(output), ".ncly-qpdf-*")
	if err != nil {
		return problem(call, contract.Runtime, err.Error())
	}
	defer func() { _ = os.RemoveAll(stage) }()
	result := filepath.Join(stage, "result")
	if folder {
		if err = os.Mkdir(result, 0o700); err != nil {
			return problem(call, contract.Runtime, err.Error())
		}
		result = filepath.Join(result, "document.pdf")
	}
	jsonOutput := call.Flags["export-json"] == "true"
	if jsonOutput {
		result = strings.TrimSuffix(result, ".pdf") + ".json"
	}
	job := struct {
		Input  string  `json:"inputFile,omitempty"`
		Empty  *string `json:"empty,omitempty"`
		Output string  `json:"outputFile,omitempty"`
	}{Input: source, Output: result}
	if source == "" {
		empty := ""
		job.Empty = &empty
	}
	if call.Flags["replace-input"] == "true" {
		readErr := copyPDF(source, result)
		if readErr != nil {
			return problem(call, contract.Runtime, readErr.Error())
		}
		job.Input, job.Output = result, ""
		args = append(args, "--replace-input")
	}
	data, err := json.Marshal(job)
	if err == nil {
		err = os.WriteFile(filepath.Join(stage, "job.json"), data, 0o600)
	}
	if err != nil {
		return problem(call, contract.Runtime, err.Error())
	}
	if call.Flags["linearize-pass1"] == "true" {
		args = append(args, "--linearize-pass1="+filepath.Join(filepath.Dir(result), "pass1.pdf"))
	}
	if call.Flags["json-stream-data"] == "file" {
		args = append(args, "--json-stream-prefix="+filepath.Join(filepath.Dir(result), "stream"))
	}
	args = append([]string{"--job-json-file=" + filepath.Join(stage, "job.json")}, args...)
	o := invoke(ctx, call, args, func(end wrap.Ended) contract.Outcome {
		if o := mapped(call, end); o != nil {
			return *o
		}
		return contract.Outcome{}
	})
	if len(o.Errors) > 0 || o.Signal != contract.NoSignal {
		return o
	}
	if jsonOutput {
		if finishJSONExport(call, result, output) != nil {
			return problem(call, contract.Runtime, call.Printer.T("qpdf.verify"))
		}
	} else {
		files := []string{result}
		if folder && call.Flags["split-pages"] != "" {
			files, err = filepath.Glob(filepath.Join(filepath.Dir(result), "*.pdf"))
			if err != nil || len(files) == 0 {
				return problem(call, contract.Runtime, call.Printer.T("qpdf.verify"))
			}
		}
		for _, file := range files {
			check := []string{file, "--check"}
			if call.Flags["encrypt"] == "true" {
				check = append(check, "--password-file="+call.Flags["owner-password-file"])
			} else if call.Flags["password-file"] != "" {
				check = append(check, "--password-file="+call.Flags["password-file"])
			}
			if call.Flags["copy-encryption"] != "" && call.Flags["encryption-password-file"] != "" {
				check = append(check, "--password-file="+call.Flags["encryption-password-file"])
			}
			// qpdf creates zero-page PDFs but --check rejects them. Count first.
			count := append([]string{}, check...)
			count[1] = "--show-npages"
			pageCount := -1
			counted := invoke(ctx, call, count, func(end wrap.Ended) contract.Outcome {
				if o := mapped(call, end); o != nil {
					return *o
				}
				n, parseErr := strconv.Atoi(strings.TrimSpace(string(end.Stdout)))
				if parseErr != nil || n < 0 {
					return end.Malformed()
				}
				pageCount = n
				return contract.Outcome{}
			})
			if len(counted.Errors) > 0 || counted.Signal != contract.NoSignal {
				return counted
			}
			if pageCount == 0 {
				continue
			}
			verified := invoke(ctx, call, check, func(end wrap.Ended) contract.Outcome {
				if o := mapped(call, end); o != nil {
					return *o
				}
				return contract.Outcome{}
			})
			if len(verified.Errors) > 0 || verified.Signal != contract.NoSignal {
				return verified
			}
		}
	}
	from := result
	if folder {
		from = filepath.Dir(result)
	}
	changed := true
	if folder {
		err = publishDirectory(from, output)
	} else {
		changed, err = publishFile(from, output, force)
	}
	if err != nil {
		return problem(call, contract.Runtime, err.Error())
	}
	if !changed {
		return contract.Outcome{Data: publication{output, false}}
	}
	return contract.Outcome{Data: publication{output, true}, Effect: contract.NonRepeatableEffect}
}
