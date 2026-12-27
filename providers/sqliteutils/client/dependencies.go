package client

import (
	"errors"
	"strings"
)

type (
	dependency struct{ Kind, Name, Owner, Src, Dst string }
	snapshot   map[dependency]int
)

// Compare working objects on the private copy. A foreign key is identified
// by its endpoints because SQLite can renumber it during a rebuild.
func (s *session) snapshot(db string, before bool) (snapshot, error) {
	rows, err := queryRows[dependency](s, db, `select type kind,name,tbl_name owner,null src,null dst from sqlite_master
 where type in ('index','trigger','view')
 union all select t.type,t.name,t.name,m.sql,null from pragma_table_list t join sqlite_master m on m.name=t.name and m.type='table' where t.schema='main' and t.type='virtual'
 union all select case when p.name is null then 'orphan' else 'key' end,t.name,coalesce(p.name,f."table"),f."from",f."to"
 from pragma_table_list t join pragma_foreign_key_list(t.name) f
 left join sqlite_master p on p.name=f."table" collate nocase and p.type='table'
 where t.schema='main' and t.type='table' order by kind,name`)
	if err != nil {
		return nil, err
	}
	state := snapshot{}
	checked := map[string]bool{}

	for _, obj := range rows {
		if obj.Name == "" || obj.Kind == "" {
			return nil, errMalformed
		}
		name := obj.Name
		if before && s.expectedChange(&obj) {
			continue
		}
		switch obj.Kind {
		case "view", "virtual":
			// LIMIT 0 alone never asks FTS to prepare the external content lookup.
			condition := " limit 0"
			if obj.Kind == "virtual" {
				condition = " where rowid=null"
				obj.Src = externalFTS(obj.Src)
			}
			_, err = s.run("query", db, "select * from "+quote(name)+condition)
			if errors.Is(err, missing) || errors.Is(err, sqlError) {
				continue
			}
			if err != nil {
				return nil, err
			}
		case "key", "orphan":
			if !checked[name] {
				checked[name] = true
				bad, err := queryRows[dependency](s, db, `select 'violations' kind,"table" name,parent owner,quote(rowid) src from pragma_foreign_key_check(:tbl)`, "-p", "tbl", name)
				if errors.Is(err, sqlError) {
					// A mismatched schema cannot enumerate its offending rows.
					bad = []dependency{{Kind: "violations", Name: name, Src: "mismatch"}}
				} else if err != nil {
					return nil, err
				}
				for _, v := range bad {
					if before {
						s.expectedChange(&v)
					}
					state[v]++
				}
			}
		}
		if obj.Kind != "orphan" {
			state[obj]++
		}
	}
	return state, nil
}

func (s *session) expectedChange(o *dependency) bool {
	a := s.call.Args
	switch s.job {
	case "drop-table":
		return (o.Kind == "index" || o.Kind == "trigger") && o.Owner == a[1] || o.Kind == "key" && o.Name == a[1]
	case "drop-view":
		return o.Kind == "view" && o.Name == a[1]
	case "drop-index":
		return o.Kind == "index" && o.Name == a[2]
	case "disable-fts":
		return o.Kind == "virtual" && o.Name == a[1]+"_fts"
	case "rename-table":
		if o.Owner == a[1] {
			o.Owner = a[2]
			if o.Kind == "index" {
				o.Name = strings.Replace(o.Name, "sqlite_autoindex_"+a[1]+"_", "sqlite_autoindex_"+a[2]+"_", 1)
			}
		}
		if (o.Kind == "key" || o.Kind == "violations") && o.Name == a[1] {
			o.Name = a[2]
		}
	case "transform":
		if from, to, ok := strings.Cut(s.call.Flags["rename"], ":"); ok && o.Kind == "key" {
			if o.Name == a[1] && o.Src == from {
				o.Src = to
			}
			if o.Owner == a[1] && o.Dst == from {
				o.Dst = to
			}
		}
	}
	return false
}

func (s *session) preserved(db string, before snapshot) error {
	after, err := s.snapshot(db, false)
	if err != nil {
		return err
	}
	for o, n := range before {
		if o.Kind != "violations" && after[o] < n {
			s.result.Detail = o.Name
			return operation
		}
	}
	for o := range before {
		if o.Kind == "virtual" && o.Src != "" {
			if err := s.refreshSearch(db, o); err != nil {
				return err
			}
		}
	}
	for o, n := range after {
		if o.Kind == "violations" && before[o] < n {
			s.result.Detail = o.Name
			return operation
		}
	}
	return nil
}

// A contentless index has no source from which SQLite could rebuild it.
func externalFTS(sql string) string {
	head := wordsAt(sql, 0, false)
	if len(head) < 2 || !strings.EqualFold(head[len(head)-2], "using") {
		return ""
	}
	module := strings.ToLower(strings.Trim(head[len(head)-1], "'\"`[]"))
	if module != "fts5" && module != "fts4" {
		return ""
	}
	args := wordsAt(sql, 1, false)
	for i := 0; i+2 < len(args); i++ {
		if i > 0 && args[i-1] != "," {
			continue
		}
		if strings.EqualFold(strings.Trim(args[i], "'\"`[]"), "content") && args[i+1] == "=" {
			switch args[i+2] {
			case "''", `""`, "[]", "``":
				return ""
			default:
				return module
			}
		}
	}
	return ""
}

// VACUUM can renumber implicit rowids. DML can also change indexed text
// without changing any rowid. Let SQLite apply the index's own tokenizer
// and content_rowid mapping, then check its postings against the content.
func (s *session) refreshSearch(db string, o dependency) error {
	name := quote(o.Name)
	prefix := "insert into " + name + "(" + name
	check := ") values('integrity-check')"
	if o.Src == "fts5" {
		check = ",rank) values('integrity-check',1)"
	}
	for _, suffix := range []string{") values('rebuild')", check} {
		if _, err := s.run("query", db, prefix+suffix); err != nil {
			s.result.Detail = o.Name
			return operation
		}
	}
	s.result.Metrics["search_indexes_rebuilt"]++
	return nil
}
