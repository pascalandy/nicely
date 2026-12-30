package todoman

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestTaskDecode(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "todoman")
	if err != nil {
		t.Fatal(err)
	}
	badRows := []struct {
		name string
		row  string
	}{
		{"missing-summary", `{"id":1,"list":"A","location":"","completed":false,"recurring":false,"priority":0}`},
		{"null-summary", `{"id":1,"list":"A","summary":null,"location":"","completed":false,"recurring":false,"priority":0}`},
		{"non-string-summary", `{"id":1,"list":"A","summary":123,"location":"","completed":false,"recurring":false,"priority":0}`},
		{"missing-location", `{"id":1,"list":"A","summary":"Tea","completed":false,"recurring":false,"priority":0}`},
		{"null-location", `{"id":1,"list":"A","summary":"Tea","location":null,"completed":false,"recurring":false,"priority":0}`},
		{"non-string-location", `{"id":1,"list":"A","summary":"Tea","location":42,"completed":false,"recurring":false,"priority":0}`},
	}

	for _, tc := range badRows {
		t.Run("list/"+tc.name, func(t *testing.T) {
			script := `case "$6" in
 list) echo '[` + tc.row + `]' ;;
 path) echo "${2%/*}/lists/A/a.ics" ;;
 *) exit 1 ;;
esac`
			c := fixture(t, script, "")
			outDir := c.Args[1]
			c.Path = "todoman list"
			c.Args = c.Args[:1]
			out := handle(t.Context(), c, "list")
			if v := m.Registry().Decide(out); v.Lead != contract.Runtime || v.Exit != 1 {
				t.Fatalf("got %+v", v)
			}
			if _, err := os.Stat(outDir); !os.IsNotExist(err) {
				t.Fatalf("unexpected output: %v", err)
			}
		})
	}

	t.Run("list/empty-strings", func(t *testing.T) {
		script := `case "$6" in
 list) echo '[{"id":1,"list":"A","summary":"","location":"","completed":false,"recurring":false,"priority":0}]' ;;
 path) echo "${2%/*}/lists/A/a.ics" ;;
 *) exit 1 ;;
esac`
		c := fixture(t, script, "")
		c.Path = "todoman list"
		c.Args = c.Args[:1]
		out := handle(t.Context(), c, "list")
		if len(out.Errors) != 0 {
			t.Fatalf("unexpected error: %+v", out)
		}
		data, ok := out.Data.(fields)
		if !ok {
			t.Fatalf("data = %#v", out.Data)
		}
		entries, ok := data["entries"].([]string)
		if !ok || !slices.Equal(entries, []string{"A/a.ics\t"}) {
			t.Fatalf("entries = %#v", data["entries"])
		}
	})

	for _, tc := range badRows {
		t.Run("show/"+tc.name, func(t *testing.T) {
			script := `case "$6" in
 list) echo '[{"id":1,"list":"A","summary":"Tea","location":"","completed":false,"recurring":false,"priority":0}]' ;;
 path) echo "${2%/*}/lists/A/a.ics" ;;
 show) echo '` + tc.row + `' ;;
 *) exit 1 ;;
esac`
			c := fixture(t, script, "")
			outDir := c.Args[1]
			c.Path = "todoman show"
			c.Args = []string{c.Args[0], "A/a.ics"}
			out := handle(t.Context(), c, "show")
			if v := m.Registry().Decide(out); v.Lead != contract.Runtime || v.Exit != 1 {
				t.Fatalf("got %+v", v)
			}
			if _, err := os.Stat(outDir); !os.IsNotExist(err) {
				t.Fatalf("unexpected output: %v", err)
			}
		})
	}

	for _, tc := range badRows {
		t.Run("done-post-list/"+tc.name, func(t *testing.T) {
			postRow := strings.Replace(tc.row, `"completed":false`, `"completed":true`, 1)
			script := `file=${2%/*}/lists/A/a.ics
case "$6" in
 list)
  case "$(found=0; while IFS= read -r l; do [ "$l" = "STATUS:COMPLETED" ] && found=1; done < "$file"; echo "$found")" in
   1) echo '[` + postRow + `]' ;;
   *) echo '[{"id":1,"list":"A","summary":"Tea","location":"","completed":false,"recurring":false,"priority":0}]' ;;
  esac ;;
 path) echo "$file" ;;
 done) printf 'BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTODO\nUID:a\nSUMMARY:Tea\nSTATUS:COMPLETED\nEND:VTODO\nEND:VCALENDAR\n' > "$file" ;;
 *) exit 1 ;;
esac`
			c := fixture(t, script, "")
			out := handle(t.Context(), c, "done")
			if v := m.Registry().Decide(out); v.Lead != contract.Runtime || v.Exit != 1 {
				t.Fatalf("got %+v", v)
			}
			if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
				t.Fatalf("unexpected output: %v", err)
			}
		})
	}
}
