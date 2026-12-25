package oxipng

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/oxipng/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// refuses checks both modes of a command that writes, and the only mode of estimate.
func refuses(t *testing.T, call provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	if call.Path != "oxipng estimate" {
		providertest.Refuses(t, Provider, call, want, dir)
		return
	}
	if v, data, _ := run(t, call); v != want || data != nil {
		t.Errorf("got %+v %v, want %+v", v, data, want)
	}
}

func TestRefusals(t *testing.T) {
	tool(t, "work")
	dir := folder(t)
	a := []string{"a.png", "new.png"}
	for i := range 1001 {
		put(t, fmt.Sprintf("many/%d.png", i), nil)
	}
	deep := still(100, piece("bKGD", make([]byte, 6)))
	copy(deep[8:], piece("IHDR", []byte{0, 0, 0, 4, 0, 0, 0, 8, 16, 2, 0, 0, 0}))
	put(t, "deep.png", deep)
	force := func(f flags) flags { f["force"] = "true"; return f }
	for name, tc := range map[string]struct {
		verb  string
		flags flags
		args  []string
		code  contract.Code
	}{
		"missing":            {"optimize", nil, []string{"none.png", "new.png"}, client.CodeFileNotFound},
		"missing in a batch": {"estimate", nil, []string{"a.png", "none.png"}, client.CodeFileNotFound},
		"not a png":          {"optimize", nil, []string{"invalid.dat", "new.png"}, client.CodeInvalidPNG},
		"cut":                {"estimate", nil, []string{"cut.dat"}, client.CodeInvalidPNG},
		"cut in a batch":     {"replace", force(flags{}), []string{"a.png", "cut.dat"}, client.CodeInvalidPNG},
		"checksum":           {"optimize", nil, []string{"checksum.dat", "new.png"}, client.CodeBadChecksum},
		"large":              {"optimize", flags{"max-raw-size": "100"}, a, client.CodeTooLarge},
		"large pixels":       {"estimate", flags{"max-raw-size": "191"}, []string{"a.png"}, client.CodeTooLarge},
		"occupied":           {"optimize", nil, []string{"a.png", "kept.png"}, contract.ConfirmationRequired},
		"replace":            {"replace", nil, []string{"a.png"}, contract.ConfirmationRequired},
		"occupied export":    {"export", flags{"output-dir": "twin"}, []string{"a.png"}, contract.ConfirmationRequired},
		"same file":          {"optimize", force(flags{}), []string{"a.png", "./a.png"}, contract.UsageInvalid},
		"output is a link":   {"optimize", force(flags{}), []string{"b.png", "link.png"}, contract.UsageInvalid},
		"replace a link":     {"replace", force(flags{}), []string{"link.png"}, contract.UsageInvalid},
		"other extension":    {"optimize", nil, []string{"a.png", "new.jpg"}, contract.UsageInvalid},
		"kept depth":         {"optimize", flags{"scale16": "true", "keep": "bKGD"}, []string{"deep.png", "new.png"}, contract.UsageInvalid},
		"dots after nothing": {"optimize", nil, []string{"none/../a.png", "new.png"}, client.CodeFileNotFound},
		"output after dots":  {"optimize", nil, []string{"a.png", "none/../new.png"}, contract.UsageInvalid},
		"too many":           {"estimate", flags{"recursive": "true"}, []string{"many"}, contract.UsageInvalid},
		"no output folder":   {"optimize", nil, []string{"a.png", "none/new.png"}, contract.UsageInvalid},
		"no export folder":   {"export", flags{"output-dir": "none"}, []string{"a.png"}, contract.UsageInvalid},
		"empty folder name":  {"export", flags{"output-dir": ""}, []string{"a.png"}, contract.UsageInvalid},
		"export on itself":   {"export", force(flags{"output-dir": "."}), []string{"a.png"}, contract.UsageInvalid},
		"export collision":   {"export", flags{"output-dir": "empty"}, []string{"a.png", "twin/a.png"}, contract.UsageInvalid},
		"suffix":             {"export", flags{"output-dir": "empty", "suffix": "/x"}, []string{"a.png"}, contract.UsageInvalid},
		"twice":              {"estimate", nil, []string{"a.png", "link.png"}, contract.UsageInvalid},
		"folder":             {"estimate", nil, []string{"sub"}, contract.UsageInvalid},
		"empty folder":       {"estimate", flags{"recursive": "true"}, []string{"empty"}, contract.UsageInvalid},
		"level":              {"optimize", flags{"level": "7"}, a, contract.UsageInvalid},
		"iterations":         {"optimize", flags{"iterations": "3"}, a, contract.UsageInvalid},
		"no iteration":       {"optimize", flags{"zopfli": "true", "iterations": "0"}, a, contract.UsageInvalid},
		"size limit":         {"optimize", flags{"max-raw-size": "0"}, a, contract.UsageInvalid},
		"strip and keep":     {"optimize", flags{"strip": "all", "keep": "tEXt"}, a, contract.UsageInvalid},
		"strip a pixel":      {"optimize", flags{"strip": "IDAT"}, a, contract.UsageInvalid},
		"strip an option":    {"optimize", flags{"strip": "--force"}, a, contract.UsageInvalid},
		"keep nothing":       {"optimize", flags{"keep": ""}, a, contract.UsageInvalid},
		"interlace":          {"optimize", flags{"interlace": "some"}, a, contract.UsageInvalid},
		"animated depth":     {"optimize", flags{"scale16": "true"}, []string{"anim.png", "new.png"}, contract.UsageInvalid},
		"animated interlace": {"optimize", flags{"interlace": "on"}, []string{"anim.png", "new.png"}, contract.UsageInvalid},
		"animated keep":      {"estimate", flags{"keep": "tEXt"}, []string{"anim.png"}, contract.UsageInvalid},
	} {
		t.Run(name, func(t *testing.T) { refuses(t, newCall(t, tc.verb, tc.flags, tc.args...), usage(tc.code), dir) })
	}
	t.Run("unreadable", func(t *testing.T) {
		if os.Geteuid() == 0 {
			// The super user reads every file, so the mapping itself is the check.
			v := registry(t).Decide(failure(newCall(t, "optimize", nil), &client.PathError{Code: client.CodePermissionDenied, Path: "a.png"}))
			if v != usage(client.CodePermissionDenied) {
				t.Errorf("got %+v", v)
			}
			return
		}
		put(t, "secret.png", tagged())
		if err := os.Chmod("secret.png", 0); err != nil {
			t.Fatal(err)
		}
		for _, dry := range []string{"true", "false"} {
			if v, _, _ := run(t, newCall(t, "optimize", flags{"dry-run": dry}, "secret.png", "new.png")); v != usage(client.CodePermissionDenied) {
				t.Errorf("dry run %s: got %+v", dry, v)
			}
		}
	})
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := folder(t)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	refuses(t, newCall(t, "optimize", nil, "a.png", "new.png"), want, dir)
	refuses(t, newCall(t, "replace", flags{"force": "true"}, "a.png"), want, dir)
	refuses(t, newCall(t, "export", flags{"output-dir": "empty"}, "a.png"), want, dir)
	refuses(t, newCall(t, "estimate", nil, "a.png"), want, dir)
}

// TestToolErrors gives each error text of oxipng its code, also when oxipng exits 0.
func TestToolErrors(t *testing.T) {
	runtime := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for mode, want := range map[string]contract.Verdict{
		"error-invalid": usage(client.CodeInvalidPNG), "error-cut": usage(client.CodeInvalidPNG), "error-data": usage(client.CodeInvalidPNG),
		"error-crc": usage(client.CodeBadChecksum), "error-large": usage(client.CodeTooLarge), "error-fragile": usage(contract.UsageInvalid),
		"error-new": runtime, "garbage": runtime, "missing": runtime, "exit": runtime, "truncated": runtime, "trailing": runtime, "end": runtime, "pixels": runtime, "chunks": runtime,
	} {
		t.Run(mode, func(t *testing.T) {
			tool(t, mode)
			dir := folder(t)
			refuses(t, newCall(t, "optimize", nil, "a.png", "new.png"), want, dir)
			refuses(t, newCall(t, "replace", flags{"force": "true"}, "a.png"), want, dir)
		})
	}
}

func TestDamage(t *testing.T) {
	tool(t, "pixels")
	folder(t)
	_, _, out := run(t, newCall(t, "optimize", nil, "a.png", "new.png"))
	if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, "would change how \"a.png\" looks") {
		t.Errorf("got %+v", out.Errors)
	}
}
