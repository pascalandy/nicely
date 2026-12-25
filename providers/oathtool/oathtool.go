// Package oathtool generates and checks one-time passwords through Nicely.
package oathtool

import (
	"context"
	"embed"
	"errors"
	"strconv"
	"time"

	"github.com/pascalandy/nicely/providers/oathtool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the oathtool commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"oathtool hotp check":    checking(oath.CheckHOTP),
		"oathtool hotp generate": generating(oath.GenerateHOTP),
		"oathtool totp check":    checking(oath.CheckTOTP),
		"oathtool totp generate": generating(oath.GenerateTOTP),
	},
}

type fields = map[string]any

var oath = client.Client{Manifest: manifest}

var keyFileMessages = map[contract.Code]string{
	client.CodeFileNotFound:     "file_not_found",
	client.CodePermissionDenied: "permission_denied",
	client.CodeInvalidKey:       "invalid_key",
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var file *client.KeyFileError
	if errors.As(err, &file) {
		if name, ok := keyFileMessages[file.Code]; ok {
			return provider.Fail(call, file.Code, "oathtool.error."+name, "oathtool.hint."+name, fields{"Path": provider.Display(file.Path)})
		}
	}
	var missed *client.NoMatchError
	if errors.As(err, &missed) {
		return provider.Fail(call, client.CodeNoMatch, "oathtool.error.no_match", "oathtool.hint.no_match", fields{"Window": missed.Window})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "oathtool.error.usage", "oathtool.hint."+usage.Field, fields{"Detail": usage.Detail})
	}
	return provider.Fail(call, contract.Runtime, "oathtool.error.runtime", "oathtool.hint.runtime", nil)
}

// options reads the flags. An empty time is a mistake of the caller, such as an unset variable, and never the current time.
func options(call provider.Call) (client.Options, error) {
	for _, name := range []string{"now", "start-time"} {
		if value, given := call.Flags[name]; given && value == "" {
			return client.Options{}, &client.UsageError{Field: "time", Detail: "--" + name + " is empty"}
		}
	}
	return client.Options{
		Counter:     call.Flags["counter"],
		Count:       call.Flags["count"],
		Window:      call.Flags["window"],
		Digits:      call.Flags["digits"],
		Algorithm:   call.Flags["algorithm"],
		Now:         call.Flags["now"],
		StartTime:   call.Flags["start-time"],
		StepSeconds: call.Flags["step"],
		Base32:      call.Flags["base32"] == "true",
	}, nil
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func addClock(data fields, clock *client.Clock) {
	if clock == nil {
		return
	}
	data["algorithm"] = clock.Algorithm
	data["time"] = time.Unix(clock.Time, 0).UTC().Format(time.RFC3339)
	data["start_time"] = time.Unix(clock.StartTime, 0).UTC().Format(time.RFC3339)
	data["step_seconds"] = clock.StepSeconds
	data["seconds_left"] = clock.SecondsLeft
}

func generating(generate func(context.Context, provider.Call, string, client.Options) (client.Generated, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		path := argAt(call.Args, 0)
		flags, err := options(call)
		if err != nil {
			return mapError(call, err)
		}
		made, err := generate(ctx, call, path, flags)
		if err != nil {
			return mapError(call, err)
		}
		codes := make([]fields, len(made.Codes))
		for i, one := range made.Codes {
			provider.PrintLine(call, one.Code)
			codes[i] = fields{"counter": one.Counter, "code": one.Code}
		}
		first := made.Codes[0]
		value, err := strconv.Atoi(first.Code)
		if err != nil {
			return mapError(call, err)
		}
		data := fields{
			"key_file": path, "counter": first.Counter, "code": first.Code, "code_number": value,
			"digits": len(first.Code), "count": len(codes), "codes": codes,
		}
		addClock(data, made.Clock)
		return contract.Outcome{Data: data}
	}
}

func checking(check func(context.Context, provider.Call, string, string, client.Options) (client.Matched, error)) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		path := argAt(call.Args, 0)
		flags, err := options(call)
		if err != nil {
			return mapError(call, err)
		}
		found, err := check(ctx, call, path, argAt(call.Args, 1), flags)
		if err != nil {
			return mapError(call, err)
		}
		data := fields{"key_file": path, "valid": true, "counter": found.Counter}
		if found.Clock != nil {
			data["steps_away"] = found.Distance
			addClock(data, found.Clock)
			provider.PrintLine(call, call.Printer.T("oathtool.text.totp_valid", fields{"Steps": found.Distance}))
			return contract.Outcome{Data: data}
		}
		matched := found.Counter + found.Distance
		data["matched_counter"], data["next_counter"] = matched, matched+1
		provider.PrintLine(call, call.Printer.T("oathtool.text.hotp_valid", fields{"Counter": matched}))
		return contract.Outcome{Data: data}
	}
}
