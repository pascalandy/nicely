package client

import "testing"

func TestExpressions(t *testing.T) {
	for _, s := range []string{"sin(x)", "x**2", "-cos(2 * x) / 3.5", "sqrt(abs(x))", " sin (x) ", "tan(x)+exp(x)+log(x)", "1e2*x", "x+(-1)", ".3E-2"} {
		if !valid(s, false) {
			t.Error(s)
		}
	}
	for _, s := range []string{"", "++x", "x++1", "x+-1", "1e", "x; quit", "x\nprint 1", "system('date')", "x+", "sin(", "ARG1", "x #", "x=2", "x x", "(x))", "'file'"} {
		if valid(s, false) {
			t.Error(s)
		}
	}
	if !valid("ARG1*x", true) || valid("x", true) {
		t.Fatal("argument binding")
	}
}
