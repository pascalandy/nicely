package platform

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

func TestPreserveSubreaperRestoresFlag(t *testing.T) {
	read := func() int32 {
		t.Helper()
		var got int32
		if err := unix.Prctl(unix.PR_GET_CHILD_SUBREAPER, uintptr(unsafe.Pointer(&got)), 0, 0, 0); err != nil {
			t.Fatalf("PR_GET_CHILD_SUBREAPER: %v", err)
		}
		return got
	}
	before := read()
	restore := PreserveSubreaper()
	if err := BecomeSubreaper(); err != nil {
		t.Fatalf("BecomeSubreaper: %v", err)
	}
	if read() == 0 {
		t.Fatal("BecomeSubreaper did not enable subreaper flag")
	}
	restore()
	if got := read(); got != before {
		t.Fatalf("subreaper flag after restore = %d, want %d", got, before)
	}
}
