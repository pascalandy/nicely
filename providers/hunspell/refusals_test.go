package hunspell

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/hunspell/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

type refusal struct {
	name, path, list, mode string
	args                   []string
	flags                  map[string]string
	code                   contract.Code
	exit                   contract.ExitCode
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	text := write(t, at("notes.txt"), "hello wrld\n")
	kept := write(t, at("kept.txt"), "kept\n")
	latin := write(t, at("latin.txt"), "caf\xe9\n")
	empty := write(t, at("empty.txt"), "")
	brokenZip := write(t, at("broken.odt"), "PK\x03\x04cut")
	zipped := write(t, at("letter.odt"), zippedDocument(t, "<x>hello</x>\n"))
	out := at("out.txt")
	usage, failed := contract.ExitUsage, contract.ExitRuntime
	pipe := func(body string) string { return "printf '%s\\n' '" + versionLine + "' " + body }
	for _, tc := range []refusal{
		{"missing", "hunspell fix", loaded, "exit 9", []string{at("absent"), out}, nil, client.CodeFileNotFound, usage},
		{"missing parent", "hunspell fix", loaded, "exit 9", []string{dir + "/absent/../notes.txt", out}, nil, client.CodeFileNotFound, usage},
		{"folder", "hunspell fix", loaded, "exit 9", []string{dir, out}, nil, contract.UsageInvalid, usage},
		{"format", "hunspell fix", loaded, "exit 9", []string{text, out}, map[string]string{"format": "pdf"}, contract.UsageInvalid, usage},
		{"not utf-8", "hunspell fix", loaded, "exit 9", []string{latin, out}, nil, client.CodeInvalidText, usage},
		{"empty", "hunspell fix", loaded, "exit 9", []string{empty, out}, nil, client.CodeEmptyInput, usage},
		{"broken document", "hunspell fix", loaded, "exit 9", []string{brokenZip, out}, nil, client.CodeInvalidDocument, usage},
		{"zipped document", "hunspell fix", loaded, "exit 9", []string{zipped, out}, nil, client.CodeUnsupportedFormat, usage},
		{"occupied", "hunspell fix", loaded, "exit 9", []string{text, kept}, nil, contract.ConfirmationRequired, usage},
		{"same file", "hunspell fix", loaded, "exit 9", []string{text, text}, map[string]string{"force": "true"}, contract.UsageInvalid, usage},
		{"missing folder", "hunspell fix", loaded, "exit 9", []string{text, at("none/out.txt")}, nil, contract.UsageInvalid, usage},
		{"missing personal", "hunspell fix", loaded, "exit 9", []string{text, out}, map[string]string{"personal": at("absent")}, client.CodeFileNotFound, usage},
		{"no dictionary", "hunspell fix", absent, "exit 9", []string{text, out}, nil, client.CodeDictionaryNotFound, usage},
		{"no extension", "hunspell fix", loaded, "exit 9", []string{text, out}, map[string]string{"dictionary": "toy,none"}, client.CodeDictionaryNotFound, usage},
		{"empty name", "hunspell fix", loaded, "exit 9", []string{text, out}, map[string]string{"dictionary": "toy,"}, contract.UsageInvalid, usage},
		{"damaged dictionary", "hunspell fix", loaded + "; echo 'Hash Manager Error : 4' >&2", "exit 9", []string{text, out}, nil, client.CodeInvalidDictionary, usage},
		{"cut affix file", "hunspell fix", loaded + "; echo 'Failure loading aff file ./toy.aff' >&2", "exit 9", []string{text, out}, nil, client.CodeInvalidDictionary, usage},
		{"unknown encoding", "hunspell fix", loaded + "; echo 'error - iconv_open: X -> UTF-8' >&2", "exit 9", []string{text, out}, nil, client.CodeInvalidDictionary, usage},
		{"drifted list", "hunspell fix", "echo other >&2", "exit 9", []string{text, out}, nil, contract.Runtime, failed},
		{"learn occupied", "hunspell learn", loaded, "exit 9", []string{kept, "word"}, nil, contract.ConfirmationRequired, usage},
		{"learn two words", "hunspell learn", loaded, "exit 9", []string{out, "two words"}, nil, contract.UsageInvalid, usage},
		{"learn an affix", "hunspell learn", loaded, "exit 9", []string{out, "word/model"}, nil, contract.UsageInvalid, usage},
		{"learn a ban", "hunspell learn", loaded, "exit 9", []string{out, "*word"}, nil, contract.UsageInvalid, usage},
		{"learn latin", "hunspell learn", loaded, "exit 9", []string{latin, "word"}, map[string]string{"force": "true"}, client.CodeInvalidText, usage},

		{"unmatched exit", "hunspell list", loaded, "echo boom >&2; exit 1", []string{text}, nil, contract.Runtime, failed},
		{"late damage", "hunspell list", loaded, "echo 'error: x: empty dic file' >&2", []string{text}, nil, client.CodeInvalidDictionary, usage},
		{"pipe without header", "hunspell check", loaded, "echo '*'", []string{text}, nil, contract.Runtime, failed},
		{"pipe cut short", "hunspell check", loaded, pipe("'*'"), []string{text}, nil, contract.Runtime, failed},
		{"pipe wrong count", "hunspell check", loaded, pipe("'& wrld 2 7: world' ''"), []string{text}, nil, contract.Runtime, failed},
		{"pipe too long", "hunspell check", loaded, pipe("'*' '' '*' ''"), []string{text}, nil, contract.Runtime, failed},
		{"drifted locate", "hunspell locate", loaded, "echo wrld", []string{text}, nil, contract.Runtime, failed},
		{"drifted script", "hunspell sed-script", loaded, "echo wrld", []string{text}, nil, contract.Runtime, failed},
		{"cut stems", "hunspell stem", loaded, "echo 'hello hello'", []string{text}, nil, contract.Runtime, failed},
		{"mixed analyses", "hunspell analyze", loaded, "printf 'a b\\nc d\\n\\n'", []string{text}, nil, contract.Runtime, failed},
		{"cut trace", "hunspell trace", loaded, "echo 'word \"a\"'", []string{text}, nil, contract.Runtime, failed},
		{"drifted trace", "hunspell trace", loaded, "echo '  result correct'", []string{text}, nil, contract.Runtime, failed},
		{"drifted suffixes", "hunspell suffixes", loaded, "echo walks", []string{"walk"}, nil, contract.Runtime, failed},
		{"suffixes of two words", "hunspell suffixes", loaded, "exit 9", []string{"walk home"}, nil, contract.UsageInvalid, usage},
		{"entries with two words", "hunspell entries", loaded, pipe("'*' '*' ''"), []string{text}, nil, client.CodeNotOneWord, usage},
		{"named dictionary", "hunspell dictionaries", absent, "exit 9", nil, map[string]string{"dictionary": "none"}, client.CodeDictionaryNotFound, usage},
		{"accepted missing", "hunspell accepted", loaded, "exit 9", []string{at("absent")}, nil, client.CodeFileNotFound, usage},
		{"lines missing", "hunspell lines", loaded, "exit 9", []string{at("absent")}, nil, client.CodeFileNotFound, usage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, versionLine, tc.list, tc.mode)
			call := provider.Call{Path: tc.path, Args: tc.args, Flags: tc.flags, Printer: testPrinter(t)}
			want := contract.Verdict{Lead: tc.code, Exit: tc.exit}
			// Refuses compares the run with the dry run, which only the writing commands have.
			if tc.path == "hunspell fix" || tc.path == "hunspell learn" {
				providertest.Refuses(t, Provider, call, want, dir)
				return
			}
			call.JSON = true
			if v := registry(t).Decide(Provider.Handlers[tc.path](t.Context(), call)); v != want {
				t.Fatalf("got %+v", v)
			}
		})
	}
}
