package client

import "testing"

func TestOffsetMillisRoundsMicroseconds(t *testing.T) {
	for _, tc := range []struct {
		seconds float64
		want    int64
	}{{1.001, 1001}, {1.005, 1005}, {32.007, 32007}, {64.1, 64100}, {-2.007, -2007}, {0.0001, 0}} {
		if got := offsetMillis(tc.seconds); got != tc.want {
			t.Errorf("offsetMillis(%v) = %d, want %d", tc.seconds, got, tc.want)
		}
	}
}

func TestCueOrderAndWhitespace(t *testing.T) {
	const first = "1\n00:00:01,000 --> 00:00:02,000\nfirst"
	const longer = "2\n00:00:01,000 --> 00:00:04,000\nlong"
	const later = "3\n00:00:03,000 --> 00:00:04,000\nlast"
	for _, pair := range [][2]string{
		{first + " \t\u00a0\n", first},
		{longer + "\n\n" + first, first + "\n\n" + longer},
		{later + "\n\n" + first, first + "\n\n" + later},
	} {
		r := Request{Kind: "sync", input: parseCues([]byte(pair[0]))}
		if !r.matches([]byte(pair[1])) {
			t.Fatal(pair)
		}
	}
	const descending = "2\n00:00:01,000 --> 00:00:02,000\nzeta\n\n1\n00:00:01,000 --> 00:00:02,000\nalpha\n\n3\n00:00:03,000 --> 00:00:04,000\nlast"
	r := Request{Kind: "sync", input: parseCues([]byte(descending))}
	if !r.matches([]byte("1\n00:00:01,000 --> 00:00:02,000\nalpha\n\n2\n00:00:01,000 --> 00:00:02,000\nzeta\n\n3\n00:00:03,000 --> 00:00:04,000\nlast")) {
		t.Fatal("descending cue numbers should sort by number and permit upstream renumbering")
	}
}

func TestDeclaredDuration(t *testing.T) {
	d := []byte("[info]   Duration: 00:00:56.19, start: 0.025056, bitrate: 51 kb/s")
	p := []byte("out_time_us=44957800\nprogress=end\n")
	if completeMedia("audio.mp3", d, p) || !completeMedia("movie.mkv", d, p) {
		t.Fatal("compare only standalone audio")
	}
}

func TestMediaErrorTagIgnoresMetadata(t *testing.T) {
	d := []byte("[info] title: [error] a song\n")
	p := []byte("progress=end\n")
	if !completeMedia("audio.m4a", d, p) {
		t.Fatal("literal error text in metadata must not reject media")
	}
	if completeMedia("audio.m4a", []byte("[error] decoder failed\n"), p) {
		t.Fatal("diagnostic error tag must reject media")
	}
}

func TestMergeUnpairedShift(t *testing.T) {
	ref := cue{start: 4000, end: 5000, text: "reference"}
	r := Request{
		reference: []cue{ref},
		input: []cue{
			{start: 1000, end: 2000, text: "first"},
			{start: 7000, end: 8000, text: "last"},
		},
	}
	result := []cue{{start: 2000, end: 3000, text: "first"}, ref, {start: 8000, end: 9000, text: "last"}}
	if !r.merged(result) {
		t.Fatal("rejected a uniform shift across an unpaired reference")
	}
	result[2].start, result[2].end = 13000, 14000
	if r.merged(result) {
		t.Fatal("accepted different shifts for unpaired captions")
	}
}
