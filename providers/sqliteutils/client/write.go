package client

import (
	"encoding/json"
	"errors"
)

func (s *session) write(db string, args []string) error {
	a := s.call.Args
	m := s.result.Metrics
	var table string
	switch s.job {
	case "insert", "upsert", "insert-files":
		table = a[1]
	}
	if table != "" {
		count, err := s.scalar(db, "select count(*) as n from "+quote(table), table)
		if err != nil && !errors.Is(err, missing) {
			return err
		}
		m["rows_before"] = count
	}
	text, err := s.run(args...)
	if err != nil {
		return err
	}
	if s.job == "execute" {
		var affected []struct {
			Rows *int64 `json:"rows_affected"`
		}
		if json.Unmarshal([]byte(text), &affected) != nil || len(affected) != 1 || affected[0].Rows == nil {
			return errMalformed
		}
		m["rows_affected"] = *affected[0].Rows
	}
	if table != "" {
		count, err := s.scalar(db, "select count(*) as n from "+quote(table), table)
		if err != nil {
			return err
		}
		m["rows_after"] = count
	}
	switch s.job {
	case "insert", "upsert":
		if s.call.Flags["pk"] == "" && s.call.Flags["alter"] != "true" && len(s.call.Lists["not-null"]) == 0 {
			return nil
		}
		return s.structure(db, a[1])
	case "transform", "create-table", "create-index", "add-column":
		return s.structure(db, a[1])
	}
	return nil
}

func (s *session) scalar(db, sql, table string) (int64, error) {
	result, err := queryRows[struct{ N *int64 }](s, db, sql, "-p", "tbl", table)
	if err != nil {
		return 0, err
	}
	if len(result) != 1 || result[0].N == nil {
		return 0, errMalformed
	}
	return *result[0].N, nil
}

type Column struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	PrimaryKey bool   `json:"primary_key"`
	Required   bool   `json:"required"`
}

func (s *session) structure(db, table string) error {
	m := s.result.Metrics
	if s.job == "create-index" {
		if s.call.Flags["unique"] != "true" {
			return nil
		}
		n, err := s.scalar(db, `select count(*) as n from pragma_index_list(:tbl) where "unique"=1`, table)
		m["unique_indexes"] = n
		return err
	}
	rows, err := queryRows[struct {
		Name         string
		Type         *string
		PK, Required *int
	}](s, db, `select name,type,pk,"notnull" as required from pragma_table_info(:tbl) order by cid`, "-p", "tbl", table)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errMalformed
	}
	var keys, required int64
	var columns []Column
	for _, row := range rows {
		if row.Name == "" || row.Type == nil || row.PK == nil || row.Required == nil {
			return errMalformed
		}
		c := Column{row.Name, *row.Type, *row.PK > 0, *row.Required != 0}
		columns = append(columns, c)
		if c.PrimaryKey {
			keys++
		}
		if c.Required {
			required++
		}
	}
	if s.job == "insert" || s.job == "upsert" {
		if s.call.Flags["pk"] != "" {
			m["primary_keys"] = keys
		}
		if s.call.Flags["alter"] == "true" {
			m["columns"] = int64(len(rows))
		}
		if len(s.call.Lists["not-null"]) > 0 {
			m["required_columns"] = required
		}
		return nil
	}
	s.result.Schema = columns
	m["column_count"] = int64(len(rows))
	m["primary_keys"] = keys
	return nil
}
