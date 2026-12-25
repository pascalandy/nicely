package client

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func encoded(t *testing.T, quality int) []byte {
	t.Helper()
	img := image.NewYCbCr(image.Rect(0, 0, 96, 64), image.YCbCrSubsampleRatio420)
	for i := range img.Y {
		img.Y[i] = byte(i * 7)
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestCheckOutput(t *testing.T) {
	photo, optimal, progressive := fixture(t, "photo.jpg"), fixture(t, "optimal.jpg"), fixture(t, "progressive.jpg")
	tagged, hdr := fixture(t, "tagged.jpg"), fixture(t, "hdr.jpg")
	for _, tc := range []struct {
		name     string
		req      Request
		in, out  []byte
		ok       bool
		verified bool
	}{
		{"same pixels", Request{Mode: Optimize}, photo, optimal, true, true},
		{"same pixels, other layout", Request{Mode: Convert, Progressive: true}, photo, progressive, true, true},
		{"layout not converted", Request{Mode: Convert, Progressive: true}, photo, optimal, false, false},
		{"other pixels", Request{Mode: Optimize}, photo, encoded(t, 40), false, false},
		{"other pixels allowed", Request{Mode: Compress}, photo, encoded(t, 40), true, false},
		{"truncated", Request{Mode: Compress}, photo, optimal[:len(optimal)/2], false, false},
		{"cut scan with an end marker", Request{Mode: Compress}, photo, append(bytes.Clone(optimal[:len(optimal)/2]), 0xFF, 0xD9), false, false},
		{"trailing bytes", Request{Mode: Optimize}, photo, append(bytes.Clone(optimal), 0), false, false},
		{"metadata lost", Request{Mode: Optimize}, tagged, optimal, false, false},
		{"metadata kept", Request{Mode: Optimize}, tagged, tagged, true, true},
		{"second image lost", Request{Mode: Optimize}, hdr, optimal, false, false},
		{"second image kept", Request{Mode: Optimize}, hdr, hdr, true, true},
		{"stripped", Request{Mode: Strip}, tagged, optimal, true, true},
		{"stripped second image", Request{Mode: Strip}, hdr, optimal, true, true},
		{"private data left", Request{Mode: Strip}, tagged, tagged, false, false},
		{"kept kind lost", Request{Mode: Strip, Keep: []Kind{Exif}}, tagged, optimal, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, verified, err := tc.req.checkOutput(tc.in, parsed(t, tc.in), tc.out)
			if (err == nil) != tc.ok || verified != tc.verified {
				t.Fatalf("verified %v, error %v", verified, err)
			}
		})
	}
}

func TestSamePixelsComparesEachModel(t *testing.T) {
	r := image.Rect(0, 0, 9, 7)
	gray, cmyk, rgba := image.NewGray(r), image.NewCMYK(r), image.NewRGBA(r)
	grayOther, cmykOther, rgbaOther := image.NewGray(r), image.NewCMYK(r), image.NewRGBA(r)
	if !samePixels(gray, grayOther) || !samePixels(cmyk, cmykOther) || !samePixels(rgba, rgbaOther) || samePixels(gray, cmyk) {
		t.Fatal("wrong comparison of equal images")
	}
	grayOther.SetGray(8, 6, color.Gray{Y: 1})
	cmykOther.SetCMYK(8, 6, color.CMYK{K: 1})
	rgbaOther.SetRGBA(8, 6, color.RGBA{B: 1})
	if samePixels(gray, grayOther) || samePixels(cmyk, cmykOther) || samePixels(rgba, rgbaOther) {
		t.Fatal("missed a changed pixel")
	}
	chroma, other := image.NewYCbCr(r, image.YCbCrSubsampleRatio420), image.NewYCbCr(r, image.YCbCrSubsampleRatio420)
	other.Cr[other.COffset(8, 6)] = 1
	if samePixels(chroma, other) {
		t.Fatal("missed a changed chroma sample")
	}
}

func TestReadReport(t *testing.T) {
	got, rejected, err := readReport([]byte("\"c,\"\"q.jpg\",96x64,24bit,N,3942,3537,10.27,optimized\n"))
	if err != nil || rejected || got != (report{before: 3942, after: 3537, optimized: true}) {
		t.Fatalf("got %+v, %v, %v", got, rejected, err)
	}
	if _, rejected, err := readReport([]byte("t.jpg,,,,,,\"error: Not a JPEG file\"\n")); err != nil || !rejected {
		t.Fatalf("rejection: %v, %v", rejected, err)
	}
	for _, text := range []string{"", "a.jpg,96x64,24bit,N,1,1,0.00\n", "a,b,c,N,1,1,0.00,done\n", "a,b,c,N,x,1,0.00,skipped\n", "a,b,c,N,1,0,0.00,skipped\n", "a\nb\n"} {
		if _, rejected, err := readReport([]byte(text)); err == nil || rejected {
			t.Errorf("%q: accepted", text)
		}
	}
}

func TestReached(t *testing.T) {
	for _, tc := range []struct {
		size         string
		after, input int64
		want         bool
	}{{"2", 2048, 9000, true}, {"2", 2049, 9000, false}, {"50%", 500, 1000, true}, {"50%", 501, 1000, false}, {"", 1, 1, false}} {
		if got := (Request{Size: tc.size}).reached(tc.after, tc.input); got != tc.want {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}
