package qpdf

import (
	"context"
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// answer returns the outcome of a read. In human mode, it first prints
// each line that human returns.
func answer(call provider.Call, data any, warnings []contract.Problem, failure *contract.Outcome, human func() []string) contract.Outcome {
	if failure != nil {
		return *failure
	}
	if !call.JSON {
		for _, line := range human() {
			_, _ = fmt.Fprintln(call.Stdout, line)
		}
	}
	return contract.Outcome{Data: data, Warnings: warnings}
}

// opened checks the input and its password file before a read.
func opened(call provider.Call) (client.Input, *contract.Outcome) {
	in := input(call)
	return in, existing(call, in.Path, in.PasswordFile)
}

// yesNo returns the catalog word of a boolean, for human text.
func yesNo(call provider.Call, v bool) string {
	if v {
		return call.Printer.T("qpdf.human.yes")
	}
	return call.Printer.T("qpdf.human.no")
}

type checked struct {
	File string `json:"file"`
	client.CheckReport
}

func check(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	r, warnings, failure := client.Check(ctx, call, in, limits(call))
	data := checked{File: absolute(in.Path), CheckReport: r}
	return answer(call, data, warnings, failure, func() []string {
		lines := []string{call.Printer.T("qpdf.human.check", map[string]any{"Valid": yesNo(call, r.Valid), "Version": r.PDFVersion, "Encrypted": yesNo(call, r.Encrypted), "Linearized": yesNo(call, r.Linearized)})}
		return append(lines, r.Problems...)
	})
}

type linearization struct {
	File string `json:"file"`
	client.LinearizationReport
}

func linearizationCheck(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	r, failure := client.LinearizationCheck(ctx, call, in)
	data := linearization{File: absolute(in.Path), LinearizationReport: r}
	return answer(call, data, nil, failure, func() []string {
		lines := []string{call.Printer.T("qpdf.human.linearization", map[string]any{"Linearized": yesNo(call, r.Linearized), "Valid": yesNo(call, r.Valid)})}
		return append(lines, r.Problems...)
	})
}

// linearizationShow prints the hint tables as qpdf prints them: a text
// command, whose stdout is the result.
func linearizationShow(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	text, warnings, failure := client.LinearizationShow(ctx, call, in)
	if failure != nil {
		return *failure
	}
	_, _ = fmt.Fprint(call.Stdout, text)
	return contract.Outcome{Warnings: warnings}
}

func encryptionShow(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	e, warnings, failure := client.EncryptionShow(ctx, call, in, on(call, "reveal"))
	return answer(call, e, warnings, failure, func() []string {
		return []string{call.Printer.T("qpdf.human.encryption", map[string]any{"Encrypted": yesNo(call, e.Encrypted), "R": e.R, "Supplied": e.Supplied})}
	})
}

func encryptionStatus(ctx context.Context, call provider.Call) contract.Outcome {
	path := call.Args[0]
	if failure := existing(call, path); failure != nil {
		return *failure
	}
	encrypted, warnings, failure := client.IsEncrypted(ctx, call, path)
	return answer(call, map[string]bool{"encrypted": encrypted}, warnings, failure, func() []string {
		return []string{call.Printer.T("qpdf.human.status", map[string]any{"Encrypted": yesNo(call, encrypted)})}
	})
}

func passwordCheck(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	p := client.Password{Input: in, Mode: call.Flags["password-mode"], HexKey: on(call, "hex"), NoRecovery: on(call, "no-password-recovery")}
	s, warnings, failure := client.PasswordCheck(ctx, call, p)
	return answer(call, s, warnings, failure, func() []string {
		return []string{call.Printer.T("qpdf.human.password", map[string]any{"Encrypted": yesNo(call, s.Encrypted), "Correct": yesNo(call, s.Correct)})}
	})
}

func pagesCount(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	n, warnings, failure := client.PageCount(ctx, call, in)
	return answer(call, map[string]int{"pages": n}, warnings, failure, func() []string {
		return []string{call.Printer.N("qpdf.human.pages", n)}
	})
}

func pagesList(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	pages, warnings, failure := client.PageList(ctx, call, in, on(call, "images"))
	return answer(call, map[string]any{"pages": pages}, warnings, failure, func() []string {
		var lines []string
		for _, p := range pages {
			lines = append(lines, call.Printer.T("qpdf.human.page", map[string]any{"Number": p.Number, "Object": p.Object, "Contents": strings.Join(p.Contents, ", ")}))
			for _, img := range p.Images {
				lines = append(lines, call.Printer.T("qpdf.human.image", map[string]any{"Name": img.Name, "Object": img.Object, "Width": img.Width, "Height": img.Height}))
			}
		}
		return lines
	})
}

func xrefList(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	entries, warnings, failure := client.XrefList(ctx, call, in)
	return answer(call, map[string]any{"entries": entries}, warnings, failure, func() []string {
		var lines []string
		for _, e := range entries {
			lines = append(lines, call.Printer.T("qpdf.human.xref", map[string]any{"Object": e.Object, "Generation": e.Generation, "Type": e.Type}))
		}
		return lines
	})
}

func objectShow(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	value, warnings, failure := client.ObjectShow(ctx, call, in, call.Args[1])
	value = strings.TrimRight(value, "\n")
	return answer(call, map[string]string{"object": call.Args[1], "value": value}, warnings, failure, func() []string { return []string{value} })
}

func attachmentList(ctx context.Context, call provider.Call) contract.Outcome {
	in, failure := opened(call)
	if failure != nil {
		return *failure
	}
	list, warnings, failure := client.AttachmentList(ctx, call, in, on(call, "details"))
	return answer(call, map[string]any{"attachments": list}, warnings, failure, func() []string {
		lines := []string{call.Printer.N("qpdf.human.attachments", len(list))}
		for _, a := range list {
			lines = append(lines, call.Printer.T("qpdf.human.attachment", map[string]any{"Key": a.Key, "Object": a.Object}))
		}
		return lines
	})
}
