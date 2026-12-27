package todoman

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRemoval(t *testing.T) {
	const script = `file=${2%/*}/lists/A/a.ics
case "$6" in
 list) if [ -f "$file" ]; then echo '[{"id":1,"list":"A","completed":true,"recurring":false,"priority":0}]'; else echo '[]'; fi ;;
 path) echo "$file" ;;
 delete|flush) [ "$7" = --yes ] && /bin/rm "$file" ;;
 *) exit 1 ;;
esac`
	m, _ := contract.ParseManifest(manifest, "")
	for _, op := range []string{"delete", "flush"} {
		t.Run(op, func(t *testing.T) {
			c := fixture(t, script, "STATUS:COMPLETED\n")
			c.Path = "todoman " + op
			if op == "flush" {
				c.Args = c.Args[:2]
			}
			want := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}
			providertest.Refuses(t, Provider, c, want, c.Args[0])
			var prompt bytes.Buffer
			c.JSON = false
			c.Mode = contract.Interactive
			c.Stdout = &prompt
			c.Stdin = strings.NewReader("n\n")
			if v := m.Registry().Decide(handle(t.Context(), c, op)); v != want || !strings.Contains(prompt.String(), "[y/N]") {
				t.Fatalf("%+v %q", v, prompt.String())
			}
			c.Stdin = strings.NewReader("y\n")
			c.Flags = map[string]string{"dry-run": "true"}
			if out := handle(t.Context(), c, op); len(out.Errors) != 0 {
				t.Fatal(out)
			}
			if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
				t.Fatal(err)
			}
			c.Mode = contract.NonInteractive
			c.Flags = map[string]string{"force": "true"}
			if out := handle(t.Context(), c, op); len(out.Errors) != 0 {
				t.Fatal(out)
			}
			if _, err := os.Stat(c.Args[1] + "/A"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(c.Args[1] + "/A/a.ics"); !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if _, err := os.Stat(c.Args[0] + "/A/a.ics"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
