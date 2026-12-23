package i18n

import (
	"errors"
	"strings"
	"testing"
)

func TestOutsideError(t *testing.T) {
	if got := OutsideError(nil); got != "" {
		t.Fatalf("OutsideError(nil) = %q, want empty", got)
	}
	short := errors.New("permission denied")
	if got := OutsideError(short); got != "permission denied" {
		t.Fatalf("OutsideError(short) = %q, want %q", got, short.Error())
	}
	long := errors.New(strings.Repeat("a", 100))
	want := strings.Repeat("a", clipLimit) + "…"
	if got := OutsideError(long); got != want {
		t.Fatalf("OutsideError(long) = %q, want %q", got, want)
	}
}
