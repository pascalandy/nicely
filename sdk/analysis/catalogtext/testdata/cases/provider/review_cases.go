package provider

import (
	"bytes"
	"fmt"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/analysis/catalogtext/testdata/cases/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	sdkprovider "github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

// BadMapLookupSinks reproduces S1: map lookup tables and ranges carry taint.
func BadMapLookupSinks(call sdkprovider.Call, status, key string, err error) []contract.Problem {
	labels := map[string]string{"pass": "Pass", "fail": "Fail"}
	_ = tui.Check{Label: labels[status]} // want "hardcoded text"

	msgs := map[string]string{"bad": "Hardcoded map error message"}
	errs := map[string]string{"io": err.Error()}
	dyn := map[string]string{}
	dyn["a"] = "Another hardcoded map prose"

	var out []contract.Problem
	out = append(out, contract.Problem{Code: contract.UsageInvalid, Message: msgs[key]}) // want "hardcoded English prose"
	out = append(out, contract.Problem{Code: contract.Runtime, Message: errs[key]})      // want "raw err\\.Error\\(\\)"
	out = append(out, contract.Problem{Code: contract.UsageInvalid, Message: dyn[key]})  // want "hardcoded English prose"

	if v, ok := msgs[key]; ok {
		out = append(out, contract.Problem{Code: contract.UsageInvalid, Message: v}) // want "hardcoded English prose"
	}
	if lbl, ok := labels[status]; ok {
		_ = tui.Check{Label: lbl} // want "hardcoded text"
	}
	for _, m := range msgs {
		out = append(out, contract.Problem{Code: contract.UsageInvalid, Message: m}) // want "hardcoded English prose"
	}
	for _, e := range errs {
		out = append(out, contract.Problem{Code: contract.Runtime, Message: e}) // want "raw err\\.Error\\(\\)"
	}

	// Clean lookup table with translated values must pass.
	clean := map[string]string{"ok": call.Printer.T("demo.ok")}
	_ = tui.Check{Label: clean[status]}
	return out
}

// failUsage and failUsageLocalMap reproduce S2: helpers building template data
// from string parameters, plus multiple data args to Printer.T.
func failUsage(call sdkprovider.Call, detail string) contract.Outcome {
	return sdkprovider.Fail(call, contract.UsageInvalid, "demo.usage", "demo.hint", map[string]any{"Detail": i18n.Clip(detail)})
}

func failUsageLocalMap(call sdkprovider.Call, detail string) contract.Outcome {
	d := i18n.Clip(detail)
	data := map[string]any{}
	data["Detail"] = d
	return sdkprovider.Fail(call, contract.UsageInvalid, "demo.usage", "demo.hint", data)
}

func helperMultiData(p *i18n.Printer, first, second map[string]any) string {
	return p.T("demo.multi", first, second)
}

func helperVariadicData(p *i18n.Printer, id string, data ...map[string]any) string {
	return p.T(id, data...)
}

func BadTemplateHelperCallers(call sdkprovider.Call, u *client.UsageError, err error) {
	_ = failUsage(call, "invalid option given by user")                                                                     // want "hardcoded English prose"
	_ = failUsage(call, err.Error())                                                                                        // want "raw err\\.Error\\(\\)"
	_ = failUsage(call, u.Detail)                                                                                           // want "hardcoded English prose"
	_ = failUsageLocalMap(call, "local map hides text")                                                                     // want "hardcoded English prose"
	_ = helperMultiData(call.Printer, map[string]any{"Tool": "ffmpeg"}, map[string]any{"Detail": "second map hides prose"}) // want "hardcoded English prose"
	extra := map[string]any{"Detail": "second map variable hides prose"}
	_ = helperMultiData(call.Printer, map[string]any{"Tool": "ffmpeg"}, extra)                                                           // want "template data carries hardcoded English prose"
	_ = helperVariadicData(call.Printer, "demo.multi", map[string]any{"Tool": "ffmpeg"}, map[string]any{"Detail": "variadic map prose"}) // want "hardcoded English prose"

	// Technical tokens and wrapped stderr must pass.
	_ = failUsage(call, "--timeout")
	_ = failUsage(call, u.Outside)
	_ = helperMultiData(call.Printer, map[string]any{"Tool": "ffmpeg"}, map[string]any{"Flag": "--level"})
}

// helperFallback and helperErrFallback reproduce S3: sink parameters
// reassigned inside the helper itself.
func helperFallback(msg string) contract.Problem {
	if msg == "" {
		msg = "Hardcoded English fallback"
	}
	return contract.Problem{Code: contract.UsageInvalid, Message: msg} // want "hardcoded English prose"
}

func helperErrFallback(msg string, err error) contract.Problem {
	if msg == "" {
		msg = err.Error()
	}
	return contract.Problem{Code: contract.Runtime, Message: msg} // want "raw err\\.Error\\(\\)"
}

func BadFallbackCallers(call sdkprovider.Call, err error) {
	_ = helperFallback("caller prose still caught") // want "hardcoded English prose"
	_ = helperFallback(call.Printer.T("demo.msg"))
	_ = helperErrFallback(call.Printer.T("demo.msg"), err)
}

// BadHintConcat reproduces S4: prose variable concatenated with flags or punctuation.
func BadHintConcat(call sdkprovider.Call) contract.Outcome {
	proseVar := "Run the command with"
	cmdVar := "ncly doctor"
	return contract.Outcome{
		Errors: []contract.Problem{{
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    proseVar + " --force", // want "hardcoded English prose"
		}, {
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    proseVar + ".", // want "hardcoded English prose"
		}, {
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    "ncly doctor " + proseVar, // want "hardcoded English prose"
		}, {
			Code:    contract.UsageInvalid,
			Message: call.Printer.T("demo.msg"),
			Hint:    cmdVar + " --force",
		}},
	}
}

// writeGeneratedFile and writeTempFile reproduce S5: non-human io.Writer and
// *os.File helpers must pass, while real human streams propagate through
// callers and callback fields.
func writeGeneratedFile(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Generated configuration header for tool")
}

func writeTempFile(f *os.File) {
	_, _ = fmt.Fprintln(f, "Temporary file with English header comment")
}

func writeHumanHelper(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Prose written via human helper") // want "hardcoded English prose"
}

type rendered struct {
	text func(io.Writer) error
}

func GoodNonHumanAndBadHumanStreams(call sdkprovider.Call, err error) {
	var buf bytes.Buffer
	writeGeneratedFile(&buf)
	if f, openErr := os.Create("out.cfg"); openErr == nil {
		writeTempFile(f)
		_ = f.Close()
	}

	// Real human streams propagate through callers and callback fields.
	BadStreamWrites(call, call.Stdout, err)
	writeHumanHelper(call.Stdout)
	r := rendered{text: func(w io.Writer) error {
		_, writeErr := fmt.Fprintln(w, "Prose written via callback stream") // want "hardcoded English prose"
		return writeErr
	}}
	_ = r.text(call.Stdout)
}
