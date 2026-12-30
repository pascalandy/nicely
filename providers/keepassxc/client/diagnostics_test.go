package client

import (
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestClassifyDiagnosticAnchoredShapes(t *testing.T) {
	cases := []struct {
		name   string
		stderr string
		args   []string
		want   contract.Code
	}{
		{"unlock", "Enter password to unlock base.kdbx:\nError while reading the database: Invalid credentials were provided, please try again.\nIf this reoccurs, then your database file may be corrupt.\n", []string{"db-info", "--", "base.kdbx"}, Unlock},
		{"failed-read", "Enter password to unlock invalid:\nError while reading the database: Failed to read database file.\n", []string{"db-info", "--", "invalid"}, contract.UsageInvalid},
		{"other-read-error", "Enter password to unlock cut:\nError while reading the database: No root group\n", []string{"db-info", "--", "cut"}, contract.UsageInvalid},
		{"entry-path", "Enter password to unlock base.kdbx:\nCould not find entry with path Missing.\n", []string{"show", "-a", "Title", "--", "base.kdbx", "Missing"}, Missing},
		{"no-results", "Enter password to unlock base.kdbx:\nNo results for that search term.\n", []string{"search", "--", "base.kdbx", "Nope"}, Missing},
		{"group-path", "Enter password to unlock base.kdbx:\nCould not find group with path Nope.\n", []string{"mv", "--", "base.kdbx", "Test", "Nope"}, Missing},
		{"attachment-name", "Enter password to unlock base.kdbx:\nCould not find attachment with name nope.\n", []string{"attachment-rm", "--", "base.kdbx", "Test", "nope"}, Missing},
		{"unknown-attribute", "Enter password to unlock base.kdbx:\nERROR: unknown attribute Nope.\n", []string{"show", "-a", "Nope", "--", "base.kdbx", "Test"}, Missing},
		{"no-totp", "Enter password to unlock base.kdbx:\nEntry with path Test has no TOTP set up.\n", []string{"show", "-t", "--", "base.kdbx", "Test"}, Missing},
		{"group-not-found", "Enter password to unlock base.kdbx:\nGroup Nope not found.\n", []string{"rmdir", "--", "base.kdbx", "Nope"}, Missing},
		{"entry-not-found", "Enter password to unlock base.kdbx:\nEntry absent not found.\n", []string{"rm", "--", "base.kdbx", "absent"}, Missing},
		{"create-collision", "Enter password to unlock base.kdbx:\nCould not create entry with path Test.\n", []string{"add", "-g", "--", "base.kdbx", "Test"}, Collision},
		{"group-collision", "Enter password to unlock base.kdbx:\nGroup Group already exists!\n", []string{"mkdir", "--", "base.kdbx", "Group"}, Collision},
		{"attachment-collision", "Enter password to unlock base.kdbx:\nAttachment note already exists for entry Test.\n", []string{"attachment-import", "--", "base.kdbx", "Test", "note", "bin"}, Collision},
		{"unknown-error", "Enter password to unlock base.kdbx:\nSomething unexpected happened.\n", []string{"db-info", "--", "base.kdbx"}, contract.Runtime},
		{"inline-unlock-prompt", "Enter password to unlock ./base.kdbx: Could not find entry with path Missing.\r\n", []string{"show", "-a", "Title", "--", "./base.kdbx", "Missing"}, Missing},
		{"inline-insert-prompt", "Insert password to unlock ./base.kdbx:Error while reading the database: Invalid credentials were provided, please try again.\n", []string{"db-info", "--", "./base.kdbx"}, Unlock},
		{"inline-create-prompts", "Enter password to encrypt database (optional): Repeat password: Could not create entry with path Test.\n", []string{"db-create", "-p", "--", "./new.kdbx"}, Collision},
		{"filename-has-unlock-text", "Enter password to unlock ./Invalid credentials were provided: \nCould not find entry with path Missing.\n", []string{"show", "-a", "Title", "--", "./Invalid credentials were provided", "Missing"}, Missing},
		{"filename-has-unlock-inline", "Enter password to unlock ./Invalid credentials were provided: Could not find entry with path Missing.\n", []string{"show", "-a", "Title", "--", "./Invalid credentials were provided", "Missing"}, Missing},
		{"entry-has-unlock-text", "Enter password to unlock base.kdbx:\nCould not find entry with path Invalid credentials were provided.\n", []string{"show", "-a", "Title", "--", "base.kdbx", "Invalid credentials were provided"}, Missing},
		{"entry-has-collision-text", "Enter password to unlock base.kdbx:\nCould not find entry with path already exists.\n", []string{"show", "-a", "Title", "--", "base.kdbx", "already exists"}, Missing},
		{"filename-has-missing-text", "Enter password to unlock ./Could not find entry with path: \nError while reading the database: Invalid credentials were provided, please try again.\nIf this reoccurs, then your database file may be corrupt.\n", []string{"show", "-a", "Title", "--", "./Could not find entry with path", "Test"}, Unlock},
		{"unanchored-fragment-ignored", "Notice: Invalid credentials were provided in filename\n", []string{"db-info", "--", "db.kdbx"}, contract.Runtime},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyDiagnostic([]byte(tc.stderr), tc.args); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
