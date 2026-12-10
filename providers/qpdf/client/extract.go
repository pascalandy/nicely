package client

import (
	"context"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Extract exports one attachment to a named file using the same publication rules.
func Extract(ctx context.Context, call provider.Call) contract.Outcome {
	// Compensate qpdf's empty-selector success; TestLiveEmptyAttachmentKey.
	if call.Flags["key"] == "" {
		return problem(call, contract.UsageInvalid, call.Printer.T("qpdf.attachment_key"))
	}
	args, err := input(call)
	if err != nil {
		return invalid(call, err)
	}
	output, failure := prepareOutput(call, call.Flags["output"], false)
	if failure != nil {
		return problem(call, failure.Code, failure.Detail)
	}
	if call.Flags["dry-run"] == "true" {
		return invoke(ctx, call, []string{"--version"}, func(end wrap.Ended) contract.Outcome {
			if o := mapped(call, end); o != nil {
				return *o
			}
			return contract.Outcome{Data: plan{true, output, []pending{{"qpdf.attachment", call.Printer.T("qpdf.pending")}}}}
		})
	}
	return invoke(ctx, call, append(args, "--show-attachment="+call.Flags["key"]), func(end wrap.Ended) contract.Outcome {
		if o := mapped(call, end); o != nil {
			return *o
		}
		file, e := os.CreateTemp(filepath.Dir(output), ".ncly-qpdf-*")
		if e != nil {
			return problem(call, contract.Runtime, e.Error())
		}
		defer func() { _ = os.Remove(file.Name()) }()
		_, e = file.Write(end.Stdout)
		if closed := file.Close(); e == nil {
			e = closed
		}
		changed := false
		if e == nil {
			changed, e = publishFile(file.Name(), output, call.Flags["force"] == "true")
		}
		if e != nil {
			return problem(call, contract.Runtime, e.Error())
		}
		if !changed {
			return contract.Outcome{Data: publication{Output: output}}
		}
		return contract.Outcome{Data: publication{Output: output, Changed: true}, Effect: contract.NonRepeatableEffect}
	})
}
