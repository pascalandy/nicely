package client

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Schema is the SQL text of the schema.
type Schema struct {
	SQL        string `json:"sql"`
	Bytes      int    `json:"bytes"`
	Indent     bool   `json:"indent"`
	Statistics bool   `json:"statistics"`
}

// SchemaRequest selects the part and the form of the schema.
type SchemaRequest struct {
	Like               string
	Indent, Statistics bool
}

// Table is one table or view.
type Table struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Columns int    `json:"columns"`
}

// Tables lists the tables and views.
type Tables struct {
	Tables []Table `json:"tables"`
	Count  int     `json:"count"`
}

// Index is one index of the schema.
type Index struct {
	Name  string `json:"name"`
	Table string `json:"table"`
	SQL   string `json:"sql"`
}

// Indexes lists the indexes.
type Indexes struct {
	Indexes []Index `json:"indexes"`
	Count   int     `json:"count"`
}

// Schema gives the CREATE statements, and the statistics of ANALYZE on request.
func (c Client) Schema(ctx context.Context, call provider.Call, db string, r SchemaRequest) (Schema, error) {
	if err := checkFile(db); err != nil {
		return Schema{}, err
	}
	if strings.HasPrefix(r.Like, "-") {
		return Schema{}, invalid("name", "a pattern cannot start with a hyphen")
	}
	name, args := ".schema", []string{}
	if r.Statistics {
		name = ".fullschema"
	}
	if r.Indent {
		args = append(args, "--indent")
	}
	if r.Like != "" {
		args = append(args, r.Like)
	}
	// Without this mode, .fullschema writes the samples of ANALYZE as raw bytes.
	steps := []step{own(".mode --blob-quote sql --limits off"), dot(name, args...)}
	out, err := c.run(ctx, call, session{db: local(db), input: db, steps: steps})
	if err != nil {
		return Schema{}, ownFailure(err)
	}
	if out == "" && r.Like != "" {
		return Schema{}, fail(CodeNotFound, "not_found", r.Like)
	}
	return Schema{out, len(out), r.Indent, r.Statistics}, nil
}

// objects reads rows of a statement of this package into a slice.
func (c Client) objects(ctx context.Context, call provider.Call, file, input, sql string, into any) error {
	out, err := c.run(ctx, call, session{db: file, input: input, json: true, steps: []step{own(sql)}})
	if err != nil || out == "" {
		return ownFailure(err)
	}
	if err := json.Unmarshal([]byte(out), into); err != nil {
		return errors.Join(errShape, err)
	}
	return nil
}

// Tables lists what .tables shows, with the columns of each table. The columns of .tables text cannot hold a name with spaces.
func (c Client) Tables(ctx context.Context, call provider.Call, db string) (Tables, error) {
	res := Tables{Tables: []Table{}}
	if err := checkFile(db); err != nil {
		return res, err
	}
	err := c.objects(ctx, call, local(db), db, `SELECT name, type, ncol AS columns FROM pragma_table_list
		WHERE schema = 'main' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name`, &res.Tables)
	res.Count = len(res.Tables)
	return res, err
}

// Indexes lists what .indexes shows, with the table and the SQL of each index.
func (c Client) Indexes(ctx context.Context, call provider.Call, db string) (Indexes, error) {
	res := Indexes{Indexes: []Index{}}
	if err := checkFile(db); err != nil {
		return res, err
	}
	err := c.objects(ctx, call, local(db), db, `SELECT name, tbl_name AS "table", sql FROM sqlite_schema
		WHERE type = 'index' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name`, &res.Indexes)
	res.Count = len(res.Indexes)
	return res, err
}
