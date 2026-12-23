package qpdf

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/providers/qpdf/client"
)

func encryptPDF(r *request) execution {
	req := client.EncryptReq{
		Input: r.input, Output: r.output, Common: r.common, Bits: r.number("bits", 256),
		UserPasswordFile: r.flag("user-password-file"), OwnerPasswordFile: r.flag("owner-password-file"),
		Accessibility: r.flag("accessibility"), Annotate: r.flag("annotate"), Assemble: r.flag("assemble"),
		Extract: r.flag("extract"), Form: r.flag("form"), Modify: r.flag("modify"),
		ModifyOther: r.flag("modify-other"), Print: r.flag("print"), UseAES: r.flag("use-aes"),
		ForceV4: r.is("force-v4"), CleartextMetadata: r.is("cleartext-metadata"), AllowInsecure: r.is("allow-insecure"),
		StaticAESIV: r.is("static-aes-iv"),
	}
	r.passwordFile(req.UserPasswordFile, "user-password-file")
	r.passwordFile(req.OwnerPasswordFile, "owner-password-file")
	r.reject(client.ValidateEncryptionOptions(req))
	if req.Bits == 40 || req.Bits == 128 && req.UseAES != "y" {
		if !req.Common.AllowWeakCrypto {
			r.reject(&client.WeakCryptoRefusedError{})
		}
	}
	if r.common.DeterministicID {
		r.invalid("deterministic-id", "deterministic_encryption")
	}
	return writing(r, (*client.Client).Encrypt, req)
}

func copyEncryption(r *request) execution {
	source, password := r.flag("source"), r.flag("source-password-file")
	r.needFile(source, "source")
	r.passwordFile(password, "source-password-file")
	if r.common.DeterministicID {
		r.invalid("deterministic-id", "deterministic_encryption")
	}
	return writing(r, (*client.Client).CopyEncryption, client.CopyEncryptionReq{
		Input: r.input, Output: r.output, Source: source, SourcePasswordFile: password, Common: r.common,
	})
}

func flattenAnnotations(r *request) execution {
	mode := r.pick("mode", "all")
	r.reject(client.ValidateFlattenAnnotations(mode))
	return writing(r, (*client.Client).FlattenAnnotations, client.FlattenAnnotationsReq{
		Input: r.input, Output: r.output, Mode: mode, Common: r.common,
	})
}

func removeMetadata(r *request) execution {
	r.change = "qpdf.confirm.metadata"
	req := client.RemoveMetadataReq{
		Input: r.input, Output: r.output, Common: r.common,
		RemoveInfo: r.is("info"), RemoveMetadata: r.is("xmp"), RemoveStructure: r.is("structure"),
	}
	if !req.RemoveInfo && !req.RemoveMetadata && !req.RemoveStructure {
		r.invalid("", "metadata")
	}
	return writing(r, (*client.Client).RemoveMetadata, req)
}

func rewritePDF(r *request) execution {
	req := client.RewriteReq{
		Input: r.input, Output: r.output, Empty: r.is("empty"), ReplaceInput: r.is("replace-input"), Common: r.common,
		QDF: r.is("qdf"), NormalizeContent: r.flag("normalize-content"),
		NewlineBeforeEndstream: r.is("newline-before-endstream"), CoalesceContents: r.is("coalesce-contents"),
		CompressStreams: r.flag("compress-streams"), RecompressFlate: r.is("recompress-flate"),
		DecodeLevel:         r.optional("decode-level", client.ValidateDecodeLevel),
		CompressionLevel:    r.integer("compression-level"),
		ObjectStreams:       r.optional("object-streams", client.ValidateObjectStreams),
		StreamData:          r.optional("stream-data", client.ValidateStreamData),
		NoOriginalObjectIDs: r.is("no-original-object-ids"), PreserveUnreferenced: r.is("preserve-unreferenced"),
		RemoveUnreferencedResources: r.optional("remove-unreferenced-resources", client.ValidateRemoveUnref),
		MinVersion:                  r.version("min-version"), ForceVersion: r.version("force-version"),
	}
	r.reject(client.ValidateYN("normalize-content", req.NormalizeContent))
	r.reject(client.ValidateYN("compress-streams", req.CompressStreams))
	if req.CompressionLevel != nil {
		r.reject(client.ValidateCompressionLevel(*req.CompressionLevel))
	}
	if req.RemoveUnreferencedResources == "yes" {
		r.change = "qpdf.confirm.resources"
	}
	if req.ReplaceInput {
		r.replaceInput = true
		if req.Empty || req.Output != "" {
			r.invalid("replace-input", "replace_input")
		}
		r.output = req.Input
		r.change = "qpdf.confirm.overwrite"
	}
	return writing(r, (*client.Client).Rewrite, req)
}

func (r *request) version(name string) string {
	value, given := r.call.Flags[name]
	if !given {
		return ""
	}
	parts := strings.Split(value, ".")
	if len(parts) < 2 || len(parts) > 3 || !positive(parts[0]) {
		r.invalid(name, "pdf_version")
	}
	for _, part := range parts {
		if !digits(part) {
			r.invalid(name, "pdf_version")
		}
	}
	return value
}

func optimizeImages(r *request) execution {
	req := client.OptimizeImagesReq{
		Input: r.input, Output: r.output, Common: r.common, JPEGQuality: r.integer("jpeg-quality"),
		KeepInlineImages: r.is("keep-inline-images"), ExternalizeInlineImages: r.is("externalize-inline-images"),
		OIMinArea:   r.nonNegative("oi-min-area", r.integer("oi-min-area")),
		OIMinHeight: r.nonNegative("oi-min-height", r.integer("oi-min-height")),
		OIMinWidth:  r.nonNegative("oi-min-width", r.integer("oi-min-width")),
		IIMinBytes:  r.nonNegative("ii-min-bytes", r.integer("ii-min-bytes")),
	}
	if req.JPEGQuality != nil {
		r.reject(client.ValidateJPEGQuality(*req.JPEGQuality))
	}
	return writing(r, (*client.Client).OptimizeImages, req)
}

func linearizePDF(r *request) execution {
	req := client.SimpleWriteReq{Input: r.input, Output: r.output, Common: r.common}
	r.pass1 = r.flag("pass1-output")
	if r.pass1 == "" {
		return writing(r, (*client.Client).Linearize, req)
	}
	return func(ctx context.Context, c *client.Client) (report, error) {
		result, err := c.LinearizeWithPass1(ctx, req, r.pass1)
		return r.writeReport(result), err
	}
}

func (r *request) writeReport(result client.WriteResult) report {
	data := fields{"output": result.Output}
	lines := r.text("qpdf.text.written", fields{"Path": display(result.Output)})
	if result.Pass1Output != "" {
		data["pass1_output"] = result.Pass1Output
		lines = append(lines, r.text("qpdf.text.written", fields{"Path": display(result.Pass1Output)})...)
	}
	if result.BackupOutput != "" {
		data["backup_output"] = result.BackupOutput
		lines = append(lines, r.text("qpdf.text.backup", fields{"Path": display(result.BackupOutput)})...)
	}
	return r.writeOutcome(report{data: data, lines: lines, warnings: result.Warnings}, result.Progress, result.ProgressUpdates)
}
