package client

import (
	"reflect"
	"strings"
	"testing"
)

func TestCountPages(t *testing.T) {
	d := Document{Pages: 5}
	for selection, want := range map[string]int{"": 5, "1": 1, "2-N": 4, "N": 1, "4-2": 3, "1,3-5": 4} {
		if got, err := countPages(selection, d); err != nil || got != want {
			t.Errorf("%q = %d, %v, want %d", selection, got, err, want)
		}
	}
	for _, selection := range []string{"0", "6", "1-6", "a", "1,", "1--2", "-1", "1 2"} {
		if _, err := countPages(selection, d); err == nil {
			t.Errorf("%q was accepted", selection)
		}
	}
}

func TestRisingPages(t *testing.T) {
	for selection, want := range map[string]string{"": "", "3": "3", "4-2,1": "2-4,1", "N-2": "2-N", "2-N": "2-N", "N-N": "N-N", "10-9": "9-10"} {
		if got := risingPages(selection); got != want {
			t.Errorf("%q = %q, want %q", selection, got, want)
		}
	}
}

func TestFileArg(t *testing.T) {
	for path, want := range map[string]string{"a.pdf": "a.pdf", "-a.pdf": "./-a.pdf", "1-2": "./1-2", "N": "./N", "../x/a": "../x/a"} {
		if got := fileArg(path); got != want {
			t.Errorf("%q = %q, want %q", path, got, want)
		}
	}
}

func TestParseSignatures(t *testing.T) {
	head := "Verifying signature 7:\n\tDistinguished name: cn=A\n"
	for text, want := range map[string]Signature{
		"Verifying signature 7:\n\tSignature is not signed.\n":                        {Object: 7},
		head + "\tThe document is unchanged since signing.\n":                         {Object: 7, Signed: true, Intact: true, Unchanged: true, Trusted: true, Signer: "cn=A"},
		head + "\tCertificate error: x\n\tThe document is unchanged since signing.\n": {Object: 7, Signed: true, Intact: true, Unchanged: true, Signer: "cn=A"},
		head + "\tThe signature is valid but there have been edits since signing.\n":  {Object: 7, Signed: true, Intact: true, Trusted: true, Signer: "cn=A"},
		head + "\tDigest error: x\n\tThe document is unchanged since signing.\n":      {Object: 7, Signed: true, Signer: "cn=A"},
		"Verifying signature 7:\n\tSignature information missing.\n":                  {Object: 7, Signed: true},
		head + "\tA line of a later version.\n":                                       {Object: 7, Signed: true, Signer: "cn=A"},
	} {
		got, err := parseSignatures(text)
		if err != nil || len(got) != 1 {
			t.Fatalf("%q = %+v, %v", text, got, err)
		}
		got[0].Detail = ""
		if got[0] != want {
			t.Errorf("%q = %+v, want %+v", text, got[0], want)
		}
	}
}

func TestParseResources(t *testing.T) {
	text := "a.pdf:\n\nMediaboxes (1):\n\t1\t(6 0 R):\t[ 0 0 9 9 ]\n\nFonts (1):\n\t1\t(6 0 R):\tType1 'A (B)' (3 0 R)\n\n"
	want := []Resource{{"font", 1, 3, "Type1 'A (B)'"}}
	if got, err := parseResources(text); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("resources = %+v, %v", got, err)
	}
	if got, err := parseResources("a.pdf:\n\nPDF-1.4\n\nPages: 1\n\nRetrieving info from pages 1-1...\n"); err != nil || len(got) != 0 {
		t.Fatalf("a page without resources = %+v, %v", got, err)
	}
	if _, err := parseResources(strings.TrimSuffix(text, "\t1\t(6 0 R):\tType1 'A (B)' (3 0 R)\n\n")); err == nil {
		t.Fatal("a missing row was accepted")
	}
}

func TestVerifiersRefuseTruncation(t *testing.T) {
	pages := 1
	header := make([]byte, 1796)
	header[379], header[391], header[395] = 2, 24, 6
	pwg := "RaS2" + string(header) + "\x01\x01abc"
	for name, tc := range map[string]struct {
		check func([]byte) error
		data  string
	}{
		"pam":  {verifyNetpbm, "P7\nWIDTH 1\nHEIGHT 2\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n12345678"},
		"pbm":  {verifyNetpbm, "P4\n9 2\n1234"},
		"pgm":  {verifyNetpbm, "P5\n2 2\n255\n1234"},
		"ppm":  {verifyNetpbm, "P6\n1 1\n255\n123"},
		"xml":  {verifyXML, "<a><b/></a>"},
		"json": {verifyJSON, `{"pages":[{}]}`},
		"html": {textCheck("html"), "<!DOCTYPE html>x</html>"},
		"pwg":  {verifyPWG(&pages), pwg},
		"pdf":  {rewrittenPDF, "%PDF-1.7 %%EOF"},
	} {
		if err := tc.check([]byte(tc.data)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if tc.check([]byte(tc.data[:len(tc.data)-1])) == nil {
			t.Errorf("%s: a truncated file was accepted", name)
		}
	}
}
