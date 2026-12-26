// Package age encrypts and decrypts local files with keys or a passphrase through Nicely.
package age

import (
	"context"
	"embed"
	"errors"
	"strconv"

	"github.com/pascalandy/nicely/providers/age/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the age commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"age encrypt":            handleEncrypt,
		"age decrypt":            handleDecrypt,
		"age passphrase encrypt": handlePassphraseEncrypt,
		"age passphrase decrypt": handlePassphraseDecrypt,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func mapError(call provider.Call, err error) contract.Outcome {
	if wrapped, ok := errors.AsType[*client.WrapError](err); ok {
		return wrapped.Outcome
	}
	if e, ok := errors.AsType[*client.CodeError](err); ok {
		return provider.Fail(call, e.Code, "age.error."+e.Text, "age.hint."+e.Text, fields{"Path": provider.Display(e.Path)})
	}
	if e, ok := errors.AsType[*client.OverwriteError](err); ok {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(e.Path)})
	}
	if e, ok := errors.AsType[*client.UsageError](err); ok {
		return provider.Fail(call, contract.UsageInvalid, "age.error.usage", "age.hint."+e.Hint, fields{"Detail": i18n.Clip(e.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "age.error.system", "age.hint.runtime", fields{"Detail": i18n.Clip(err.Error())})
}

func on(call provider.Call, flag string) bool { return call.Flags[flag] == "true" }

func target(call provider.Call) (client.Target, error) {
	if len(call.Args) != 2 {
		return client.Target{}, &client.UsageError{Hint: "input", Detail: "give the input and the output"}
	}
	return client.Target{Input: call.Args[0], Output: call.Args[1], Force: on(call, "force"), DryRun: on(call, "dry-run")}, nil
}

func passphrase(call provider.Call, flag, hint string, standard int) (client.Passphrase, error) {
	p := client.Passphrase{File: call.Flags["passphrase-file"], Factor: standard}
	if raw, set := call.Flags[flag]; set {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return p, &client.UsageError{Hint: hint, Detail: "invalid --" + flag + " value"}
		}
		p.Factor = n
	}
	return p, nil
}

// confirmed runs the work again after a yes, when the output exists.
func confirmed[R any](ctx context.Context, call provider.Call, t client.Target, work func(client.Target) (R, error)) (R, contract.Outcome, bool) {
	res, err := work(t)
	if _, occupied := errors.AsType[*client.OverwriteError](err); occupied && !t.DryRun {
		if yes, denied := provider.ConfirmOverwrite(ctx, call, t.Output); !yes {
			return res, denied, false
		}
		t.Force = true
		res, err = work(t)
	}
	if err != nil {
		return res, mapError(call, err), false
	}
	return res, contract.Outcome{}, true
}

func encrypted(call provider.Call, t client.Target, res client.EncryptResult, more fields) contract.Outcome {
	data := fields{
		"input": t.Input, "output": t.Output, "input_bytes": res.InputBytes, "armor": res.Armor, "post_quantum": res.PostQuantum(),
	}
	for key, value := range more {
		data[key] = value
	}
	text := fields{"Input": provider.Display(t.Input), "Output": provider.Display(t.Output), "Size": call.Printer.Size(res.Written)}
	if t.DryRun {
		data["dry_run"], data["overwrite"] = true, res.Overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		provider.PrintLine(call, call.Printer.T("age.text.encrypt_plan", text))
	} else {
		data["bytes_written"], data["overwritten"] = res.Written, res.Overwrite
		provider.PrintLine(call, call.Printer.T("age.text.encrypt_done", text))
	}
	if res.Skipped > 0 {
		provider.PrintLine(call, call.Printer.N("age.text.skipped", res.Skipped, nil))
	}
	return contract.Outcome{Data: data}
}

func handleEncrypt(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call)
	if err != nil {
		return mapError(call, err)
	}
	res, out, ok := confirmed(ctx, call, t, func(t client.Target) (client.EncryptResult, error) {
		return newClient().Encrypt(ctx, call, client.EncryptRequest{
			Target: t, Recipients: call.Lists["recipient"], RecipientsFiles: call.Lists["recipients-file"],
			Identities: call.Lists["identity"], Armor: on(call, "armor"),
		})
	})
	if !ok {
		return out
	}
	return encrypted(call, t, res, fields{"recipients": len(res.Types), "key_types": res.Types, "skipped_recipients": res.Skipped})
}

func handlePassphraseEncrypt(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call)
	if err != nil {
		return mapError(call, err)
	}
	p, err := passphrase(call, "work-factor", "work_factor", 18)
	if err != nil {
		return mapError(call, err)
	}
	res, out, ok := confirmed(ctx, call, t, func(t client.Target) (client.EncryptResult, error) {
		return newClient().EncryptPassphrase(ctx, call, t, p, on(call, "armor"))
	})
	if !ok {
		return out
	}
	return encrypted(call, t, res, fields{"work_factor": res.WorkFactor})
}

func decrypted(call provider.Call, t client.Target, res client.DecryptResult, more fields) contract.Outcome {
	data := fields{
		"input": t.Input, "output": t.Output, "input_bytes": res.InputBytes, "output_bytes": res.Content,
		"armor": res.Armor, "post_quantum": res.PostQuantum(),
	}
	for key, value := range more {
		data[key] = value
	}
	text := fields{"Input": provider.Display(t.Input), "Output": provider.Display(t.Output), "Size": call.Printer.Size(res.Content)}
	if t.DryRun {
		data["dry_run"], data["overwrite"] = true, res.Overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		provider.PrintLine(call, call.Printer.T("age.text.decrypt_plan", text))
	} else {
		data["overwritten"] = res.Overwrite
		provider.PrintLine(call, call.Printer.T("age.text.decrypt_done", text))
	}
	return contract.Outcome{Data: data}
}

func handleDecrypt(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call)
	if err != nil {
		return mapError(call, err)
	}
	res, out, ok := confirmed(ctx, call, t, func(t client.Target) (client.DecryptResult, error) {
		return newClient().Decrypt(ctx, call, t, call.Lists["identity"])
	})
	if !ok {
		return out
	}
	return decrypted(call, t, res, fields{"recipients": len(res.Types), "key_types": res.Types})
}

func handlePassphraseDecrypt(ctx context.Context, call provider.Call) contract.Outcome {
	t, err := target(call)
	if err != nil {
		return mapError(call, err)
	}
	p, err := passphrase(call, "max-work-factor", "max_work_factor", 22)
	if err != nil {
		return mapError(call, err)
	}
	res, out, ok := confirmed(ctx, call, t, func(t client.Target) (client.DecryptResult, error) {
		return newClient().DecryptPassphrase(ctx, call, t, p)
	})
	if !ok {
		return out
	}
	return decrypted(call, t, res, fields{"work_factor": res.WorkFactor})
}
