package client

import "testing"

func TestDecode(t *testing.T) {
	for _, tc := range []struct {
		verb, text string
		count      int
	}{
		{"convert", "3;3.3700787\n", 2},
		{"reduce", "foot = 12 inch = 0.3048 m\n", 1},
		{"compatible", "m\nft\n", 2},
		{"compatible", "No matching units found.\n", 0},
		{"file", "/usr/share/units/definitions.units\n", 1},
		{"trace", "doing 'm'\n", 1},
		{"check", "7360 units, 125 prefixes, 180 nonlinear units\n\n", 7360},
		{"list", "m                                      <primitive unit>\n", 1},
	} {
		r, ok := decode("units "+tc.verb, tc.text)
		if !ok || r.Count != tc.count {
			t.Errorf("%s: %+v", tc.verb, r)
		}
	}
	for verb, text := range map[string]string{"check": "", "list": "truncated\n", "trace": "doing 'm\n", "reduce": "invalid\n", "file": "relative\n", "compatible": "bad line\n", "convert": "NaN\n"} {
		if _, ok := decode("units "+verb, text); ok {
			t.Errorf("%s accepted %q", verb, text)
		}
	}
}
