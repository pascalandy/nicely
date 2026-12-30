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
 list) if [ -f "$file" ]; then echo '[{"id":1,"list":"A","summary":"Tea","location":"","completed":true,"recurring":false,"priority":0}]'; else echo '[]'; fi ;;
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

func TestFlushMixed(t *testing.T) {
	const script = `dir=${2%/*}/lists/A
case "$6" in
 list)
  out="["
  sep=""
  if [ -f "$dir/done.ics" ]; then out="${out}${sep}{\"id\":1,\"list\":\"A\",\"summary\":\"Done\",\"location\":\"\",\"completed\":true,\"recurring\":false,\"priority\":0}"; sep=","; fi
  if [ -f "$dir/cancelled.ics" ]; then out="${out}${sep}{\"id\":2,\"list\":\"A\",\"summary\":\"Cancelled\",\"location\":\"\",\"completed\":true,\"recurring\":false,\"priority\":0}"; sep=","; fi
  if [ -f "$dir/open.ics" ]; then out="${out}${sep}{\"id\":3,\"list\":\"A\",\"summary\":\"Open\",\"location\":\"\",\"completed\":false,\"recurring\":false,\"priority\":0}"; fi
  echo "${out}]" ;;
 path)
  case "$7" in
   1) echo "$dir/done.ics" ;;
   2) echo "$dir/cancelled.ics" ;;
   3) echo "$dir/open.ics" ;;
   *) exit 1 ;;
  esac ;;
 flush) [ "$7" = --yes ] && /bin/rm -f "$dir/done.ics" "$dir/cancelled.ics" ;;
 *) exit 1 ;;
esac`
	c := fixture(t, script, "")
	root := c.Args[0]
	if err := os.Remove(root + "/A/a.ics"); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"done.ics":      "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTODO\nUID:done\nSUMMARY:Done\nSTATUS:COMPLETED\nEND:VTODO\nEND:VCALENDAR\n",
		"cancelled.ics": "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTODO\nUID:cancelled\nSUMMARY:Cancelled\nSTATUS:CANCELLED\nEND:VTODO\nEND:VCALENDAR\n",
		"open.ics":      "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTODO\nUID:open\nSUMMARY:Open\nSTATUS:NEEDS-ACTION\nEND:VTODO\nEND:VCALENDAR\n",
	}
	for name, body := range files {
		if err := os.WriteFile(root+"/A/"+name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c.Path = "todoman flush"
	c.Args = c.Args[:2]
	c.Flags = map[string]string{"force": "true"}
	out := handle(t.Context(), c, "flush")
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected error: %+v", out)
	}
	data, ok := out.Data.(fields)
	if !ok || data["count"] != 1 || data["done"] != 0 {
		t.Fatalf("unexpected counts: %+v", out.Data)
	}
	gotOpen, err := os.ReadFile(c.Args[1] + "/A/open.ics")
	if err != nil || string(gotOpen) != files["open.ics"] {
		t.Fatalf("open.ics = %q err=%v", string(gotOpen), err)
	}
	for _, gone := range []string{"done.ics", "cancelled.ics"} {
		if _, err := os.Stat(c.Args[1] + "/A/" + gone); !os.IsNotExist(err) {
			t.Fatalf("expected %s removed from output, err=%v", gone, err)
		}
	}
	for name, body := range files {
		raw, err := os.ReadFile(root + "/A/" + name)
		if err != nil || string(raw) != body {
			t.Fatalf("input %s modified: %q err=%v", name, string(raw), err)
		}
	}
}
