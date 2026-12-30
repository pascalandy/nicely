// Package client runs sqlite-utils against private databases only.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Refusal string

func (r Refusal) Error() string { return string(r) }

const (
	missing   Refusal = "OBJECT_MISSING"
	tooLarge  Refusal = "RESULT_TOO_LARGE"
	input     Refusal = "INPUT_INVALID"
	database  Refusal = "DATABASE_INVALID"
	busy      Refusal = "DATABASE_BUSY"
	occupied  Refusal = "OUTPUT_OCCUPIED"
	conflict  Refusal = "OUTPUT_CONFLICT"
	sqlError  Refusal = "SQL_INVALID"
	operation Refusal = "OPERATION_FAILED"
)

var errMalformed = errors.New("invalid sqlite-utils response")

type Failure struct{ Outcome contract.Outcome }

func (*Failure) Error() string { return "program stopped" }

type Result struct {
	Write, Replace bool
	Size           int64
	Count          int
	Text, Detail   string
	Rows           []map[string]json.RawMessage
	Columns        int
	Schema         []Column
	Metrics        map[string]int64
}
type session struct {
	ctx     context.Context
	call    provider.Call
	program wrap.Program
	job     string
	headers []string
	result  Result
}

func (r Request) run(ctx context.Context, job string) (Result, error) {
	call := r.Call
	// Canonicalize only the private call, never the caller's slices or maps.
	call.Args = slices.Clone(call.Args)
	call.Flags = maps.Clone(call.Flags)
	call.Lists = maps.Clone(call.Lists)
	for key, values := range call.Lists {
		call.Lists[key] = slices.Clone(values)
	}
	s := session{ctx: ctx, call: call, job: job, program: wrap.Program{Name: "sqlite-utils", Manifest: r.Manifest, Timeout: 45 * time.Second, OutputLimit: 8000000, Env: map[string]string{"LC_ALL": "C", "PYTHONUTF8": "1", "PYTHONNOUSERSITE": "1", "PYTHONPATH": "", "PYTHONWARNINGS": "", "PYTHONINSPECT": ""}}}
	switch s.job {
	case "query", "memory", "rows", "tables", "views", "schema", "indexes", "triggers", "analyze-tables", "search", "dump":
	default:
		s.result.Write = true
	}
	s.result.Detail = call.Args[0]
	s.result.Metrics = map[string]int64{}
	err := s.process()
	return s.result, err
}

// Signatures from sources/errors.txt, sources/review.txt, sources/adverse.txt, sources/schema-trials.txt, sources/dependencies.txt, sources/effects.txt and the query trials in intake.toml.
var failures = []struct {
	pattern string
	code    Refusal
}{
	{"file is not a database", database},
	{"database disk image is malformed", database},
	{"database is locked", busy},
	{"no such table", missing},
	{"syntax error", sqlError},
	{"no such column", sqlError},
	{"no such function", sqlError},
	{"constraint failed", operation},
	{"foreign key mismatch", sqlError},
	{"circularly defined", sqlError},
	{"sqlite_utils.db.transformerror:", operation},
	{"already exists", operation},
	{"incomplete input", sqlError},
	{"column types must be one of", input},
	{"you did not supply a value for binding parameter", sqlError},
	{"not authorized", sqlError},
	{"ambiguous column name", sqlError},
	{"datatype mismatch", sqlError},
	{"malformed json", sqlError},
	{"do not have the same number of result columns", sqlError},
	{"order by term out of range", sqlError},
	{"wrong number of arguments", sqlError},
	{"has no name, but you supplied", sqlError},
	{"values were supplied", sqlError},
	{"because it is a view", operation},
	{"has no column", missing},
	{"unterminated string", sqlError},
	{"unknown special query", sqlError},
	{"fts5:", sqlError},
	{"requires a value for the primary key", input},
	{"includes items not in columns", input},
	{"duplicate column name", operation},
}

func (s *session) run(args ...string) (string, error) {
	p := s.program
	p.Args = args
	// An explicit capture distinguishes oversized answers from other failures
	// without matching the SDK's localized runtime message.
	capture := runner.Capture{Limit: p.OutputLimit}
	if args[0] == "analyze-tables" {
		p.DiscardStdout = true
	} else {
		p.Stdout = &capture
	}
	end, problem := wrap.Exec(s.ctx, s.call, p)
	if problem != nil {
		return "", &Failure{*problem}
	}
	if end.Exit != 0 {
		diagnostic := strings.ToLower(string(end.Stderr))
		for _, f := range failures {
			if strings.Contains(diagnostic, f.pattern) {
				s.result.Detail = lastDiagnostic(string(end.Stderr))
				return "", f.code
			}
		}
		return "", &Failure{end.Failed()}
	}
	if len(end.Stderr) > 0 {
		return "", errMalformed
	}
	if capture.Over() {
		return "", tooLarge
	}
	if !utf8.Valid(capture.Bytes()) {
		return "", errMalformed
	}
	return string(capture.Bytes()), nil
}

func queryRows[T any](s *session, db, sql string, params ...string) ([]T, error) {
	text, err := s.run(append([]string{"query", db, sql}, params...)...)
	if err != nil {
		return nil, err
	}
	var rows []T
	if json.Unmarshal([]byte(text), &rows) != nil || rows == nil {
		return nil, errMalformed
	}
	return rows, nil
}

func (s *session) integrity(path string) error {
	checks, err := queryRows[map[string]string](s, path, "pragma integrity_check")
	if err != nil {
		return err
	}
	if len(checks) != 1 || checks[0]["integrity_check"] != "ok" {
		return database
	}
	return nil
}

func (s *session) check() error {
	if _, problem := wrap.Check(s.ctx, s.call, s.program); problem != nil {
		return &Failure{*problem}
	}
	return nil
}

func lastDiagnostic(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "Error:") || strings.HasPrefix(line, "sqlite3.") {
			return line
		}
	}
	return lines[len(lines)-1]
}
