package pdftk

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/pdftk/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func refusal(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

func TestRefusals(t *testing.T) {
	usage := contract.UsageInvalid
	owner := flags{"owner-password-file": "own.txt"}
	for name, tc := range map[string]struct {
		verb, args string
		flags      flags
		code       contract.Code
	}{
		"missing input":       {"rewrite", "none x", nil, usage},
		"folder input":        {"info", "folder", nil, usage},
		"no output folder":    {"rewrite", "a.pdf none/x", nil, usage},
		"parent of none":      {"rewrite", "a.pdf none/../x", nil, usage},
		"folder output":       {"rewrite", "a.pdf folder", flags{"force": "true"}, usage},
		"input as output":     {"rewrite", "a.pdf ./a.pdf", flags{"force": "true"}, usage},
		"layer as output":     {"stamp", "a.pdf b.pdf b.pdf", flags{"force": "true"}, usage},
		"password as output":  {"encrypt", "a.pdf own.txt", flags{"owner-password-file": "own.txt", "force": "true"}, usage},
		"occupied":            {"rewrite", "a.pdf old", nil, contract.ConfirmationRequired},
		"not a PDF":           {"rewrite", "junk.pdf x", nil, client.CodeInputInvalid},
		"layer not a PDF":     {"background", "a.pdf junk.pdf x", nil, client.CodeInputInvalid},
		"AES-256":             {"rewrite", "aes.pdf x", nil, client.CodeEncryptionUnknown},
		"accent in password":  {"encrypt", "a.pdf x", flags{"owner-password-file": "accent.txt"}, usage},
		"tab in password":     {"encrypt", "a.pdf x", flags{"owner-password-file": "tab.txt"}, usage},
		"two page numbers":    {"burst", "a.pdf folder", flags{"pattern": "p%d-%d.pdf"}, usage},
		"zero width":          {"burst", "a.pdf folder", flags{"pattern": "%00d.pdf"}, usage},
		"text as page number": {"burst", "a.pdf folder", flags{"pattern": "%s.pdf"}, usage},
		"locked":              {"cat", "x a.pdf locked.pdf", nil, client.CodePasswordRequired},
		"locked report":       {"fields", "locked.pdf", nil, client.CodePasswordRequired},
		"wrong password":      {"decrypt", "locked.pdf x", flags{"password-file": "bad.txt"}, client.CodePasswordWrong},
		"not locked":          {"decrypt", "a.pdf x", flags{"password-file": "own.txt"}, usage},
		"empty password":      {"encrypt", "a.pdf x", flags{"owner-password-file": "blank.txt"}, usage},
		"long password":       {"encrypt", "a.pdf x", flags{"owner-password-file": "own.txt", "user-password-file": "long.txt"}, usage},
		"no password file":    {"encrypt", "a.pdf x", flags{"owner-password-file": "none"}, usage},
		"other encryption":    {"encrypt", "junk.pdf x", owner, client.CodeInputInvalid},
		"page 0":              {"cat", "x a.pdf", flags{"range": "0"}, usage},
		"page after the end":  {"cat", "x a.pdf", flags{"range": "1-4"}, usage},
		"no such input":       {"shuffle", "x a.pdf", flags{"range": "B1"}, usage},
		"keyword as range":    {"cat", "x a.pdf", flags{"range": "output"}, usage},
		"empty range":         {"cat", "x a.pdf", flags{"range": "1even"}, usage},
		"rotation alone":      {"rotate", "a.pdf x east", nil, usage},
		"no rotation":         {"rotate", "a.pdf x 2", nil, usage},
		"rotation with input": {"rotate", "a.pdf x A2east", nil, usage},
		"no form to fill":     {"fill-form", "a.pdf values.fdf x", nil, client.CodeNoForm},
		"no form to save":     {"generate-fdf", "a.pdf x", nil, client.CodeNoForm},
		"no font file":        {"fill-form", "form.pdf values.fdf x", flags{"replacement-font": "none.ttf"}, usage},
		"attached twice":      {"attach", "full.pdf x one.txt", nil, client.CodeAttachmentConflict},
		"same name":           {"attach", "a.pdf x one.txt ./one.txt", nil, client.CodeAttachmentConflict},
		"attach to page 4":    {"attach", "a.pdf x one.txt", flags{"page": "4"}, usage},
		"attach to page +1":   {"attach", "a.pdf x one.txt", flags{"page": "+1"}, usage},
		"burst to no folder":  {"burst", "a.pdf none", nil, usage},
		"burst to a file":     {"burst", "a.pdf old", nil, usage},
		"pattern with folder": {"burst", "a.pdf folder", flags{"pattern": "x/%d.pdf"}, usage},
		"pattern without %d":  {"burst", "a.pdf folder", flags{"pattern": "x.pdf"}, usage},
		"hidden pattern":      {"burst", "a.pdf folder", flags{"pattern": ".%d"}, usage},
		"folder with percent": {"burst", "a.pdf ./%d", nil, usage},
		"unpack on a file":    {"unpack", "full.pdf .", nil, client.CodeOutputExists},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, "")
			dir := folderOf(t)
			if err := os.Mkdir("%d", 0o700); err != nil {
				t.Fatal(err)
			}
			call := newCall(t, tc.verb, tc.flags, strings.Fields(tc.args)...)
			if verbReads(tc.verb) {
				if v, _ := run(t, call); v != refusal(tc.code) {
					t.Errorf("%+v", v)
				}
				return
			}
			providertest.Refuses(t, Provider, call, refusal(tc.code), dir)
		})
	}
}

func verbReads(verb string) bool { return verb == "info" || verb == "fields" || verb == "annotations" }

// TestToolRefusals covers the messages that pdftk gives with exit 0 or 3, and the files that it leaves incomplete.
func TestToolRefusals(t *testing.T) {
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		verb, args, script string
		flags              flags
		want               contract.Verdict
	}{
		"form data":          {"fill-form", "form.pdf values.fdf x", `[ "$op" != fill_form ] || { echo 'Error: Failed to open form data file: ' >&2; exit 1; }`, nil, refusal(client.CodeDataInvalid)},
		"no such font":       {"fill-form", "form.pdf values.fdf x", `case "$rest" in *replacement*) echo 'Warning: could not find replacement font.' >&2; exit 3; esac`, flags{"replacement-font": "none"}, refusal(contract.UsageInvalid)},
		"skipped record":     {"update-info", "a.pdf new.txt x", `[ -z "$data" ] || echo 'pdftk Warning: data info record not valid -- skipped; data:' >&2`, nil, refusal(client.CodeDataInvalid)},
		"page of a record":   {"update-info", "a.pdf new.txt x", `[ -z "$data" ] || { echo 'pdftk Error in UpdateInfo(): page 9 not found;' >&2; exit 3; }`, nil, refusal(client.CodeDataInvalid)},
		"lost bookmark":      {"update-info", "a.pdf new.txt x", `[ -z "$data" ] || { printf '%%PDF-1.4\npage 0\npage 0\npage 0\nmark 0 Lost\n%%%%EOF\n' >"$out"; exit 0; }`, nil, refusal(client.CodeDataInvalid)},
		"skipped attachment": {"attach", "a.pdf x one.txt", `[ "$op" != attach_files ] || { echo 'Error: Failed to open attachment file: ' >&2; exit 0; }`, nil, failed},
		"lost attachment":    {"attach", "a.pdf x one.txt", `[ "$op" != attach_files ] || op=`, nil, failed},
		"java exception":     {"cat", "x a.pdf", `[ -z "$out" ] || { echo 'Unhandled Java Exception in create_output():' >&2; exit 2; }`, nil, failed},
		"no file":            {"rewrite", "a.pdf x", `[ -z "$out" ] || exit 0`, nil, failed},
		"cut file":           {"rewrite", "a.pdf x", `[ -z "$out" ] || { printf '%%PDF-1.4\npage 0\npage 0\npage 0\n' >"$out"; exit 0; }`, nil, failed},
		"cut page":           {"burst", "a.pdf folder", `[ "$op" != burst ] || { for n in 1 2 3; do echo %PDF-1.4 >"${out%/*}/$n.pdf"; done; exit 0; }`, nil, failed},
		"lost page":          {"rewrite", "a.pdf x", `[ -z "$out" ] || { printf '%%PDF-1.4\npage 0\n%%%%EOF\n' >"$out"; exit 0; }`, nil, failed},
		"wrong rotation":     {"rotate", "a.pdf x 2south", ``, nil, failed},
		"no layer":           {"stamp", "a.pdf b.pdf x", `[ -z "$data" ] || op=`, nil, failed},
		"form stays":         {"rewrite", "form.pdf x", `rest=`, flags{"flatten": "true"}, failed},
		"XFA stays":          {"rewrite", "form.pdf x", `rest=`, flags{"drop-xfa": "true"}, failed},
		"no protection":      {"encrypt", "a.pdf x", `owner=`, flags{"owner-password-file": "own.txt"}, failed},
		"open to all":        {"encrypt", "a.pdf x", `user=none`, flags{"owner-password-file": "own.txt", "user-password-file": "usr.txt"}, failed},
		"weak encryption":    {"encrypt", "a.pdf x", ``, flags{"owner-password-file": "own.txt", "strength": "40bit"}, failed},
		"empty report":       {"export-info", "a.pdf x", `case "$op" in dump*) exit 0; esac`, nil, failed},
		"cut report":         {"export-info", "a.pdf x", `case "$op" in dump*) echo 'NumberOfPages: 3'; exit 0; esac`, nil, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := folderOf(t)
			f := flags{}
			for k, v := range tc.flags {
				f[k] = v
			}
			if tc.verb != "burst" {
				writeFile(t, "x", "old")
				f["force"] = "true"
			}
			providertest.Refuses(t, Provider, newCall(t, tc.verb, f, strings.Fields(tc.args)...), tc.want, dir)
		})
	}
}

// TestIncompleteForm gives a data file without fields, or without the value of a field.
func TestIncompleteForm(t *testing.T) {
	for _, body := range []string{"", "/Fields [ ]", "/Fields [ /T (name) ]"} {
		tool(t, "fdf='"+body+"'")
		dir := folderOf(t)
		want := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
		providertest.Refuses(t, Provider, newCall(t, "generate-fdf", nil, "form.pdf", "x"), want, dir)
	}
}
