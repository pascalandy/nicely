package client

import "testing"

// Selected raw pairs and compact diffs from the seeded trial in sources/pairs.txt.
func TestSavedPairs(t *testing.T) {
	for _, row := range []struct {
		pair            int
		format, a, b, d string
	}{
		{0, "csv", "id,v,note\n1,z;s,:\n2,,->\n3,,\n4,_a,@@\n5,NULL,é\n", "id,v,note\n1,z;s,:\n80,a->b,new\n2,,->\n3,,\n4,_a,@@\n5,NULL,é\n", "@@,id,v,note\n,1,z;s,:\n+++,80,a->b,new\n,2,,->\n...,...,...,...\n"},
		{1, "tsv", "id\tv\tnote\n1\tx,y\tx,y\n2\tz;s\t_a\n3\t...\t1.0\n", "id\tv\tnote\n1\tx,y\tx,y\n3\t...\t1.0\n", "@@\tid\tv\tnote\n\t1\tx,y\tx,y\n---\t2\tz;s\t_a\n\t3\t...\t1.0\n"},
		{2, "ssv", "id;v;note\n1;;---\n2;x,y;\"q\"\"q\"\n3;007;1.0\n4;é;+++\n5;_a;NULL\n", "id;v;note\n5;_a;NULL\n1;;---\n2;x,y;\"q\"\"q\"\n3;007;1.0\n4;é;+++\n", "@@;id;v;...\n:;5;_a;...\n;1;;...\n...;...;...;...\n"},
		{3, "csv", "id,v,note\n1,z;s,---\n2,1.0,_a\n3,->,\n", "id,v,note\n1,z;s,---\n2,new,_a\n3,->,\n", "@@,id,v,note\n,1,z;s,---\n-->,2,1.0-->new,_a\n,3,->,\n"},
		{4, "tsv", "id\tv\tnote\n1\t...\tNULL\n2\t+++\ta->b\n3\t@@\t---\n", "id\tv\tnote\textra\n1\t...\tNULL\t:\n2\t+++\ta->b\t007\n3\t@@\t---\té\n", "!\t\t\t\t+++\n@@\tid\tv\tnote\textra\n+\t1\t...\tNULL\t:\n+\t2\t+++\ta->b\t007\n+\t3\t@@\t---\té\n"},
		{5, "ssv", "id;v;note\n1;NULL;\"q\"\"q\"\n2;->;007\n3;_a;...\n", "id;v\n1;NULL\n2;->\n3;_a\n", "!;;;---\n@@;id;v;note\n"},
		{6, "csv", "id,v,note\n1,,+++\n2,1.0,---\n3,---,->\n", "id,v,notes\n1,,+++\n2,1.0,---\n3,---,->\n", "!,,,(note)\n@@,id,v,notes\n"},
		{7, "tsv", "id\tv\tnote\n1\t_a\t\"q\"\"q\"\n2\t_a\t->\n3\t@@\t+++\n4\t->\t:\n5\t_a\t1.0\n6\t->\tNULL\n7\t\té\n", "id\tnote\tv\n1\t\"q\"\"q\"\t_a\n2\t->\t_a\n3\t+++\t@@\n4\t:\t->\n5\t1.0\t_a\n6\tNULL\t->\n7\té\t\n", "!\t\t\t:\n@@\tid\tnote\tv\n"},
	} {
		readTable := func(s string) table {
			v, err := parse([]byte(s), delimiters[row.format])
			if err != nil {
				t.Fatal(row.pair, err)
			}
			return v
		}
		a, b, d := readTable(row.a), readTable(row.b), readTable(row.d)
		w := work{Result: &Result{Comparison: "exact"}}
		if !w.different(a, b, d) || !fits(a, d, b) {
			t.Errorf("pair %d rejected its restored table", row.pair)
		}
	}
}

func TestPatchKeepsOtherRows(t *testing.T) {
	a := table{{"id", "v"}, {"1", "a"}, {"2", "b"}}
	d := table{{"@@", "id", "v"}, {"->", "1", "a->z"}}
	if fits(a, d, table{{"id", "v"}, {"1", "z"}, {"2", "lost"}}) {
		t.Fatal("unrelated edit")
	}
}

func TestHiddenRows(t *testing.T) {
	base := table{{"id", "v"}, {"1", "a"}, {"2", "b"}, {"3", "c"}}
	sparse := table{{"!", "", "", "+++"}, {"@@", "id", "v", "note"}, {"+", "2", "b", "call back"}}
	valid := table{{"id", "v", "note"}, {"1", "a", ""}, {"2", "b", "call back"}, {"3", "c", ""}}
	if !fits(base, sparse, valid) {
		t.Fatal("empty values refused")
	}
	for _, bad := range []table{
		{{"id", "v", "note"}, {"1", "a", "NULL"}, {"2", "b", "call back"}, {"3", "c", "NULL"}},
		{{"id", "v", "note"}, {"1", "lost", ""}, {"2", "b", "call back"}, {"3", "c", ""}},
		{{"id", "v", "note"}, {"3", "c", ""}, {"2", "b", "call back"}, {"1", "a", ""}},
	} {
		if fits(base, sparse, bad) {
			t.Errorf("accepted %v", bad)
		}
	}
	if fits(base, table{{"@@", "id", "v"}, {"->", "3", "c->z"}}, table{{"id", "v"}, {"3", "z"}, {"1", "a"}, {"2", "b"}}) {
		t.Error("moved last edit")
	}
}
