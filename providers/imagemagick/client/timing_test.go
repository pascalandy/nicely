package client

import "testing"

func chunk(name, body string) string {
	size := len(body)
	if size%2 == 1 {
		body += "\x00"
	}
	return name + string([]byte{byte(size), 0, 0, 0}) + body
}

func TestWebPLoop(t *testing.T) {
	head, anim := "RIFF....WEBP"+chunk("VP8X", "0123456789"), chunk("ANIM", "\xff\xff\xff\xff\x03\x01")
	for data, want := range map[string]int{
		head + anim: 259, head + chunk("ICCP", "odd") + anim: 259,
		head: -1, head + "ANIM\x06\x00\x00\x00\xff": -1, head + chunk("ANIM", "1234"): -1, "RIFF": -1, head + "ICCP\xff\xff\xff\xff": -1,
	} {
		got, ok := webpLoop([]byte(data))
		if ok != (want >= 0) || ok && got != want {
			t.Errorf("%q: %d %v", data, got, ok)
		}
	}
}

func TestLasting(t *testing.T) {
	for answer, want := range map[string]int{
		"": 300, "  Delay: 10x100\n  Delay: 20x100\n  Delay: 30x100\n": 600, "  Delay: 33x1000\n  Delay: 10x100\n": 233, "  Delay: 0x100\n": 300, "    Delay: 9x100\n": 300,
	} {
		if got := lasting(answer, 3); got != want {
			t.Errorf("%q: %d", answer, got)
		}
	}
}
