package visidata

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func fakeReader(t *testing.T, body string) {
	t.Helper()
	fixture(t, filepath.Join(os.Getenv("PATH"), "python3"), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Python 3.14.10'; exit 0; fi\n"+body+"\n")
}

func TestMarkupComparison(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, format := range []string{"xml", "html"} {
		input := "in." + format
		fixture(t, input, "<table/>")
		fake(t, "printf 'name\\nQuartz\\n'")
		fakeReader(t, `echo '[["name"],["Amber"]]'`)
		if out := invoke(t, "sheet", input); len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
			t.Fatal(out)
		}
		fakeReader(t, `echo '[["name"],["Quartz"]]'`)
		if out := invoke(t, "sheet", input); len(out.Errors) != 0 || out.Data.(fields)["value"] != "name\nQuartz" {
			t.Fatal(out)
		}
	}
}

func TestRejectBinaryMismatch(t *testing.T) {
	t.Chdir(t.TempDir())
	fixture(t, "in.csv", "name\nQuartz\n")
	for _, format := range []string{"xlsx", "parquet", "arrow", "npy"} {
		output := "out." + format
		fake(t, `for dest do :; done; printf 'artifact' > "$dest"`)
		fakeReader(t, "exit 78")
		if out := invoke(t, "export", "in.csv", output); len(out.Errors) != 1 || out.Errors[0].Code != contract.PrereqMissing {
			t.Fatal(out)
		}
		fakeReader(t, `if [ -z "$5" ]; then echo '[]'; else echo '[["name"],["Amber"]]'; fi`)
		if out := invoke(t, "export", "in.csv", output); len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
			t.Fatal(out)
		}
		if _, err := os.Stat(output); !os.IsNotExist(err) {
			t.Fatalf("published %s", output)
		}
	}
}

func TestLocalFormatsRefuseRemoteInput(t *testing.T) {
	t.Chdir(t.TempDir())
	fake(t, "exit 1")
	for _, source := range []string{"https://example.com/data.xml", "http://example.com/data.html", "ftp://example.com/data.csv"} {
		if out := invoke(t, "sheet", source); len(out.Errors) != 1 || out.Errors[0].Code != contract.UsageInvalid {
			t.Fatal(out)
		}
	}
}
