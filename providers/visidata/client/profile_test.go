package client

import "testing"

func TestProfile(t *testing.T) {
	key := ")\x03z\x01fi\x01\x00\x00\x00z\x01g"
	count := "i\x01\x00\x00\x00"
	duration := "g\x00\x00\x00\x00\x00\x00\x00\x00"
	data := []byte("{" + key + ")\x05" + count + count + duration + duration + "{00")
	if !validProfile(data) {
		t.Fatal("valid profile rejected")
	}
	for i := range data {
		if validProfile(data[:i]) {
			t.Fatalf("accepted truncation at %d", i)
		}
	}
	if validProfile(append(data, '0')) {
		t.Fatal("accepted trailing data")
	}
}
