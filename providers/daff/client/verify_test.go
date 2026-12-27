package client

import "testing"

func TestAddedColumn(t *testing.T) {
	w := work{Result: &Result{}}
	if e := w.count(table{{"!", "", "+++"}, {"@@", "id", "v"}, {"+", "1", "x"}}); e != nil || w.Changed != 1 {
		t.Fatal(e, w.Result)
	}
}

func TestCheckTables(t *testing.T) {
	a := table{{"id", "v"}, {"1", "a"}}
	b := append(a, []string{"2", "b"})
	if validMerge([]table{a, b, b}, append(b, b[1])) || !validMerge([]table{a, b, b}, b) {
		t.Fatal("duplicate merge")
	}
	if validTrim(a, a[:1]) || !validTrim(append(a, []string{"", ""}), a) {
		t.Fatal("trim")
	}
}
