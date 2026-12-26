package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeDatabaseMissing      contract.Code = "CLAMAV_DATABASE_MISSING"
	CodeCertificatesMissing  contract.Code = "CLAMAV_CERTIFICATES_MISSING"
	CodeInvalidDatabase      contract.Code = "CLAMAV_INVALID_DATABASE"
	CodeFileNotFound         contract.Code = "CLAMAV_FILE_NOT_FOUND"
	CodePermissionDenied     contract.Code = "CLAMAV_PERMISSION_DENIED"
	CodeNoFiles              contract.Code = "CLAMAV_NO_FILES"
	CodeScanLimit            contract.Code = "CLAMAV_SCAN_LIMIT"
	CodeEncrypted            contract.Code = "CLAMAV_ENCRYPTED"
	CodeNotInfected          contract.Code = "CLAMAV_NOT_INFECTED"
	CodeOutputConflict       contract.Code = "CLAMAV_OUTPUT_CONFLICT"
	WarningDatabaseOld       contract.Code = "CLAMAV_DATABASE_OLD"
	databaseOld                            = "the virus database is older than 7 days"
	maxFileBytes             int64         = 2147483647
	scanSizeFactor                         = 4
	outputLimit, metadataCap               = 64_000_000, 32_000_000
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// PathError reports a refusal about one path, under the code that names its fix.
type PathError struct {
	Code contract.Code
	Path string
}

func (e *PathError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// UsageError reports an invalid argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure of clamscan that no rule maps.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "clamscan failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

// notScanned maps the alerts that mean that clamscan did not read a file in full. They are no malware.
var notScanned = []struct {
	prefix string
	code   contract.Code
}{
	{"Heuristics.Limits.Exceeded", CodeScanLimit},
	{"Heuristics.Encrypted", CodeEncrypted},
}

func unread(alert string) (contract.Code, bool) {
	for _, rule := range notScanned {
		if strings.HasPrefix(alert, rule.prefix) {
			return rule.code, true
		}
	}
	return "", false
}

// stderrRules maps the messages that sources/clamscan-database-experiments.txt records, in order.
// Each message means that the database did not load in full. installed is the code
// when the call names no database.
var stderrRules = []struct {
	pattern          string
	given, installed contract.Code
}{
	{"ca certificates directory is missing", CodeCertificatesMissing, CodeCertificatesMissing},
	// Without its certificates, clamscan also calls the database broken, so this row comes first.
	{"invalid certs directory", CodeCertificatesMissing, CodeCertificatesMissing},
	{"malformed database", CodeInvalidDatabase, CodeInvalidDatabase},
	{"broken or not a cvd file", CodeInvalidDatabase, CodeInvalidDatabase},
	{"unknown extension - skipping", CodeInvalidDatabase, CodeInvalidDatabase},
	{"failed to parse or load", CodeInvalidDatabase, CodeInvalidDatabase},
	{"no supported database files found", CodeInvalidDatabase, CodeDatabaseMissing},
	{"can't get file status", CodeInvalidDatabase, CodeDatabaseMissing},
}

func mapStderr(database string, stderr []byte) error {
	lower := strings.ToLower(string(stderr))
	for _, rule := range stderrRules {
		if strings.Contains(lower, rule.pattern) {
			if database == "" {
				return &PathError{Code: rule.installed}
			}
			return &PathError{Code: rule.given, Path: database}
		}
	}
	return nil
}
