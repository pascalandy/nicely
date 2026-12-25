package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Changeset describes the file that holds the changes of a script.
type Changeset struct {
	Written
	Patchset bool `json:"patchset"`
}

// unkeyed selects the tables without a primary key, whose changes a session never records.
const unkeyed = `SELECT t.name FROM pragma_table_list AS t WHERE t.schema = 'main' AND t.type = 'table'
	AND t.name NOT LIKE 'sqlite\_%' ESCAPE '\' AND NOT EXISTS (SELECT 1 FROM pragma_table_info(t.name) WHERE pk > 0) ORDER BY t.name`

// Changeset runs a script on a private copy, and saves the changes that the session extension recorded.
func (c Client) Changeset(ctx context.Context, call provider.Call, db string, s Script, patchset bool, t Target) (Changeset, error) {
	res := Changeset{Patchset: patchset}
	if err := checkFile(db); err != nil {
		return res, err
	}
	if err := s.check(); err != nil {
		return res, err
	}
	var err error
	inputs := []string{db}
	if s.File != "" {
		inputs = append(inputs, s.File)
	}
	res.Written, err = c.publish(t, inputs, func(dir, file string) error {
		copied := filepath.Join(dir, "copy.db")
		if err := c.snapshot(ctx, call, db, copied); err != nil {
			return ownFailure(err)
		}
		before, err := c.unrecorded(ctx, call, copied, db)
		if err != nil {
			return err
		}
		script, err := s.save(dir)
		if err != nil {
			return err
		}
		kind, first := "changeset", "T"
		if patchset {
			kind, first = "patchset", "P"
		}
		steps := []step{own(".session open main ncly"), own(".session ncly attach *")}
		steps = append(steps, readScript(script)...)
		steps = append(steps, dot(".session ncly "+kind, file))
		if _, err := c.run(ctx, call, session{db: copied, input: db, write: true, steps: valued(steps, "0")}); err != nil {
			return err
		}
		if after, err := c.unrecorded(ctx, call, copied, db); err != nil {
			return err
		} else if after != before {
			return fail(CodeSQLInvalid, "changeset_partial", db)
		}
		data, err := os.ReadFile(file)
		if err == nil && len(data) > 0 && !strings.HasPrefix(string(data[:1]), first) {
			err = errShape
		}
		return err
	})
	return res, err
}

// unrecorded identifies what a changeset leaves out: the schema, and the tables without a primary key.
func (c Client) unrecorded(ctx context.Context, call provider.Call, file, input string) (string, error) {
	var schema []struct{ Name, SQL string }
	if err := c.objects(ctx, call, file, input, "SELECT name, coalesce(sql, '') AS sql FROM sqlite_schema ORDER BY name", &schema); err != nil {
		return "", err
	}
	var tables []struct{ Name string }
	if err := c.objects(ctx, call, file, input, unkeyed, &tables); err != nil {
		return "", err
	}
	state := fmt.Sprint(schema)
	for _, table := range tables {
		sum, err := c.hash(ctx, call, file, input, table.Name, 256, false)
		if err != nil {
			return "", err
		}
		state += " " + sum
	}
	return state, nil
}
