package client

import (
	"testing"
)

// TestScan accepts each legal end and fill byte, and refuses a cut photo.
func TestScan(t *testing.T) {
	const top = "\xff\xd8\xff\xdb\x00\x04qt\xff\xc0\x00\x04sf"
	const coded = "\xff\xda\x00\x02ab"
	for name, tc := range map[string]struct {
		photo string
		good  bool
	}{
		"plain":                 {top + coded + "\xff\xd9", true},
		"one byte after":        {top + coded + "\xff\xd9x", true},
		"text after":            {top + coded + "\xff\xd9 trailer", true},
		"fill before the end":   {top + coded + "\xff\xff\xff\xd9", true},
		"fill before a restart": {top + coded + "\xff\xff\xd0cd\xff\xd9", true},
		"fill before a segment": {top + "\xff" + coded + "\xff\xd9", true},
		"coded 255":             {top + coded + "\xff\x00\xff\xd9", true},
		"two scans":             {top + coded + "\xff\xc4\x00\x03h" + coded + "\xff\xd9", true},
		"no end":                {top + coded, false},
		"half an end":           {top + coded + "\xff", false},
		"cut second scan":       {top + coded + "\xff\xda\x00", false},
		"no scan":               {top + "\xff\xd9", false},
		"text for a segment":    {top + "zz" + coded + "\xff\xd9", false},
	} {
		if _, err := scan([]byte(tc.photo)); (err == nil) != tc.good {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
