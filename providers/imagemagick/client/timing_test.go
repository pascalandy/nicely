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

func TestJoined(t *testing.T) {
	list := func(ticks ...int) (all []Image) {
		for _, n := range ticks {
			all = append(all, Image{ticks: n})
		}
		return all
	}
	for name, tc := range map[string]struct {
		file, want []Image
		ok         bool
	}{
		"joined": {list(200, 100), list(10, 10, 10), true}, "no time": {list(200, 100), list(0, 0, 0), true}, "one left": {list(0), list(10, 10), true},
		"lost": {list(100, 100), list(10, 10, 10), false}, "same number": {list(100, 100), list(10, 10), false}, "more": {list(100, 100), list(20), false}, "none": {nil, list(10), false},
	} {
		if got := joined(tc.file, tc.want); got != tc.ok {
			t.Errorf("%s: %v", name, got)
		}
	}
}
