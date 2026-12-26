package unrar

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/unrar/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusalsInBothModes(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	archive, text := put(t, at("x.rar"), whole), put(t, at("text"), "text")
	put(t, at("full/a.txt"), "mine")
	put(t, at("odd/a.txt/deep"), "a folder")
	put(t, at("s*r.rar"), whole)
	cut := put(t, at("cut.rar"), whole[:9])
	more := put(t, at("more.rar"), whole[:len(whole)-1]+"\x01")
	empty, two := put(t, at("empty"), "\nx"), put(t, at("two"), strings.Repeat("a", 512))
	locked := put(t, filepath.Join(t.TempDir(), "locked"), whole)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	link := func(target string) string {
		return one(`        Name: up\n        Type: Unix symbolic link\n      Target: `+target+`\n        Size: 0`, "0")
	}
	named := func(name string) string {
		return one(`        Name: `+name+`\n        Type: File\n        Size: 1`, "1")
	}
	longer := one(`        Name: a.txt\n        Type: File\n        Size: 7\n Packed size: 6\n Compression: RAR 5.0(v50) -m0 -md=128k`, "7")
	put(t, at("linked/x"), "")
	if err := os.Symlink(at("full"), at("linked/docs")); err != nil {
		t.Fatal(err)
	}
	twice := `case "$1" in lt) printf '\nU\n\nArchive: x\nDetails: RAR 5\n\n        Name: b/a\n        Type: File\n        Size: 1\n\n        Name: c/a\n        Type: File\n        Size: 1\n\n'; exit 0;; l) printf 'x\n 2 2\n'; exit 0;; esac`
	// The second of two names matches nothing.
	half := `case "$*" in *a.txt*nope) ;; lt*nope) printf '\nU\n\nArchive: x\nDetails: RAR 5\n\n'; exit 0;; l*nope) printf 'Details: RAR 5\n  0 files\n'; exit 0;; esac`
	for name, tc := range map[string]struct {
		extra, path string
		args        []string
		flags       flags
		lists       map[string][]string
		want        contract.Code
	}{
		"missing archive":    {"", "extract", []string{at("nope.rar"), at("o")}, nil, nil, client.CodeFileNotFound},
		"folder as archive":  {"", "extract", []string{dir, at("o")}, nil, nil, contract.UsageInvalid},
		"mask as archive":    {"", "extract", []string{at("s*r.rar"), at("o")}, nil, nil, contract.UsageInvalid},
		"cut archive":        {"", "extract", []string{cut, at("o")}, nil, nil, client.CodeInvalidArchive},
		"no RAR mark":        {"", "extract", []string{text, at("o")}, nil, nil, client.CodeInvalidArchive},
		"more volumes":       {"", "extract", []string{more, at("o")}, nil, nil, client.CodeVolumeMissing},
		"second volume":      {`[ "$1" != lt ] || { printf '\nU\n\nArchive: x\nDetails: RAR 5, volume 2\n\n'; exit 0; }`, "extract", []string{archive, at("o")}, nil, nil, contract.UsageInvalid},
		"no archive for l":   {`printf '\nU\n\nx is not RAR archive\n'; exit 0`, "extract", []string{archive, at("o")}, nil, nil, client.CodeInvalidArchive},
		"occupied":           {"", "extract", []string{archive, at("full")}, nil, nil, contract.ConfirmationRequired},
		"flat occupied":      {`[ "$1" != e ] || { echo hello > "$last/a.txt"; echo nested > "$last/c.txt"; exit 0; }`, "extract", []string{archive, at("full")}, flags{"flat": "true"}, nil, contract.ConfirmationRequired},
		"folder in the way":  {"", "extract", []string{archive, at("odd")}, flags{"force": "true"}, nil, client.CodeOutputExists},
		"file as folder":     {"", "extract", []string{archive, text}, nil, nil, client.CodeOutputExists},
		"missing parent":     {"", "extract", []string{archive, at("gone/../o/p")}, nil, nil, contract.UsageInvalid},
		"empty folder name":  {"", "extract", []string{archive, ""}, nil, nil, contract.UsageInvalid},
		"over the archive":   {`case "$1" in x) echo hello > "$last/x.rar"; exit 0;; esac; ` + named("x.rar"), "extract", []string{archive, dir}, flags{"force": "true", "keep-broken": "true"}, nil, contract.UsageInvalid},
		"absolute link":      {link("/etc"), "extract", []string{archive, at("o")}, nil, nil, client.CodeUnsafeEntry},
		"climbing link":      {link("a/../../b"), "extract", []string{archive, at("o")}, nil, nil, client.CodeUnsafeEntry},
		"parent entry":       {named("../x"), "extract", []string{archive, at("o")}, nil, nil, client.CodeUnsafeEntry},
		"absolute entry":     {named("/x"), "extract", []string{archive, at("o")}, nil, nil, client.CodeUnsafeEntry},
		"nothing matches":    {`case "$1" in lt) printf '\nU\n\nArchive: x\nDetails: RAR 5\n\n'; exit 0;; l) printf 'Details: RAR 5\n  0 files\n'; exit 0;; esac`, "extract", []string{archive, at("o")}, nil, map[string][]string{"entry": {"nope"}}, client.CodeEntryNotFound},
		"unclear mask":       {`case "$1" in lt) printf '\nU\n\nArchive: x\nDetails: RAR 5\n\n        Name: *\n        Type: File\n        Size: 1\n\n        Name: b\n        Type: File\n        Size: 1\n\n'; exit 0;; l) printf 'x\n 2 2\n'; exit 0;; esac`, "extract", []string{archive, at("o")}, nil, map[string][]string{"entry": {"*"}}, contract.UsageInvalid},
		"longer size":        {longer, "extract", []string{archive, at("o")}, nil, nil, client.CodeInvalidArchive},
		"longer size, skip":  {longer, "extract", []string{archive, at("o")}, flags{"existing": "skip"}, nil, client.CodeInvalidArchive},
		"longer size, entry": {longer, "entry", []string{archive, "a.txt", at("o")}, nil, nil, client.CodeInvalidArchive},
		"link in the way":    {"", "extract", []string{archive, at("linked")}, flags{"force": "true"}, nil, client.CodeOutputExists},
		"folder, freshen":    {`[ "$1" != x ] || exit 10`, "extract", []string{archive, at("odd")}, flags{"existing": "freshen"}, nil, client.CodeOutputExists},
		"one new name":       {twice, "extract", []string{archive, at("o")}, flags{"flat": "true", "existing": "skip"}, nil, contract.UsageInvalid},
		"half of the names":  {half, "extract", []string{archive, at("o")}, nil, map[string][]string{"entry": {"a.txt", "nope"}}, client.CodeEntryNotFound},
		"entry in old case":  {"", "extract", []string{archive, at("o")}, flags{"uppercase": "true"}, map[string][]string{"entry": {"a.txt"}}, contract.UsageInvalid},
		"mask in old case":   {"", "extract", []string{archive, at("o")}, flags{"lowercase": "true"}, map[string][]string{"exclude": {"*.TXT"}}, contract.UsageInvalid},
		"strip in old case":  {"", "extract", []string{archive, at("o")}, flags{"uppercase": "true", "strip": "docs"}, nil, contract.UsageInvalid},
		"slash as entry":     {"", "extract", []string{archive, at("o")}, nil, map[string][]string{"entry": {"/"}}, contract.UsageInvalid},
		"list as exclude":    {"", "extract", []string{archive, at("o")}, nil, map[string][]string{"exclude": {"@list"}}, contract.UsageInvalid},
		"negative size":      {"", "extract", []string{archive, at("o")}, flags{"smaller-than": "-1"}, nil, contract.UsageInvalid},
		"no time":            {"", "extract", []string{archive, at("o")}, flags{"after": "yesterday"}, nil, contract.UsageInvalid},
		"two cases":          {"", "extract", []string{archive, at("o")}, flags{"lowercase": "true", "uppercase": "true"}, nil, contract.UsageInvalid},
		"force and existing": {"", "extract", []string{archive, at("o")}, flags{"force": "true", "existing": "skip"}, nil, contract.UsageInvalid},
		"unknown existing":   {"", "extract", []string{archive, at("o")}, flags{"existing": "ask"}, nil, contract.UsageInvalid},
		"strip outside":      {"", "extract", []string{archive, at("o")}, flags{"strip": "../x"}, nil, contract.UsageInvalid},
		"empty password":     {"", "extract", []string{archive, at("o")}, flags{"password-file": empty}, nil, contract.UsageInvalid},
		"long password":      {"", "extract", []string{archive, at("o")}, flags{"password-file": two}, nil, contract.UsageInvalid},
		"no password":        {one(`        Name: s\n        Type: File\n        Size: 1\n       Flags: encrypted `, "1"), "extract", []string{archive, at("o")}, nil, nil, client.CodePasswordRequired},
		"wrong password":     {`echo 'Incorrect password for x' >&2; exit 11`, "extract", []string{archive, at("o")}, flags{"password-file": text}, nil, client.CodePasswordWrong},
		"occupied entry":     {"", "entry", []string{archive, "a.txt", text}, nil, nil, contract.ConfirmationRequired},
		"missing entry":      {"", "entry", []string{archive, "docs", at("o")}, nil, nil, client.CodeEntryNotFound},
		"entry on archive":   {one(`        Name: a.txt\n        Type: File\n        Size: 6`, "6"), "entry", []string{archive, "a.txt", archive}, flags{"force": "true"}, nil, contract.UsageInvalid},
		"empty entry":        {one(`        Name: z\n        Type: File\n        Size: 0`, "0"), "entry", []string{archive, "z", at("o")}, nil, nil, client.CodeEmptyEntry},
		"several entries":    {"", "entry", []string{archive, "*", at("o")}, nil, nil, contract.UsageInvalid},
		"folder as entry":    {"", "entry", []string{archive, "docs/", at("o")}, nil, nil, contract.UsageInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			extra := tc.extra
			if tc.path == "entry" && strings.HasPrefix(name, "occupied") {
				extra = one(`        Name: a.txt\n        Type: File\n        Size: 6`, "6")
			}
			tool(t, extra)
			c := provider.Call{Path: "unrar " + tc.path, Args: tc.args, Flags: tc.flags, Lists: tc.lists, Printer: printer(t)}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.want, Exit: contract.ExitUsage}, dir)
		})
	}
	tool(t, longer)
	fails(t, call(t, "test", nil, archive), client.CodeInvalidArchive, contract.ExitUsage)
	if os.Geteuid() != 0 {
		tool(t, "")
		c := call(t, "extract", nil, locked, at("o"))
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}, at("full"))
	}
}
