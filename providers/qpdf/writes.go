package qpdf

import (
	"context"
	"regexp"

	"github.com/pascalandy/nicely/providers/qpdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// simple returns the handler of a command that writes one PDF from its
// input with options that take no check, such as qpdf form remove.
func simple(build func(call provider.Call, in client.Input, out string) client.Job) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		in := input(call)
		return writeTo(ctx, call, target{
			inputs: []string{in.Path, in.PasswordFile},
			build:  func(out string) client.Job { return build(call, in, out) },
		})
	}
}

// switchJob returns the build of a command that passes fixed options.
func switchJob(options ...string) func(provider.Call, client.Input, string) client.Job {
	return func(_ provider.Call, in client.Input, out string) client.Job {
		return client.Switch(in, out, options...)
	}
}

func encryptionAdd(ctx context.Context, call provider.Call) contract.Outcome {
	in := input(call)
	f := call.Flags
	o := client.Encrypt{
		Bits: f["bits"], UserPasswordFile: f["user-password-file"], OwnerPasswordFile: f["owner-password-file"],
		Print: f["print"], Modify: f["modify"], Extract: f["extract"], Annotate: f["annotate"],
		Assemble: f["assemble"], Form: f["form"], ModifyOther: f["modify-other"],
		Accessibility: f["accessibility"], UseAES: f["use-aes"],
		CleartextMetadata: on(call, "cleartext-metadata"), ForceV4: on(call, "force-v4"), ForceR5: on(call, "force-r5"),
		AllowInsecure: on(call, "allow-insecure"), AllowWeak: on(call, "allow-weak-crypto"),
		StaticID: on(call, "static-id"), StaticAESIV: on(call, "static-aes-iv"),
	}
	return writeTo(ctx, call, target{
		inputs: []string{in.Path, in.PasswordFile, o.UserPasswordFile, o.OwnerPasswordFile},
		build:  func(out string) client.Job { return client.EncryptJob(in, out, o) },
	})
}

func encryptionRemove(ctx context.Context, call provider.Call) contract.Outcome {
	return simple(func(call provider.Call, in client.Input, out string) client.Job {
		return client.DecryptJob(in, out, on(call, "hex"))
	})(ctx, call)
}

func encryptionCopy(ctx context.Context, call provider.Call) contract.Outcome {
	in := input(call)
	from, fromPassword := call.Flags["from"], call.Flags["from-password-file"]
	return writeTo(ctx, call, target{
		inputs: []string{in.Path, in.PasswordFile, from, fromPassword},
		build:  func(out string) client.Job { return client.CopyEncryptionJob(in, out, from, fromPassword) },
	})
}

func attachmentAdd(ctx context.Context, call provider.Call) contract.Outcome {
	in := input(call)
	f := call.Flags
	o := client.Attach{
		File: call.Args[1], Key: f["id"], Filename: f["filename"], Description: f["description"],
		MimeType: f["mimetype"], Created: f["created"], Modified: f["modified"], Replace: on(call, "replace"),
	}
	return writeTo(ctx, call, target{
		inputs: []string{in.Path, in.PasswordFile, o.File},
		build:  func(out string) client.Job { return client.AttachJob(in, out, o) },
	})
}

func attachmentRemove(ctx context.Context, call provider.Call) contract.Outcome {
	return simple(func(call provider.Call, in client.Input, out string) client.Job {
		return client.DetachJob(in, out, call.Args[1])
	})(ctx, call)
}

func attachmentCopy(ctx context.Context, call provider.Call) contract.Outcome {
	in := input(call)
	from, prefix, fromPassword := call.Flags["from"], call.Flags["prefix"], call.Flags["from-password-file"]
	return writeTo(ctx, call, target{
		inputs: []string{in.Path, in.PasswordFile, from, fromPassword},
		build:  func(out string) client.Job { return client.CopyAttachmentsJob(in, out, from, prefix, fromPassword) },
	})
}

func attachmentExtract(ctx context.Context, call provider.Call) contract.Outcome {
	in := input(call)
	return writeTo(ctx, call, target{
		inputs: []string{in.Path, in.PasswordFile},
		build:  func(string) client.Job { return client.AttachmentExtract(in, call.Args[1]) },
		binary: true,
	})
}

func objectStream(ctx context.Context, call provider.Call) contract.Outcome {
	in := input(call)
	return writeTo(ctx, call, target{
		inputs: []string{in.Path, in.PasswordFile},
		build:  func(string) client.Job { return client.ObjectStream(in, call.Args[1], on(call, "raw")) },
		binary: true,
	})
}

func imagesOptimize(ctx context.Context, call provider.Call) contract.Outcome {
	f := call.Flags
	o := client.Images{MinWidth: f["min-width"], MinHeight: f["min-height"], MinArea: f["min-area"], JPEGQuality: f["jpeg-quality"], KeepInline: on(call, "keep-inline")}
	return simple(func(_ provider.Call, in client.Input, out string) client.Job {
		return client.ImagesOptimize(in, out, o)
	})(ctx, call)
}

func imagesExternalize(ctx context.Context, call provider.Call) contract.Outcome {
	return simple(func(call provider.Call, in client.Input, out string) client.Job {
		return client.ImagesExternalize(in, out, call.Flags["min-bytes"])
	})(ctx, call)
}

func annotationsFlatten(ctx context.Context, call provider.Call) contract.Outcome {
	scope := call.Flags["scope"]
	if scope == "" {
		scope = "all"
	}
	return simple(switchJob("--flatten-annotations="+scope))(ctx, call)
}

func metadataRemove(ctx context.Context, call provider.Call) contract.Outcome {
	var options []string
	if on(call, "info") {
		options = append(options, "--remove-info")
	}
	if on(call, "xmp") {
		options = append(options, "--remove-metadata")
	}
	return simple(switchJob(options...))(ctx, call)
}

// labelSpec is the format first-page:[type][/start[/prefix]] of the option
// --set-page-labels of qpdf. A spec that starts so stays one spec, never an
// option or an argument file of qpdf.
var labelSpec = regexp.MustCompile(`^([1-9][0-9]*|r[1-9][0-9]*|z):[DARar]?(/[1-9][0-9]*(/.*)?)?$`)

func labelsSet(ctx context.Context, call provider.Call) contract.Outcome {
	for _, spec := range call.Args[1:] {
		if !labelSpec.MatchString(spec) {
			return *usage(call, "qpdf.labels.spec_invalid", map[string]any{"Spec": spec})
		}
	}
	return simple(func(call provider.Call, in client.Input, out string) client.Job {
		return client.LabelsSet(in, out, call.Args[1:])
	})(ctx, call)
}

func jsonImport(ctx context.Context, call provider.Call) contract.Outcome {
	file := call.Args[0]
	return writeTo(ctx, call, target{inputs: []string{file}, build: func(out string) client.Job { return client.JSONImport(file, out) }})
}

func jsonUpdate(ctx context.Context, call provider.Call) contract.Outcome {
	in, from := input(call), call.Flags["from"]
	return writeTo(ctx, call, target{
		inputs: []string{in.Path, in.PasswordFile, from},
		build:  func(out string) client.Job { return client.JSONUpdate(in, out, from) },
	})
}
