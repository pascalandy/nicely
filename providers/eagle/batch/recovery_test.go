package batch

import (
	"testing"
	"time"
)

func TestRecoveryDelayDoublesUpToTheCap(t *testing.T) {
	for _, tc := range []struct {
		base     time.Duration
		failures int
		want     time.Duration
	}{
		{30 * time.Second, 1, 30 * time.Second},
		{30 * time.Second, 4, 4 * time.Minute},
		{30 * time.Second, 5, 5 * time.Minute},
		{30 * time.Second, 99, 5 * time.Minute},
		{10 * time.Minute, 3, 10 * time.Minute},
	} {
		if got := recoveryDelay(tc.base, tc.failures); got != tc.want {
			t.Errorf("recoveryDelay(%v, %d) = %v, want %v", tc.base, tc.failures, got, tc.want)
		}
	}
}
