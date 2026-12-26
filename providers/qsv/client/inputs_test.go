package client

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenQuote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in")
	for text, want := range map[string]bool{
		"a,b\n1,\"x\ny\"\n": false, "a,b\n1,\"x": true, "a,b\n1,\"x\"\"": true, "a,b\n1,\"x\"\"\"": false,
		"a\n5\" pipe": false, "\xef\xbb\xbf\"a": true, "": false, "a\n\"": true, "a\r\n\"x\"\r\n": false,
	} {
		put(t, path, text)
		if got, err := openQuote(path, ','); err != nil || got != want {
			t.Errorf("%q: got %v, %v", text, got, err)
		}
	}
	put(t, path, "a;b\n1;\"x")
	if got, _ := openQuote(path, ';'); !got {
		t.Error("the separator of the file does not count")
	}
}

func TestRepeatedKey(t *testing.T) {
	const text = "id,name,n\n1,al,10\n4,al,40\n"
	for key, want := range map[string]string{"": "", "0": "", "id": "", "name": `"al"`, "1": `"al"`, "name,n": ""} {
		var columns []int
		if got, err := repeatedKey(strings.NewReader(text), key, &columns); err != nil || got != want {
			t.Errorf("%q: got %q, %v", key, got, err)
		}
	}
	for _, key := range []string{"zork", "id,zork", "3", "0,3", "-1", "id,1", "+1", "0,"} {
		var columns []int
		var request *InvalidRequestError
		if _, err := repeatedKey(strings.NewReader(text), key, &columns); !errors.As(err, &request) {
			t.Errorf("%q: got %v", key, err)
		}
	}
	columns := []int{1}
	if _, err := repeatedKey(strings.NewReader("id\n1\n"), "name", &columns); err == nil {
		t.Error("the second file lacks the column")
	}
	if got, _ := repeatedKey(strings.NewReader("id,other\n1,x\n2,x\n"), "name", &columns); got != `"x"` {
		t.Errorf("second file: got %q", got)
	}
}
