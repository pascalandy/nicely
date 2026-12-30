package client

import (
	"bytes"
	"strings"
	"testing"
)

func TestBlockMaps(t *testing.T) {
	for mode, row := range map[string]string{
		"1": "..++", "2": ".-*X", "3": "00 09 26 127", "4": "0x00 0x01 0x03 0xff", "5": "0x00 0x01 0x02 0x03", "6": "  0   9  76 255",
	} {
		log := "Dimension: 63 x 17 (with alpha)\n" + row + " \n" + row + " \n"
		result, err := parse([]byte(log), "map", mode)
		if err != nil || result.Rows != 2 {
			t.Errorf("map %s: %+v %v", mode, result, err)
		}
	}
}

func TestDimensionsAlphaScope(t *testing.T) {
	for _, tc := range []struct {
		name      string
		log       string
		wantW     int
		wantH     int
		wantAlpha bool
		wantErr   bool
	}{
		{
			name:      "opaque filename mentioning alpha",
			log:       "File:      /tmp/x (with alpha).ppm\nDimension: 2 x 2\nOutput:    46 bytes\n",
			wantW:     2,
			wantH:     2,
			wantAlpha: false,
		},
		{
			name:      "genuine alpha dimension line",
			log:       "File:      /tmp/a.png\nDimension: 32 x 24 (with alpha)\nOutput:    1144 bytes\n",
			wantW:     32,
			wantH:     24,
			wantAlpha: true,
		},
		{
			name:    "duplicate dimension line",
			log:     "Dimension: 2 x 2\nDimension: 2 x 2 (with alpha)\n",
			wantErr: true,
		},
		{
			name:    "missing dimension line",
			log:     "File:      /tmp/x (with alpha).ppm\nOutput:    46 bytes\n",
			wantErr: true,
		},
		{
			name:    "extra text after alpha suffix",
			log:     "Dimension: 2 x 2 (with alpha) extra\n",
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, h, alpha, err := dimensions([]byte(tc.log))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %dx%d alpha=%v", w, h, alpha)
				}
				return
			}
			if err != nil || w != tc.wantW || h != tc.wantH || alpha != tc.wantAlpha {
				t.Fatalf("got (%d, %d, %v, %v), want (%d, %d, %v, nil)", w, h, alpha, err, tc.wantW, tc.wantH, tc.wantAlpha)
			}
		})
	}
}

func TestCheckPGMAlpha(t *testing.T) {
	opaque := "P5\n2 3\n255\n" + strings.Repeat("a", 6)
	withAlpha := "P5\n2 5\n255\n" + strings.Repeat("a", 10)
	if err := checkPGM(bytes.NewBufferString(opaque), 2, 2, false); err != nil {
		t.Fatalf("opaque PGM rejected: %v", err)
	}
	if err := checkPGM(bytes.NewBufferString(withAlpha), 2, 2, true); err != nil {
		t.Fatalf("alpha PGM rejected: %v", err)
	}
	if err := checkPGM(bytes.NewBufferString(opaque), 2, 2, true); err == nil {
		t.Fatal("opaque PGM accepted when alpha was required")
	}
	if err := checkPGM(bytes.NewBufferString(withAlpha), 2, 2, false); err == nil {
		t.Fatal("alpha PGM accepted when alpha was absent")
	}
}
