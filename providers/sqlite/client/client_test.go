package client

import (
	"reflect"
	"strings"
	"testing"
)

func TestArguments(t *testing.T) {
	s := session{db: "./a.db", json: true, steps: bound("SELECT :x", []Param{{"x", "it's\n\"\\"}, {"n", "-1.5e3"}, {"z", "007"}})}
	args := s.args()
	nonce := args[5]
	want := []string{
		"-noinit", "-batch", "-bail", "-safe", "-nonce", nonce, "-readonly", "-json", "-cmd", ".timeout 5000", "./a.db",
		".nonce " + nonce, `.parameter set ":x" "'it''s\n\"\\'"`, ".nonce " + nonce, `.parameter set ":n" "-1.5e3"`,
		".nonce " + nonce, `.parameter set ":z" "'007'"`, "SELECT :x",
	}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("%q", args)
	}
	if again := s.args()[5]; again == nonce || len(nonce) < 20 {
		t.Errorf("weak nonce %q", nonce)
	}
	if got := strings.Join(session{db: "x", write: true, steps: []step{own(".tables")}}.args(), " "); got != "-noinit -batch -bail -cmd .timeout 5000 x .tables" {
		t.Error(got)
	}
}

func TestLocal(t *testing.T) {
	for path, want := range map[string]string{"-a": "./-a", "file:a?mode=ro": "./file:a?mode=ro", "|ls": "./|ls", ":memory:": "./:memory:", "/a/b": "/a/b"} {
		if got := local(path); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
}

func TestDecode(t *testing.T) {
	var last map[string]any
	n, err := decode(strings.NewReader(`[{"a":9e+999,"b":-9e+999,"c":9007199254740993,"d":null}]`), func(_ []string, row map[string]any) { last = row })
	if err != nil || n != 1 || last["a"] != "Infinity" || last["b"] != "-Infinity" || last["d"] != nil {
		t.Errorf("%d %v %v", n, last, err)
	}
	if c, ok := last["c"].(interface{ String() string }); !ok || c.String() != "9007199254740993" {
		t.Errorf("%v", last["c"])
	}
	for _, bad := range []string{`x`, `{"a":1}`, `[{"a":1,"a":2}]`, `[{"a":[1]}]`, `[{"a":1}][{"b":1}]`, `[{"a":1}`, `[1]`} {
		if _, err := decode(strings.NewReader(bad), func([]string, map[string]any) {}); err == nil {
			t.Errorf("%s passes", bad)
		}
	}
}

func TestParams(t *testing.T) {
	if got, err := Params([]string{"a=b=c", "_x="}); err != nil || !reflect.DeepEqual(got, []Param{{"a", "b=c"}, {"_x", ""}}) {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{"a", "=b", "1a=b", "a b=c", "a=\x00"} {
		if _, err := Params([]string{bad}); err == nil {
			t.Errorf("%q passes", bad)
		}
	}
}

func TestScriptLine(t *testing.T) {
	err := mapStderr("a", "Parse error near line 3 of /tmp/x/ncly-script.sql: near \"x\": syntax error\n  x\n  ^--- error here")
	if err == nil || err.Error() != `sql_invalid: line 2: near "x": syntax error` {
		t.Error(err)
	}
}

func TestOneStatement(t *testing.T) {
	for sql, want := range map[string]string{
		"SELECT 1": "SELECT 1", "SELECT 1; -- c": "SELECT 1", "; /* a; */ SELECT ';' ;;": "SELECT ';' ", "SELECT 'a'';b', \"x;\", `y;`, [z;] -- ;\n, 2;": "SELECT 'a'';b', \"x;\", `y;`, [z;] -- ;\n, 2",
		"SELECT /* ; */ 3;/* d */": "SELECT /* ; */ 3", "-- a\nSELECT 4-1/2 -- ;": "SELECT 4-1/2 -- ;", "\ufeffSELECT 5": "SELECT 5", "SELECT :a, @b, $c, '$d(;)'": "SELECT :a, @b, $c, '$d(;)'",
		"": "", ";": "", "-- c": "", "/* c */ ;": "", "SELECT 1; SELECT 2": "", ".tables": "", " .tables": "", "SELECT 1 WHERE 0; SELECT 2": "", "SELECT '\x00'": "", "SELECT 1; '": "",
		"SELECT $a('); SELECT $b(')": "", "SELECT @a::b(;)": "", "SELECT:a(') WHERE 0; SELECT 2 -- '": "", "SELECT@a(') WHERE 0; SELECT 2 -- '": "", "SELECT 1 AND#a('); SELECT 2 -- '": "", "SELECT:a, (2)": "SELECT:a, (2)", "SELECT :é(\"": "",
		"SELECT $α('); SELECT $β(')": "", "SELECT $" + strings.Repeat("a", 300) + "('); SELECT 2 -- '": "", "SELECT 1, \ufeff$a(')": "", "SELECT 'x'$a(')": "",
		"WITH a$b(x) AS (SELECT 1) SELECT x FROM a$b": "WITH a$b(x) AS (SELECT 1) SELECT x FROM a$b", "SELECT é$b(1)": "SELECT é$b(1)", "SELECT max(:a,(2))": "SELECT max(:a,(2))",
		" \ufeff/* ; */\ufeff\ufeffPRAGMA a": "PRAGMA a", "\ufeff": "", "SELECT\ufeff$a(1)": "SELECT\ufeff$a(1)",
	} {
		if got, err := oneStatement(sql); got != want || (err != nil) != (want == "") {
			t.Errorf("%q: %q %v", sql, got, err)
		}
	}
	for sql, want := range map[string]bool{"pragma table_info('a;b')": true, "EXPLAIN SELECT 1": false, "PRAGMA/* ; */a": true, "pragmatic": false, "SELECT 1": false} {
		if setting.MatchString(sql) != want {
			t.Errorf("%q: %v", sql, !want)
		}
	}
}

// TestGuard feeds each script whole and byte by byte.
func TestGuard(t *testing.T) {
	for script, safe := range map[string]bool{
		"SELECT 1;\nSELECT '\n.shell x\n# y';": true, "SELECT 1 /* a\n.b */ -- it's\n;": true, "SELECT \"a\n.b\", [c\n.d], `e\n.f`": true, "SELECT 1 .5": true,
		".shell x": false, "SELECT 1;\n.dbconfig defensive off": false, "SELECT 1 -- it's\n;\n.shell x": false, "# it's\n.shell x": false, "SELECT 'a''b';\n.x": false, "SELECT 1; /* ' */\n.x": false,
		"SELECT 1 /*/ */;\n.x": false, "SELECT 1; -- a\x00'\n.x": false,
	} {
		whole, pieces := new(guard), new(guard)
		_, err := whole.Write([]byte(script))
		var err2 error
		for i := 0; i < len(script) && err2 == nil; i++ {
			_, err2 = pieces.Write([]byte{script[i]})
		}
		if (err == nil) != safe || (err2 == nil) != safe {
			t.Errorf("%q: %v %v", script, err, err2)
		}
	}
}
