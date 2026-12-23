// Package provider exercises every display sink and look-alike case for catalogtext.
package provider

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/analysis/catalogtext/testdata/cases/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	sdkprovider "github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
	"github.com/spf13/cobra"
)

const hardcodedTitle = "Compression settings"

// BadProblemSinks checks Problem, tui, Cobra, pflag, and PrintLine sinks.
func BadProblemSinks(call sdkprovider.Call) contract.Outcome {
	cmd := &cobra.Command{
		Use:   "demo",
		Short: "Compress a file",       // want "hardcoded English prose"
		Long:  "Longer prose message.", // want "hardcoded English prose"
	}
	cmd.Flags().String("level", "", "Compression level") // want "hardcoded English prose"

	_ = tui.Fact{Label: "Output", Value: "/tmp/out.gz"}                                // want "hardcoded text"
	_ = tui.Fact{Label: call.Printer.T("ok.label"), Value: "Compression failed badly"} // want "hardcoded English prose"
	_ = tui.Section{Title: hardcodedTitle}                                             // want "hardcoded English prose"
	_ = tui.Checks(nil, "hint:")                                                       // want "hardcoded English prose"
	_ = tui.Problems(nil, nil, nil, "hint:")                                           // want "hardcoded English prose"
	sdkprovider.PrintLine(call, "Done")                                                // want "hardcoded text"

	return contract.Outcome{
		Errors: []contract.Problem{{
			Code:    contract.UsageInvalid,
			Message: "Apple gzip is not supported", // want "hardcoded English prose"
			Hint:    "brew install gzip",           // want "hardcoded English prose"
		}},
	}
}

// BadCrossPackageFields checks struct fields tainted in another package.
func BadCrossPackageFields(call sdkprovider.Call, u *client.UsageError, tr *client.TrainingError, sp *client.SpecError) contract.Outcome {
	_ = call.Printer.T("demo.usage", map[string]any{
		"Detail": i18n.Clip(u.Detail), // want "hardcoded English prose"
	})
	_ = call.Printer.T("demo.raw", map[string]any{
		"Detail": i18n.Clip(u.Raw), // want "raw err\\.Error\\(\\)"
	})
	_ = sdkprovider.Fail(call, contract.UsageInvalid, "demo.train", "demo.hint", map[string]any{
		"Detail": tr.Detail, // want "hardcoded English prose"
	})
	data := map[string]any{}
	data["Detail"] = sp.Detail
	return sdkprovider.Fail(call, contract.UsageInvalid, "demo.spec", "demo.hint", data) // want "template data carries hardcoded English prose"
}

// BadStreamWrites checks direct writes, builders, and raw errors on human streams.
func BadStreamWrites(call sdkprovider.Call, w io.Writer, err error) {
	_, _ = fmt.Fprintln(call.Stdout, "Converted the file.") // want "hardcoded English prose"
	_, _ = fmt.Fprintf(call.Stderr, "failed: %s\n", "x")    // want "hardcoded English prose"
	_, _ = fmt.Fprintln(call.Stderr, err)                   // want "human stream write formats raw error directly"
	_, _ = io.WriteString(w, err.Error())                   // want "raw err\\.Error\\(\\)"

	var b strings.Builder
	b.WriteString("Building summary for user")
	_, _ = io.WriteString(call.Stdout, b.String()) // want "hardcoded English prose"
}

// BadOutsideErrorMisuse refuses wrapping Nicely's own prose errors in OutsideError.
func BadOutsideErrorMisuse(call sdkprovider.Call, name string) {
	own := errors.New("bad option value")
	_ = call.Printer.T("demo.err", map[string]any{"Detail": i18n.OutsideError(own)}) // want "i18n\\.OutsideError is only for outside errors"

	fmtErr := fmt.Errorf("option %s is invalid", name)
	_ = i18n.OutsideError(fmtErr) // want "i18n\\.OutsideError is only for outside errors"

	fromClient := client.OwnValidationError()
	_ = i18n.OutsideError(fromClient) // want "i18n\\.OutsideError is only for outside errors"

	fromClientFmt := client.OwnFormattedError(name)
	_ = i18n.OutsideError(fromClientFmt) // want "i18n\\.OutsideError is only for outside errors"
}

// BadLocalWrapper reports at the caller of a local display wrapper, not its body.
func helperProblem(msg string) contract.Problem {
	return contract.Problem{Code: contract.UsageInvalid, Message: msg}
}

func localDisplay(s string) string { return sdkprovider.Display(s) }

func BadCallerOfWrapper(call sdkprovider.Call, u *client.UsageError) contract.Problem {
	_ = call.Printer.T("demo.bad_pass", map[string]any{"Detail": localDisplay(u.Detail)}) // want "hardcoded English prose"
	return helperProblem("invalid argument count")                                        // want "hardcoded English prose"
}

// GoodCases verifies that clean translations, command hints, outside errors,
// stderr lines, internal errors, buffers, panics, and completion debug logs pass.
func goodCases(call sdkprovider.Call, cmd *cobra.Command, u *client.UsageError, path string) contract.Outcome {
	// Translated text and technical template values.
	sdkprovider.PrintLine(call, call.Printer.T("demo.done", map[string]any{
		"Tool": "ffmpeg",
		"Flag": "--level",
		"Path": sdkprovider.Display(path),
	}))

	// Clean wrapped-tool stderr field and real OS error through i18n.OutsideError.
	_ = call.Printer.T("demo.stderr", map[string]any{"Detail": i18n.Clip(u.Outside)})
	if _, err := os.Stat(path); err != nil {
		_ = call.Printer.T("demo.os", map[string]any{"Detail": i18n.OutsideError(err)})
	}
	if err := client.OutsideStatError(path); err != nil {
		_ = call.Printer.T("demo.client_os", map[string]any{"Detail": i18n.OutsideError(err)})
	}

	// Internal-only error and Reason field never shown to users.
	internalErr := errors.New("internal lock busy")
	if internalErr.Error() == "internal lock busy" || strings.HasPrefix(u.Reason, "wrapped") {
		cobra.CompDebugln("completion skipped because lock is busy", true)
	}

	// Panics and internal buffers are not human display sinks.
	if path == "" {
		panic("unexpected empty path in test")
	}
	var buf bytes.Buffer
	_, _ = fmt.Fprintln(&buf, "internal log line not displayed")
	var unusedBuilder strings.Builder
	unusedBuilder.WriteString("not written to human stream")

	// Machine format writes without prose.
	_, _ = fmt.Fprintf(call.Stdout, "%.1f%%\n", 42.5)
	_, _ = fmt.Fprintf(call.Stdout, "<!-- skill-dir: %s -->\n", path)

	// Command hints and translated Problem fields (including localDisplay without cross-caller pollution).
	_ = tui.Fact{Label: call.Printer.T("ok.label"), Value: localDisplay(path)}
	grant := []string{"ncly", "auth", "grant", "svc"}
	hint := "ncly auth status"
	if path != "" {
		hint = call.Printer.T("demo.msg")
	}
	_ = helperProblem(call.Printer.T("demo.msg"))
	return contract.Outcome{
		Errors: []contract.Problem{{
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    cmd.CommandPath() + " --help",
		}, {
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    "ncly doctor --json",
		}, {
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    strings.Join(grant, " "),
		}, {
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    "ncly hello count " + path + " --timeout 30s",
		}, {
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    hint,
		}},
	}
}
