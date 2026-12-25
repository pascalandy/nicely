package pdfcpu

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/pdfcpu/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusalsInBothModes(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	pdf, bad, note := put(t, at("in.pdf"), sample), put(t, at("bad.pdf"), "text\n"), put(t, at("note.txt"), "note")
	locked := put(t, at("locked.pdf"), "%PDF-1.7 3 true\n%%EOF\n")
	comma, picture := put(t, at("a,b.txt"), "x"), put(t, at("picture.png"), "x")
	remote := put(t, at("remote.json"), `{"pages":{"1":{"content":{"image":[{"src":"HTTPS://example.com/a.png"}]}}}}`)
	gone := put(t, at("gone.json"), `{"dirs":{"d":"/nope"},"images":{"i":{"src":"$d/a.png"}}}`)
	list, empty := put(t, at("list.json"), "[]"), put(t, at("empty"), "\n")
	put(t, at("x_2.pdf"), "mine")
	out := at("out.pdf")
	for name, tc := range map[string]struct {
		path  string
		args  []string
		flags flags
		lists map[string][]string
		want  contract.Code
	}{
		"missing input":       {"optimize", []string{at("nope.pdf"), out}, nil, nil, client.CodeFileNotFound},
		"folder input":        {"optimize", []string{dir, out}, nil, nil, contract.UsageInvalid},
		"no PDF":              {"optimize", []string{bad, out}, nil, nil, client.CodeInvalidPDF},
		"occupied output":     {"optimize", []string{pdf, note}, nil, nil, contract.ConfirmationRequired},
		"same path":           {"optimize", []string{pdf, pdf}, flags{"force": "true"}, nil, contract.UsageInvalid},
		"missing parent":      {"optimize", []string{pdf, dir + "/gone/../o.pdf"}, nil, nil, contract.UsageInvalid},
		"page after the last": {"trim", []string{pdf, out}, flags{"pages": "2-4"}, nil, client.CodePageNotFound},
		"page zero":           {"trim", []string{pdf, out}, flags{"pages": "0"}, nil, contract.UsageInvalid},
		"range backward":      {"trim", []string{pdf, out}, flags{"pages": "3-1"}, nil, contract.UsageInvalid},
		"empty pages":         {"trim", []string{pdf, out}, flags{"pages": ""}, nil, contract.UsageInvalid},
		"every page":          {"pages remove", []string{pdf, out}, flags{"pages": "even,odd"}, nil, contract.UsageInvalid},
		"degrees":             {"rotate", []string{pdf, out, "45"}, nil, nil, contract.UsageInvalid},
		"full turn":           {"rotate", []string{pdf, out, "360"}, nil, nil, contract.UsageInvalid},
		"sheet":               {"nup", []string{pdf, out, "5"}, nil, nil, contract.UsageInvalid},
		"booklet":             {"booklet", []string{pdf, out, "3"}, nil, nil, contract.UsageInvalid},
		"grid":                {"grid", []string{pdf, out, "0", "2"}, nil, nil, contract.UsageInvalid},
		"tiles":               {"ndown", []string{pdf, at("new"), "5"}, nil, nil, contract.UsageInvalid},
		"span":                {"split", []string{pdf, at("new")}, flags{"span": "0"}, nil, contract.UsageInvalid},
		"cut order":           {"split", []string{pdf, at("new")}, nil, map[string][]string{"before": {"3", "2"}}, contract.UsageInvalid},
		"cut after the last":  {"split", []string{pdf, at("new")}, nil, map[string][]string{"before": {"4"}}, client.CodePageNotFound},
		"no outline":          {"split", []string{pdf, at("new")}, flags{"bookmarks": "true"}, nil, client.CodeNothingFound},
		"occupied part":       {"split", []string{pdf, dir}, nil, nil, client.CodeOutputExists},
		"file as folder":      {"split", []string{pdf, note}, nil, nil, client.CodeOutputExists},
		"folder parent":       {"split", []string{pdf, at("no/new")}, nil, nil, contract.UsageInvalid},
		"metadata pages":      {"extract", []string{pdf, at("new")}, flags{"mode": "meta", "pages": "1"}, nil, contract.UsageInvalid},
		"one input":           {"merge", []string{out, pdf}, nil, nil, contract.UsageInvalid},
		"zip of three":        {"merge", []string{out, pdf, pdf, pdf}, flags{"zip": "true"}, nil, contract.UsageInvalid},
		"text as image":       {"import", []string{out, note}, nil, nil, contract.UsageInvalid},
		"missing image":       {"import", []string{out, at("nope.png")}, nil, nil, client.CodeFileNotFound},
		"network image":       {"create", []string{remote, out}, nil, nil, client.CodeNetwork},
		"local image":         {"create", []string{gone, out}, nil, nil, client.CodeFileNotFound},
		"no JSON":             {"create", []string{note, out}, nil, nil, client.CodeInvalidData},
		"empty text":          {"stamp add", []string{pdf, out}, flags{"text": " "}, nil, contract.UsageInvalid},
		"stamp image":         {"stamp add", []string{pdf, out}, flags{"image": note}, nil, contract.UsageInvalid},
		"no stamp":            {"stamp update", []string{pdf, out}, flags{"text": "x"}, nil, client.CodeNothingFound},
		"no watermark":        {"watermark remove", []string{pdf, out}, nil, nil, client.CodeNothingFound},
		"image object":        {"images update", []string{pdf, out, picture}, flags{"object": "3"}, nil, client.CodeItemNotFound},
		"comma":               {"attachments add", []string{pdf, out, comma}, nil, nil, contract.UsageInvalid},
		"same name twice":     {"attachments add", []string{pdf, out, note, note}, nil, nil, client.CodeItemExists},
		"absent file":         {"attachments remove", []string{pdf, out, "x"}, nil, nil, client.CodeItemNotFound},
		"no files":            {"portfolio extract", []string{pdf, at("new")}, nil, nil, client.CodeNothingFound},
		"empty outline":       {"bookmarks import", []string{pdf, out, remote}, nil, nil, client.CodeInvalidData},
		"keyword":             {"keywords add", []string{pdf, out, "a,b"}, nil, nil, contract.UsageInvalid},
		"absent keyword":      {"keywords remove", []string{pdf, out, "a"}, nil, nil, client.CodeItemNotFound},
		"property":            {"properties add", []string{pdf, out, "a"}, nil, nil, contract.UsageInvalid},
		"absent property":     {"properties remove", []string{pdf, out, "a"}, nil, nil, client.CodeItemNotFound},
		"preferences":         {"viewerpref set", []string{pdf, out, list}, nil, nil, client.CodeInvalidData},
		"empty password":      {"encrypt", []string{pdf, out}, flags{"owner-password-file": empty}, nil, contract.UsageInvalid},
		"missing password":    {"encrypt", []string{pdf, out}, flags{"owner-password-file": at("nope")}, nil, client.CodeFileNotFound},
		"protected":           {"encrypt", []string{locked, out}, flags{"owner-password-file": note}, nil, client.CodeEncrypted},
		"clear":               {"decrypt", []string{pdf, out}, nil, nil, client.CodeNotEncrypted},
		"clear permissions":   {"permissions set", []string{pdf, out}, flags{"owner-password-file": note, "permissions": "all"}, nil, client.CodeNotEncrypted},
	} {
		t.Run(name, func(t *testing.T) {
			call := provider.Call{Path: "pdfcpu " + tc.path, Args: tc.args, Flags: tc.flags, Lists: tc.lists, Printer: printer(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.want, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	file := put(t, filepath.Join(t.TempDir(), "x.pdf"), sample)
	for path := range Provider.Handlers {
		for _, dry := range []string{"false", "true"} {
			call := provider.Call{Path: path, Args: []string{file, file, file, file}, Flags: flags{"dry-run": dry}, JSON: true}
			got := registry(t).Decide(outcome(t, call))
			if got.Lead != contract.PrereqMissing || got.Exit != contract.ExitHuman {
				t.Errorf("%s: %+v", path, got)
			}
		}
	}
}
