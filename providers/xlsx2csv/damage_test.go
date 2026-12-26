package xlsx2csv

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestArchiveRefusals(t *testing.T) {
	tool(t, "")
	raw := book(t)
	at := bytes.Index([]byte(raw), []byte("PK\x01\x02"))
	if at < 0 {
		t.Fatal("missing ZIP directory")
	}
	for name, mutate := range map[string]func([]byte){
		"compressed":    func(b []byte) { b[20] += 10 },
		"checksum":      func(b []byte) { b[16] ^= 1 },
		"zero checksum": func(b []byte) { binary.LittleEndian.PutUint32(b[16:], 0) },
		"encrypted":     func(b []byte) { b[8] |= 1 },
		"limit":         func(b []byte) { binary.LittleEndian.PutUint32(b[24:], 2<<30) },
		"false size":    func(b []byte) { binary.LittleEndian.PutUint32(b[24:], 1) },
		"missing sheet": func(b []byte) { copy(b[bytes.LastIndex(b, []byte("sheet1.xml")):], "absent.xml") },
	} {
		t.Run(name, func(t *testing.T) {
			b := []byte(raw)
			mutate(b[at:])
			d := t.TempDir()
			in := writeFile(t, d+"/in.xlsx", string(b))
			providertest.Refuses(t, Provider, newCall(t, nil, nil, in, d+"/out.csv"), contract.Verdict{Lead: "XLSX2CSV_INPUT_INVALID", Exit: 2}, d)
		})
	}
}

func TestChangedOutput(t *testing.T) {
	for _, dry := range []string{"true", "false"} {
		d := t.TempDir()
		out := d + "/out"
		tool(t, "echo new > '"+out+"'")
		c := newCall(t, flags{"dry-run": dry}, nil, writeFile(t, d+"/book", book(t)), out)
		v, _ := run(t, c)
		b, _ := os.ReadFile(out)
		if v.Lead != "XLSX2CSV_OUTPUT_CONFLICT" || v.Exit != 1 || string(b) != "new\n" {
			t.Fatal(v, string(b))
		}
	}
}

func TestReadOnlyFolder(t *testing.T) {
	tool(t, "")
	d := t.TempDir()
	in := writeFile(t, d+"/in.xlsx", book(t))
	if err := os.Mkdir(d+"/locked", 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(d+"/locked", 0o700) }()
	if os.Geteuid() == 0 {
		// Root can write in a read-only folder.
		return
	}
	providertest.Refuses(t, Provider, newCall(t, nil, nil, in, d+"/locked/out"), contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, d)
}
