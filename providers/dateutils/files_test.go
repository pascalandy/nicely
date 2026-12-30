package dateutils

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/dateutils/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestAddList(t *testing.T) {
	path := write(t, "2026-01-31\r\nsoon\n2026-02-28\n")
	fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-28; echo 2026-03-28`)
	data := answer(t, run(t, "add-list", []string{path, "1mo"}, map[string]string{"skip-invalid": "true"}))
	items := data["items"].([]fields)
	if data["count"] != 2 || data["skipped_count"] != 1 || len(items) != 3 ||
		items[0]["result"] != "2026-02-28" || items[0]["input"] != "2026-01-31" || items[1]["skipped"] != true || items[1]["result"] != "" || items[2]["line"] != 3 || items[2]["result"] != "2026-03-28" {
		t.Fatalf("%+v", data)
	}
	fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 1772236800; echo 1774656000`)
	formatted := answer(t, run(t, "add-list", []string{path, "1mo"}, map[string]string{"skip-invalid": "true", "format": "%s"}))
	if formatted["last_number"] != 1774656000.0 {
		t.Fatalf("%+v", formatted)
	}
	if v := registry(t).Decide(run(t, "add-list", []string{path, "1mo"}, nil)); v != (contract.Verdict{Lead: client.CodeInvalidDate, Exit: contract.ExitUsage}) {
		t.Fatalf("%+v", v)
	}
}

// TestZonesRunAlone proves that no value shares a run with another one when the call has a zone.
func TestZonesRunAlone(t *testing.T) {
	path := write(t, "2026-01-31T10:00\n2026-02-28T10:00\n")
	seen := fake(t, "0.4.11", `[ -n "$probe" ] && { while IFS= read -r line; do echo "$line:00"; done; exit 0; }; echo 2026-02-01T10:00:00`)
	answer(t, run(t, "add-list", []string{path, "1d"}, map[string]string{"zone": "Asia/Bahrain"}))
	got, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	want := "--empty-mode -- +0d\n--zone=Asia/Bahrain -- 2026-01-31T10:00 +1d\n--zone=Asia/Bahrain -- 2026-02-28T10:00 +1d\n"
	if string(got) != want {
		t.Fatalf("got %q", got)
	}
}

func TestAddDurations(t *testing.T) {
	path := write(t, "1d\n1mo -2d\n")
	fake(t, "0.4.11", `[ -n "$probe" ] && { echo_lines; exit 0; }; echo 2026-02-01; echo 2026-02-26`)
	data := answer(t, run(t, "add-durations", []string{"2026-01-31", path}, nil))
	items := data["items"].([]fields)
	if data["count"] != 2 || items[0]["result"] != "2026-02-01" || items[1]["result"] != "2026-02-26" || items[1]["input"] != "1mo -2d" {
		t.Fatalf("%+v", data)
	}
}
