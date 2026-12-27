package client

import "testing"

func TestExportDiagnostics(t *testing.T) {
	const export = "     1.3013 [export_job] exported to output.jpg"
	const history = "●  orientation _builtin_auto\n"
	const unavailable = "Fontconfig error: Cannot load default config file: File not found\nhwloc/linux: failed to find sysfs cpu topology directory, aborting linux discovery.\n"
	if !cleanExport([]byte(history+export), []byte(unavailable), true) {
		t.Fatal("rejected a complete export")
	}
	for _, bad := range []string{"[empty history stack]\n", history + "cannot get iop-order for unknown instance 0\n"} {
		if cleanExport([]byte(bad+export), nil, true) {
			t.Fatal("accepted incomplete edits")
		}
	}
	if cleanExport([]byte(history+export), []byte(unavailable+"Premature end of JPEG file"), true) {
		t.Fatal("ignored an image warning")
	}
}
