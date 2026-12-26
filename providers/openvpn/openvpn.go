// Package openvpn makes OpenVPN keys and lists the algorithms of OpenVPN through Nicely.
package openvpn

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/openvpn/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var vpn = client.Client{Manifest: manifest}

// Provider registers the openvpn commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"openvpn shared-key generate": generating(vpn.SharedKey),
		"openvpn server-key generate": generating(vpn.ServerKey),
		"openvpn client-key generate": generatingClient,
		"openvpn token-key generate":  generating(vpn.TokenKey),
		"openvpn cipher list":         listCiphers,
		"openvpn digest list":         listDigests,
		"openvpn tls-cipher list":     listTLSCiphers,
		"openvpn group list":          listGroups,
	},
}

type fields = map[string]any

type generate func(context.Context, provider.Call, client.KeyRequest) (client.KeyResult, error)

var fileMessages = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidServerKey: "invalid_server_key",
	client.CodeOutputExists:     "output_exists",
	client.CodeOutputNotPrivate: "output_not_private",
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var file *client.FileError
	if errors.As(err, &file) {
		if name, ok := fileMessages[file.Code]; ok {
			return provider.Fail(call, file.Code, "openvpn.error."+name, "openvpn.hint."+name, fields{"Path": provider.Display(file.Path)})
		}
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "openvpn.error."+usage.Field, "openvpn.hint."+usage.Field, fields{"Path": provider.Display(usage.Value)})
	}
	return provider.Fail(call, contract.Runtime, "openvpn.error.runtime", "openvpn.hint.runtime", nil)
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func generating(make generate) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		return save(ctx, call, make, client.KeyRequest{Output: argAt(call.Args, 0)}, fields{})
	}
}

func generatingClient(ctx context.Context, call provider.Call) contract.Outcome {
	text, given := call.Flags["metadata"]
	req := client.KeyRequest{
		ServerKey: argAt(call.Args, 0), Output: argAt(call.Args, 1),
		Metadata: client.Metadata{Text: text, Given: given},
	}
	return save(ctx, call, vpn.ClientKey, req, fields{"server_key": req.ServerKey, "metadata_bytes": len(text)})
}

// save answers with the path and the size of the key, never with the key.
func save(ctx context.Context, call provider.Call, make generate, req client.KeyRequest, data fields) contract.Outcome {
	req.DryRun = call.Flags["dry-run"] == "true"
	made, err := make(ctx, call, req)
	if err != nil {
		return mapError(call, err)
	}
	data["output"], data["key_bits"] = req.Output, made.Bits
	text := "openvpn.text.saved"
	if req.DryRun {
		text = "openvpn.text.planned"
		data["dry_run"] = true
		data["pending_checks"] = append(provider.PendingWrite(call.Printer, false),
			provider.PendingCheck{ID: "output.private", Message: call.Printer.T("openvpn.pending.private")})
	} else {
		data["bytes_written"] = made.BytesWritten
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Path": provider.Display(req.Output), "Bits": made.Bits}))
	return contract.Outcome{Data: data}
}

func listCiphers(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := vpn.Ciphers(ctx, call)
	if err != nil {
		return mapError(call, err)
	}
	rows, deprecated := make([]fields, len(found)), 0
	for i, one := range found {
		stream := one.BlockBits == 0
		text := "openvpn.text.block_cipher"
		if stream {
			text = "openvpn.text.stream_cipher"
		}
		line := call.Printer.T(text, fields{"Name": one.Name, "Key": one.KeyBits, "Block": one.BlockBits})
		if one.TLSOnly {
			line += call.Printer.T("openvpn.text.tls_only")
		}
		if one.Deprecated {
			deprecated++
			line += call.Printer.T("openvpn.text.deprecated")
		}
		if one.Disabled != "" {
			line += call.Printer.T("openvpn.text.disabled")
		}
		provider.PrintLine(call, line)
		rows[i] = fields{
			"name": one.Name, "key_bits": one.KeyBits, "block_bits": one.BlockBits, "stream": stream,
			"tls_only": one.TLSOnly, "deprecated": one.Deprecated, "disabled": one.Disabled != "",
		}
	}
	return contract.Outcome{Data: fields{"count": len(rows), "deprecated_count": deprecated, "ciphers": rows}}
}

func listDigests(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := vpn.Digests(ctx, call)
	if err != nil {
		return mapError(call, err)
	}
	rows := make([]fields, len(found))
	for i, one := range found {
		provider.PrintLine(call, call.Printer.T("openvpn.text.digest", fields{"Name": one.Name, "Bits": one.Bits}))
		rows[i] = fields{"name": one.Name, "bits": one.Bits}
	}
	return contract.Outcome{Data: fields{"count": len(rows), "digests": rows}}
}

func listTLSCiphers(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := vpn.TLSCiphers(ctx, call)
	if err != nil {
		return mapError(call, err)
	}
	data := fields{"tls13_count": len(found.TLS13), "tls12_count": len(found.TLS12)}
	for _, part := range []struct {
		name string
		list []client.TLSCipher
	}{{"tls13", found.TLS13}, {"tls12", found.TLS12}} {
		provider.PrintLine(call, call.Printer.T("openvpn.text."+part.name))
		rows := make([]fields, len(part.list))
		for i, one := range part.list {
			provider.PrintLine(call, one.Name)
			rows[i] = fields{"name": one.Name, "openssl_name": one.OpenSSLName}
		}
		data[part.name] = rows
	}
	return contract.Outcome{Data: data}
}

func listGroups(ctx context.Context, call provider.Call) contract.Outcome {
	found, err := vpn.Groups(ctx, call)
	if err != nil {
		return mapError(call, err)
	}
	for _, name := range found {
		provider.PrintLine(call, name)
	}
	return contract.Outcome{Data: fields{"count": len(found), "groups": found}}
}
