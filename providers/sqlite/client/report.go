package client

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Info is the header of a database and the size of its schema.
type Info struct {
	Encoding string
	Numbers  map[string]int64
}

// Usage tells how a database spends its pages.
type Usage struct {
	Numbers map[string]int64
	Objects []Space
}

// Space is the space of one table or index.
type Space struct {
	Name    string `json:"name"`
	Pages   int64  `json:"pages"`
	Bytes   int64  `json:"bytes"`
	Payload int64  `json:"payload_bytes"`
	Unused  int64  `json:"unused_bytes"`
}

// Check is the result of the integrity checks.
type Check struct {
	Steps int  `json:"steps"`
	Valid bool `json:"valid"`
}

// MissingIndex is an index that a foreign key needs.
type MissingIndex struct {
	SQL    string `json:"sql"`
	Parent string `json:"parent"`
}

// Lint lists the missing indexes of the foreign keys.
type Lint struct {
	Missing []MissingIndex `json:"missing_indexes"`
	Count   int            `json:"count"`
}

// Hash is the SHA3 of the content, which stays the same after VACUUM.
type Hash struct {
	Hash   string `json:"hash"`
	Bits   int    `json:"bits"`
	Schema bool   `json:"schema"`
}

// infoKeys names the lines of .dbinfo that the answer keeps.
var infoKeys = map[string]string{
	"database page size": "page_size", "database page count": "page_count", "freelist page count": "freelist_pages",
	"write format": "write_format", "read format": "read_format", "schema format": "schema_format", "schema cookie": "schema_cookie",
	"user version": "user_version", "application id": "application_id", "number of tables": "tables",
	"number of indexes": "indexes", "number of triggers": "triggers", "number of views": "views", "schema size": "schema_bytes",
}

// usageKeys names the first lines of .diskused that the answer keeps.
var usageKeys = map[string]string{
	"Page size in bytes": "page_size", "Pages in the database": "page_count", "Pages that store data": "data_pages",
	"Pages on the freelist": "freelist_pages", "Pages of auto-vacuum overhead": "autovacuum_pages",
	"Size of the database in bytes": "database_bytes", "Bytes of payload": "payload_bytes",
}

var (
	infoLine  = regexp.MustCompile(`(?m)^([a-z ]+):? +(\d+)(?: \(([a-z0-9]+)\))?$`)
	usageLine = regexp.MustCompile(`(?m)^([A-Z][A-Za-z -]+)\.{2,} (\d+)(?: +[\d.]+%)?\s*$`)
	checkLine = regexp.MustCompile(`(?:^|\n)(\d+) steps, (\d+) errors\n$`)
	lintLine  = regexp.MustCompile(`^(CREATE INDEX .*;) --> (.+)$`)
	hashLine  = regexp.MustCompile(`^([0-9a-f]+)(?:[|](.*))?$`)
)

// numbers keeps the known lines of a report, and refuses a report that lacks one.
func numbers(report string, line *regexp.Regexp, keys map[string]string) (map[string]int64, error) {
	res := map[string]int64{}
	for _, m := range line.FindAllStringSubmatch(report, -1) {
		if key := keys[m[1]]; key != "" {
			n, err := strconv.ParseInt(m[2], 10, 64)
			if err != nil {
				return nil, errShape
			}
			res[key] = n
		}
	}
	if len(res) != len(keys) {
		return nil, errShape
	}
	return res, nil
}

// report runs one dot-command of this package on a database of the caller.
func (c Client) report(ctx context.Context, call provider.Call, db string, st step) (string, error) {
	if err := checkFile(db); err != nil {
		return "", err
	}
	// Some reports give no error for a file that is no database, so read the schema first.
	probe := session{db: local(db), input: db, steps: []step{own("SELECT count(*) FROM sqlite_schema")}}
	if _, err := c.run(ctx, call, probe); err != nil {
		return "", ownFailure(err)
	}
	out, err := c.run(ctx, call, session{db: local(db), input: db, steps: []step{st}})
	return out, ownFailure(err)
}

// Info reads the header of a database.
func (c Client) Info(ctx context.Context, call provider.Call, db string) (Info, error) {
	if err := filled(db); err != nil {
		return Info{}, err
	}
	out, err := c.report(ctx, call, db, own(".dbinfo"))
	if err != nil {
		return Info{}, err
	}
	res := Info{}
	for _, m := range infoLine.FindAllStringSubmatch(out, -1) {
		if m[1] == "text encoding" {
			res.Encoding = m[3]
		}
	}
	if res.Numbers, err = numbers(out, infoLine, infoKeys); err == nil && res.Encoding == "" {
		err = errShape
	}
	return res, err
}

// Usage reads the space report, and the space of each table and index.
func (c Client) Usage(ctx context.Context, call provider.Call, db string) (Usage, error) {
	if err := filled(db); err != nil {
		return Usage{}, err
	}
	out, err := c.report(ctx, call, db, own(".diskused"))
	if err != nil {
		return Usage{}, err
	}
	head, _, _ := strings.Cut(out, "\n*** ")
	res := Usage{Objects: []Space{}}
	if res.Numbers, err = numbers(head, usageLine, usageKeys); err != nil {
		return res, err
	}
	err = c.objects(ctx, call, local(db), db, `SELECT name, count(*) AS pages, sum(pgsize) AS bytes, sum(payload) AS payload_bytes,
		sum(unused) AS unused_bytes FROM dbstat GROUP BY name ORDER BY bytes DESC, name`, &res.Objects)
	return res, err
}

// Check runs the incremental check and the full check. It never answers with a damaged database.
func (c Client) Check(ctx context.Context, call provider.Call, db string) (Check, error) {
	out, err := c.report(ctx, call, db, own(".intck"))
	if err != nil {
		return Check{}, err
	}
	m := checkLine.FindStringSubmatch(out)
	if m == nil {
		return Check{}, errShape
	}
	steps, err := strconv.Atoi(m[1])
	if err != nil {
		return Check{}, errShape
	}
	first, _, _ := strings.Cut(out, "\n")
	if m[2] != "0" {
		return Check{}, fail(CodeIntegrityFailed, "integrity_failed", first)
	}
	full, err := c.run(ctx, call, session{db: local(db), input: db, steps: []step{own("PRAGMA integrity_check")}})
	if err != nil {
		return Check{}, ownFailure(err)
	}
	if first, _, _ = strings.Cut(full, "\n"); first != "ok" {
		return Check{}, fail(CodeIntegrityFailed, "integrity_failed", first)
	}
	return Check{steps, true}, nil
}

// Lint finds the foreign keys without an index.
func (c Client) Lint(ctx context.Context, call provider.Call, db string) (Lint, error) {
	res := Lint{Missing: []MissingIndex{}}
	out, err := c.report(ctx, call, db, own(".lint fkey-indexes"))
	if err != nil {
		return res, err
	}
	for line := range strings.Lines(out) {
		m := lintLine.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
		if m == nil {
			return res, errShape
		}
		res.Missing = append(res.Missing, MissingIndex{m[1], m[2]})
	}
	res.Count = len(res.Missing)
	return res, nil
}

// Hash gives the SHA3 of all tables, of all tables and the schema, or of one table.
func (c Client) Hash(ctx context.Context, call provider.Call, db, table string, bits int, schema bool) (Hash, error) {
	res := Hash{Bits: bits, Schema: schema}
	if err := checkFile(db); err != nil {
		return res, err
	}
	if strings.HasPrefix(table, "-") {
		return res, invalid("name", "a table name cannot start with a hyphen here")
	}
	if table != "" {
		if err := c.hasTable(ctx, call, local(db), db, table); err != nil {
			return res, err
		}
	} else if n, err := c.count(ctx, call, local(db), db, contentTables); err != nil {
		return res, err
	} else if n == 0 && !schema {
		return res, fail(CodeNoResult, "no_tables", db)
	}
	var err error
	res.Hash, err = c.hash(ctx, call, local(db), db, table, bits, schema)
	return res, err
}

// contentTables selects the tables that .sha3sum reads. It fails on a database without one.
const contentTables = `FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'`

// count runs SELECT count(*) with the given rest of a statement.
func (c Client) count(ctx context.Context, call provider.Call, file, input, from string) (int, error) {
	var found []struct{ N int }
	err := c.objects(ctx, call, file, input, "SELECT count(*) AS n "+from, &found)
	if err == nil && len(found) != 1 {
		err = errShape
	}
	if err != nil {
		return 0, err
	}
	return found[0].N, nil
}

func (c Client) hasTable(ctx context.Context, call provider.Call, file, input, table string) error {
	n, err := c.count(ctx, call, file, input, "FROM sqlite_schema WHERE type = 'table' AND name = "+text(table)+" COLLATE NOCASE")
	if err == nil && n == 0 {
		return fail(CodeNotFound, "not_found", table)
	}
	return err
}

// content identifies all rows of all tables. A database without tables has an empty content.
func (c Client) content(ctx context.Context, call provider.Call, file, input string) (string, error) {
	n, err := c.count(ctx, call, file, input, contentTables)
	if err != nil || n == 0 {
		return "", err
	}
	return c.hash(ctx, call, file, input, "", 256, false)
}

// hash reads the exact table from the answer, because .sha3sum takes a pattern.
func (c Client) hash(ctx context.Context, call provider.Call, file, input, table string, bits int, schema bool) (string, error) {
	args := []string{"--sha3-" + strconv.Itoa(bits)}
	if schema {
		args = append(args, "--schema")
	}
	if table != "" {
		args = append(args, table)
	}
	out, err := c.run(ctx, call, session{db: file, input: input, steps: []step{dot(".sha3sum", args...)}})
	if err != nil {
		return "", ownFailure(err)
	}
	for line := range strings.Lines(out) {
		m := hashLine.FindStringSubmatch(strings.TrimSuffix(line, "\n"))
		if m != nil && len(m[1]) == bits/4 && strings.EqualFold(m[2], table) {
			return m[1], nil
		}
	}
	return "", errShape
}

// filled refuses a file of 0 bytes. It is a valid database without a header, so there is nothing to report.
func filled(db string) error {
	if err := checkFile(db); err != nil {
		return err
	}
	info, err := os.Stat(db)
	if err == nil && info.Size() == 0 {
		return fail(CodeNoResult, "empty_database", db)
	}
	return err
}
