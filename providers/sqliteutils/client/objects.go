package client

import (
	"encoding/json"
	"strings"
)

// SQLite NOCASE folds ASCII letters only.
func fold(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, name)
}

func canonical(names []string, want string) string {
	want = fold(want)
	for _, name := range names {
		if fold(name) == want {
			return name
		}
	}
	return ""
}

type objectInfo struct {
	name, kind, owner string
	columns           []string
}

func (s *session) objects(db string, names []string) (map[string]objectInfo, error) {
	data, _ := json.Marshal(names)
	rows, err := queryRows[struct{ Name, Type, Owner, Col string }](s, db, `select m.name,m.type,m.tbl_name as owner,p.name as col
 from sqlite_master m left join pragma_table_info(m.name) p on m.type in ('table','view')
 where m.type in ('table','view','index') and m.name collate nocase in
 (select value from json_each(:names)) order by p.cid`, "-p", "names", string(data))
	if err != nil {
		return nil, err
	}
	objects := map[string]objectInfo{}
	for _, r := range rows {
		if r.Name == "" || r.Type == "" {
			return nil, errMalformed
		}
		key := fold(r.Name)
		o := objects[key]
		o.name, o.kind, o.owner = r.Name, r.Type, r.Owner
		if r.Col != "" {
			o.columns = append(o.columns, r.Col)
		}
		objects[key] = o
	}
	return objects, nil
}

func validType(value string, aliases bool) bool {
	switch strings.ToLower(value) {
	case "integer", "text", "float", "real", "blob", "any":
		return true
	case "int", "str", "bytes":
		return aliases
	}
	return false
}

func (s *session) checkObjects(db string) error {
	a, f := s.call.Args, s.call.Flags
	var positions []int
	var names []string
	switch s.job {
	case "add-foreign-key", "add-foreign-keys":
		for i := 1; i < len(a); i += 2 {
			positions = append(positions, i)
		}
	case "enable-counts":
		for i := 1; i < len(a); i++ {
			positions = append(positions, i)
		}
	case "drop-index":
		positions = []int{1, 2}
	case "rename-table", "duplicate":
		positions = []int{1}
		names = []string{a[2]}
	case "search", "enable-fts", "disable-fts", "populate-fts", "rebuild-fts":
		positions = []int{1}
		names = []string{a[1] + "_fts"}
	case "create-view", "create-table":
		names = a[1:2]
	case "rows", "insert", "insert-files", "upsert", "analyze-tables", "drop-view", "drop-table", "create-index", "extract", "add-column", "transform":
		positions = []int{1}
	default:
		return nil
	}
	for _, i := range positions {
		names = append(names, a[i])
	}
	if len(names) == 0 {
		return nil
	}
	objects, err := s.objects(db, names)
	if err != nil {
		return err
	}
	lookup := func(name string) objectInfo { return objects[fold(name)] }
	fail := func(code Refusal, name string) error { s.result.Detail = name; return code }
	check := func(name string, cols ...string) error {
		o := lookup(name)
		if o.kind != "table" && (s.job != "rows" || o.kind != "view") {
			return fail(missing, name)
		}
		for i, c := range cols {
			cols[i] = canonical(o.columns, c)
			if cols[i] == "" {
				return fail(missing, name+"."+c)
			}
		}
		return nil
	}
	// Only existing operands are resolved. Destinations keep their spelling.
	for _, i := range positions {
		if o := lookup(a[i]); o.name != "" {
			a[i] = o.name
		}
	}
	table := a[1]
	o := lookup(table)
	switch s.job {
	case "create-view", "create-table":
		if o.kind != "" {
			return fail(operation, table)
		}
		if s.job == "create-view" {
			_, err := s.run("query", db, "explain "+a[2])
			return err
		}
		var columns []string
		for i := 2; i < len(a); i += 2 {
			if !validType(a[i+1], false) {
				return fail(input, a[i+1])
			}
			if canonical(columns, a[i]) != "" {
				return fail(input, a[i])
			}
			columns = append(columns, a[i])
		}
		if pk := f["pk"]; pk != "" {
			f["pk"] = canonical(columns, pk)
			if f["pk"] == "" {
				return fail(input, pk)
			}
		}
		return nil
	case "insert", "upsert", "insert-files":
		if o.kind != "" && o.kind != "table" {
			return fail(operation, table)
		}
		return nil
	case "drop-view":
		if o.kind != "view" {
			return fail(missing, table)
		}
		return nil
	case "add-foreign-key", "add-foreign-keys":
		for i := 1; i < len(a); i += 2 {
			if err := check(a[i], a[i+1:i+2]...); err != nil {
				return err
			}
		}
		return nil
	case "enable-counts":
		for _, name := range names {
			if err := check(name); err != nil {
				return err
			}
		}
		return nil
	}
	if err := check(table); err != nil {
		return err
	}
	switch s.job {
	case "rename-table", "duplicate":
		if lookup(a[2]).kind != "" {
			return fail(operation, a[2])
		}
	case "drop-index":
		index := lookup(a[2])
		if index.kind != "index" || fold(index.owner) != fold(table) {
			return fail(missing, table+"."+a[2])
		}
		if strings.HasPrefix(fold(index.name), "sqlite_autoindex_") {
			return fail(operation, index.name)
		}
	case "add-column":
		if !validType(a[3], true) {
			return fail(input, a[3])
		}
		if canonical(o.columns, a[2]) != "" {
			return fail(operation, a[2])
		}
	case "transform":
		for _, flag := range []string{"pk", "drop", "type", "rename"} {
			v := f[flag]
			if v == "" {
				continue
			}
			col, arg := v, ""
			if flag == "type" || flag == "rename" {
				col, arg, _ = strings.Cut(v, ":")
			}
			if (flag == "type" || flag == "rename") && arg == "" {
				return fail(input, v)
			}
			real := canonical(o.columns, col)
			if real == "" {
				return fail(missing, table+"."+col)
			}
			col = real
			f[flag] = col
			if arg != "" {
				f[flag] += ":" + arg
			}
			if flag == "type" && !validType(arg, false) {
				return fail(input, v)
			}
			if flag == "rename" {
				if col == f["pk"] {
					return fail(input, col)
				}
				if c := canonical(o.columns, arg); c != "" && c != col {
					return fail(operation, arg)
				}
			}
			if flag != "drop" && fold(col) == fold(f["drop"]) || flag == "drop" && len(o.columns) == 1 {
				return fail(input, col)
			}
		}
	case "create-index", "extract", "enable-fts":
		return check(table, a[2:]...)
	case "populate-fts":
		if err := check(table, a[2:]...); err != nil {
			return err
		}
		return check(table+"_fts", a[2:]...)
	case "disable-fts", "rebuild-fts":
		return check(table + "_fts")
	case "analyze-tables":
		s.headers = o.columns
	case "rows", "search":
		if s.job == "search" {
			if err := check(table + "_fts"); err != nil {
				return err
			}
		}
		s.headers = s.call.Lists["column"]
		if len(s.headers) > 0 {
			return check(table, s.headers...)
		}
		if s.job == "search" {
			s.headers = []string{"rowid"}
		}
		for _, c := range o.columns {
			if s.job == "search" && fold(c) == "rowid" {
				c += ":1"
			}
			s.headers = append(s.headers, c)
		}
	}
	return nil
}
