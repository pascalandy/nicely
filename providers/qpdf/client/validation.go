package client

import (
	"errors"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

type inputError string

func (e inputError) Error() string { return string(e) }

func invalid(call provider.Call, err error) contract.Outcome {
	var issue inputError
	if errors.As(err, &issue) {
		return problem(call, contract.UsageInvalid, call.Printer.T(string(issue)))
	}
	return problem(call, contract.UsageInvalid, err.Error())
}

func dependencies(call provider.Call) error {
	for _, flag := range []string{"user-password-file", "owner-password-file", "bits", "accessibility", "annotate", "assemble", "extract", "form", "modify-other", "modify", "print", "use-aes", "cleartext-metadata", "allow-insecure", "force-r5", "force-v4", "static-aes-iv"} {
		if call.Flags[flag] != "" && call.Flags["encrypt"] != "true" {
			return inputError("qpdf.encrypt_inputs")
		}
	}
	if call.Flags["encrypt"] == "true" && (call.Flags["user-password-file"] == "" || call.Flags["owner-password-file"] == "") {
		return inputError("qpdf.encrypt_inputs")
	}
	for _, pair := range [][2]string{{"collate", "pages-file"}, {"replace", "attachments-file"}, {"encryption-password-file", "copy-encryption"}, {"json-stream-data", "export-json"}, {"test-json-schema", "export-json"}, {"linearize-pass1", "linearize"}} {
		if call.Flags[pair[0]] != "" && call.Flags[pair[1]] == "" {
			return inputError("qpdf.dependent_inputs")
		}
	}
	if call.Flags["prefix"] != "" && len(call.Lists["copy-attachments-from"]) == 0 {
		return inputError("qpdf.dependent_inputs")
	}
	if (len(call.Lists["json-key"]) > 0 || len(call.Lists["json-object"]) > 0) && call.Flags["export-json"] != "true" {
		return inputError("qpdf.dependent_inputs")
	}
	return nil
}

func outputCheck(call provider.Call, file string) ([]string, error) {
	args := []string{file, "--check"}
	password := call.Flags["password-file"]
	if call.Flags["encrypt"] == "true" {
		password = call.Flags["owner-password-file"]
		owner, err := passwordFile(password)
		if err != nil {
			return nil, err
		}
		if owner == "" {
			password = call.Flags["user-password-file"]
		}
	}
	if call.Flags["copy-encryption"] != "" {
		password = call.Flags["encryption-password-file"]
	}
	if password != "" {
		args = append(args, "--password-file="+password)
	}
	if mode := call.Flags["password-mode"]; mode != "" {
		args = append(args, "--password-mode="+mode)
	}
	if call.Flags["password-is-hex-key"] == "true" && call.Flags["encrypt"] != "true" && call.Flags["copy-encryption"] == "" && call.Flags["decrypt"] != "true" {
		args = append(args, "--password-is-hex-key")
	}
	for _, flag := range []string{"warning-exit-0", "no-warn"} {
		if call.Flags[flag] == "true" {
			args = append(args, "--"+flag)
		}
	}
	return args, nil
}

func invalidOutput(call provider.Call, outcome contract.Outcome) contract.Outcome {
	if outcome.Signal != contract.NoSignal || len(outcome.Errors) == 0 {
		return outcome
	}
	for i, issue := range outcome.Errors {
		if issue.Code == "QPDF_FAILED" || issue.Code == "QPDF_WARNINGS" {
			outcome.Errors[i] = contract.Problem{Code: "QPDF_INVALID_OUTPUT", Message: call.Printer.T("qpdf.invalid_output", map[string]any{"Detail": issue.Message}), Hint: call.Printer.T("qpdf.invalid_output_hint")}
		}
	}
	return outcome
}
