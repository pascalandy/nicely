package client

import (
	"context"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// PlanStep is one line of a query plan.
type PlanStep struct {
	Depth  int    `json:"depth"`
	Detail string `json:"detail"`
}

// Plan is the query plan of one statement.
type Plan struct {
	Steps []PlanStep `json:"steps"`
	Count int        `json:"step_count"`
}

// Advice holds the indexes that SQLite suggests for one statement, and the plan with them.
type Advice struct {
	Indexes []string `json:"indexes"`
	Count   int      `json:"index_count"`
	Plan    []string `json:"plan"`
}

var planLine = regexp.MustCompile("^((?:[|] {2}| {3})*)(?:[|]--|`--)(.+)$")

// Explain reads the tree that sqlite3 draws for EXPLAIN QUERY PLAN.
func (c Client) Explain(ctx context.Context, call provider.Call, db, sql string) (Plan, error) {
	sql, err := oneStatement(sql)
	if err != nil {
		return Plan{}, err
	}
	if err := checkFile(db); err != nil {
		return Plan{}, err
	}
	out, err := c.run(ctx, call, session{db: local(db), input: db, steps: []step{user("EXPLAIN QUERY PLAN " + sql)}})
	if err != nil {
		return Plan{}, err
	}
	res := Plan{Steps: []PlanStep{}}
	if out == "" {
		return res, nil
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if lines[0] != "QUERY PLAN" {
		return Plan{}, errShape
	}
	for _, line := range lines[1:] {
		m := planLine.FindStringSubmatch(line)
		if m == nil {
			return Plan{}, invalid("sql", "the text holds more than one statement")
		}
		res.Steps = append(res.Steps, PlanStep{len(m[1]) / 3, m[2]})
	}
	res.Count = len(res.Steps)
	return res, nil
}

// Advise asks .expert for indexes. It works on the schema, and changes nothing.
func (c Client) Advise(ctx context.Context, call provider.Call, db, sql string) (Advice, error) {
	sql, err := oneStatement(sql)
	if err != nil {
		return Advice{}, err
	}
	if err := checkFile(db); err != nil {
		return Advice{}, err
	}
	out, err := c.run(ctx, call, session{db: local(db), input: db, steps: []step{own(".expert"), user(sql)}})
	if err != nil {
		return Advice{}, err
	}
	parts := strings.Split(strings.TrimRight(out, "\n"), "\n\n")
	if len(parts) > 2 {
		return Advice{}, invalid("sql", "the text holds more than one statement")
	}
	if len(parts) != 2 || parts[1] == "" {
		return Advice{}, errShape
	}
	res := Advice{Indexes: []string{}, Plan: strings.Split(parts[1], "\n")}
	if parts[0] != "(no new indexes)" {
		for _, line := range strings.Split(parts[0], "\n") {
			if !strings.HasPrefix(line, "CREATE INDEX ") {
				return Advice{}, errShape
			}
			res.Indexes = append(res.Indexes, line)
		}
	}
	res.Count = len(res.Indexes)
	return res, nil
}
