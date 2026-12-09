package qpdf

import (
	"context"
	"fmt"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// rewriteOptions returns the options of qpdf rewrite from its flags.
func rewriteOptions(call provider.Call) client.Rewrite {
	f := call.Flags
	return client.Rewrite{
		Limits:        limits(call),
		ObjectStreams: f["object-streams"], CompressStreams: f["compress-streams"], DecodeLevel: f["decode-level"],
		CompressionLevel: f["compression-level"], NormalizeContent: f["normalize-content"],
		MinVersion: f["min-version"], ForceVersion: f["force-version"], LinearizePass1: f["linearize-pass1"],
		RecompressFlate: on(call, "recompress-flate"), CoalesceContents: on(call, "coalesce-contents"),
		NewlineBeforeEndstream: on(call, "newline-before-endstream"), PreserveUnreferenced: on(call, "preserve-unreferenced"),
		QDF: on(call, "qdf"), NoOriginalObjectIDs: on(call, "no-original-object-ids"), Linearize: on(call, "linearize"),
		RemoveRestrictions: on(call, "remove-restrictions"), DeterministicID: on(call, "deterministic-id"),
		StaticID: on(call, "static-id"), Progress: on(call, "progress"),
		NoWarn: on(call, "no-warn"), IgnoreWarnings: on(call, "ignore-warnings"), ReportMemory: on(call, "report-memory"),
	}
}

// rewrite writes the input again with the options. --in-place writes over
// the input through --replace-input of qpdf, which needs the consent of a
// replace.
func rewrite(ctx context.Context, call provider.Call) contract.Outcome {
	if failure := version(call, "min-version", "force-version"); failure != nil {
		return *failure
	}
	in, o := input(call), rewriteOptions(call)
	var extra []string
	if o.LinearizePass1 != "" {
		o.LinearizePass1 = absolute(o.LinearizePass1)
		extra = append(extra, globQuote(o.LinearizePass1))
	}
	done := func(r client.Reply, a *written) *contract.Outcome {
		w, complete := client.ParseWritten(r, o)
		if !complete {
			return client.Drift(call, in.Path)
		}
		a.Progress = w.Progress
		if o.ReportMemory {
			a.MemoryBytes = &w.MemoryBytes
		}
		return nil
	}
	if !on(call, "in-place") {
		return writeTo(ctx, call, target{
			inputs: []string{in.Path, in.PasswordFile},
			build:  func(out string) client.Job { return client.RewriteJob(in, out, o) },
			extra:  extra,
			done:   done,
		})
	}
	return inPlace(ctx, call, in, o, extra, done)
}

// inPlace rewrites the input over itself. qpdf writes a new file and then
// replaces the input, so a failure leaves the input as it was. extra holds
// the globs of the other files that the rewrite may replace.
func inPlace(ctx context.Context, call provider.Call, in client.Input, o client.Rewrite, extra []string, done func(client.Reply, *written) *contract.Outcome) contract.Outcome {
	if failure := existing(call, in.Path, in.PasswordFile); failure != nil {
		return *failure
	}
	path := absolute(in.Path)
	if _, failure := consent(ctx, call, append([]string{path}, existingExtra(extra)...)); failure != nil {
		return *failure
	}
	j := client.RewriteJob(in, "", o)
	if on(call, "dry-run") {
		return dryRun(ctx, call, planned{Output: path, Overwrite: true, Invocation: client.Plan(j)})
	}
	reply, failure := client.Exec(ctx, call, j)
	if failure != nil {
		return *failure
	}
	a := written{Output: path, Overwrote: true, Bytes: size(path)}
	if failure := done(reply, &a); failure != nil {
		return *failure
	}
	if !call.JSON {
		_, _ = fmt.Fprintln(call.Stdout, call.Printer.T("qpdf.human.wrote", map[string]any{"Path": path}))
	}
	return contract.Outcome{Data: a, Warnings: reply.Warnings, Effect: contract.RepeatableEffect}
}

// jsonExport writes the qpdf JSON of the input. Stream files go beside the
// output, or at --stream-prefix, and need the consent of a replace too.
func jsonExport(ctx context.Context, call provider.Call) contract.Outcome {
	in, f := input(call), call.Flags
	output := absolute(f["output"])
	o := client.JSON{Version: f["json-version"], StreamData: f["streams"], StreamPrefix: f["stream-prefix"], Keys: call.Lists["only"], Objects: call.Lists["object"], Faithful: on(call, "faithful"), CheckSchema: on(call, "check-schema")}
	var extra []string
	if o.StreamData == "file" {
		// Stream files take the name of the output, not of the staging
		// file, so the prefix is always given.
		if o.StreamPrefix == "" {
			o.StreamPrefix = output
		}
		o.StreamPrefix = absolute(o.StreamPrefix)
		extra = append(extra, globQuote(o.StreamPrefix)+"-*")
	}
	return write(ctx, call, output, target{
		inputs: []string{in.Path, in.PasswordFile},
		build:  func(out string) client.Job { return client.JSONExport(in, out, o) },
		extra:  extra,
	})
}
