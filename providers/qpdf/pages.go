package qpdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// pagesSelect writes the pages of the files into one PDF. --range gives
// one range per file, in order. Without a file, --empty writes a PDF with
// no page.
func pagesSelect(ctx context.Context, call provider.Call) contract.Outcome {
	f := call.Flags
	s := client.Selection{Files: call.Args, Ranges: call.Lists["range"], Empty: on(call, "empty"), PasswordFile: f["password-file"], Collate: f["collate"], KeepFilesOpen: f["keep-files-open"], KeepThreshold: f["keep-files-open-threshold"]}
	switch {
	case len(s.Files) == 0 && !s.Empty:
		return *usage(call, "qpdf.select.none", nil)
	case len(s.Ranges) > 0 && len(s.Ranges) != len(s.Files):
		return *usage(call, "qpdf.select.ranges", map[string]any{"Files": len(s.Files), "Ranges": len(s.Ranges)})
	}
	return writeTo(ctx, call, target{
		inputs: append(append([]string{}, s.Files...), s.PasswordFile),
		build:  func(out string) client.Job { return client.PagesSelect(s, out) },
	})
}

func pagesRotate(ctx context.Context, call provider.Call) contract.Outcome {
	return simple(func(call provider.Call, in client.Input, out string) client.Job {
		return client.RotateJob(in, out, call.Flags["angle"], call.Flags["range"], on(call, "flatten"))
	})(ctx, call)
}

// layer returns the handler of qpdf pages overlay, or of qpdf pages
// underlay when under is set.
func layer(under bool) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		in, f := input(call), call.Flags
		l := client.Layer{Under: under, File: f["with"], PasswordFile: f["with-password-file"], To: f["to"], From: f["from"], Repeat: f["repeat"]}
		return writeTo(ctx, call, target{
			inputs: []string{in.Path, in.PasswordFile, l.File, l.PasswordFile},
			build:  func(out string) client.Job { return client.LayerJob(in, out, l) },
		})
	}
}

// split is the answer of qpdf pages split.
type split struct {
	OutputDir string   `json:"output_dir"`
	Files     []string `json:"files"`
	Overwrote bool     `json:"overwrote"`
}

// pagesSplit writes the pages of the input into the folder of --output.
// qpdf writes them into a staging folder beside it first. Then each file
// moves into the folder, so a failure leaves no partial set there. A folder
// that holds files needs the consent of a replace.
func pagesSplit(ctx context.Context, call provider.Call) contract.Outcome {
	in := input(call)
	dir := absolute(call.Flags["output"])
	if failure := existing(call, in.Path, in.PasswordFile); failure != nil {
		return *failure
	}
	if info, err := os.Stat(filepath.Dir(dir)); err != nil || !info.IsDir() {
		return *usage(call, "qpdf.output.folder", map[string]any{"Path": dir, "Folder": filepath.Dir(dir)})
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return *usage(call, "qpdf.split.not_folder", map[string]any{"Path": dir})
	}
	var replaced []string
	if len(entries) > 0 {
		replaced = []string{dir}
	}
	replace, failure := consent(ctx, call, replaced)
	if failure != nil {
		return *failure
	}
	stem := strings.TrimSuffix(filepath.Base(in.Path), filepath.Ext(in.Path))
	build := func(folder string) client.Job {
		return client.SplitJob(in, filepath.Join(folder, stem+"-%d.pdf"), call.Flags["size"], call.Flags["unreferenced"])
	}
	if on(call, "dry-run") {
		return dryRun(ctx, call, planned{OutputDir: dir, Overwrite: len(entries) > 0, Invocation: client.Plan(build(dir))})
	}
	stage, err := os.MkdirTemp(filepath.Dir(dir), ".ncly-qpdf-split-")
	if err != nil {
		return *local(call, err)
	}
	defer func() { _ = os.RemoveAll(stage) }()
	reply, failed := client.Exec(ctx, call, build(stage))
	if failed != nil {
		return *failed
	}
	staged, complete := client.SplitFiles(reply, stage)
	if !complete {
		return *client.Drift(call, in.Path)
	}
	answer, failure := publishAll(call, staged, dir, replace)
	if failure != nil {
		return *failure
	}
	if !call.JSON {
		for _, file := range answer.Files {
			_, _ = fmt.Fprintln(call.Stdout, call.Printer.T("qpdf.human.wrote", map[string]any{"Path": file}))
		}
	}
	return contract.Outcome{Data: answer, Warnings: reply.Warnings, Effect: effect(replace)}
}

// publishAll moves each staged file into dir, as publish moves one file.
func publishAll(call provider.Call, staged []string, dir string, replace bool) (split, *contract.Outcome) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return split{}, local(call, err)
	}
	answer := split{OutputDir: dir, Files: []string{}}
	for _, file := range staged {
		target := filepath.Join(dir, filepath.Base(file))
		if _, err := os.Lstat(target); err == nil {
			answer.Overwrote = true
		}
		if failure := publish(call, file, target, replace); failure != nil {
			return answer, failure
		}
		answer.Files = append(answer.Files, target)
	}
	return answer, nil
}
