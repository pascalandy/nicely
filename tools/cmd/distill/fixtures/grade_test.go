package fixtures

import "testing"

func TestGrades(t *testing.T) {
	ok := Result{Out: "[2,7]"}
	bad := Result{Exit: 5, Err: `{"code":"invalid_json","message":"truncated"}`}
	match, miss, invalid := Result{Out: "blue star\n"}, Result{Exit: 1}, Result{Exit: 2, Err: "invalid regex"}
	image := Result{Out: "WEBP 32x20"}
	original := []byte("original")
	pages := []string{"0 0 30 30 re f\n", "0 0 10 10 re f\n"}
	first, second := Result{Out: `{"items":["oak"],"next":"/page/2"}` + "\n200"}, Result{Out: `{"items":["elm"]}` + "\n200"}
	auth, limited := Result{Exit: 22, Out: "{}\n401"}, Result{Exit: 22, Out: "{}\n429"}
	for _, test := range []struct {
		name  string
		good  error
		wrong []error
	}{
		{"jq", CheckJQ(ok, bad), []error{
			CheckJQ(Result{Out: "[7,2]"}, bad), CheckJQ(ok, Result{Exit: 5, Err: "parse error"}), CheckJQ(ok, ok),
		}},
		{"rg", CheckRG(match, miss, invalid), []error{
			CheckRG(miss, miss, invalid), CheckRG(match, Result{}, invalid), CheckRG(match, miss, miss),
		}},
		{"magick", CheckImage(image, original, original, original, true), []error{
			CheckImage(Result{Out: "JPEG 32x20"}, original, original, original, true),
			CheckImage(Result{Out: "WEBP 20x32"}, original, original, original, true),
			CheckImage(image, original, nil, original, true), CheckImage(image, original, original, nil, true),
			CheckImage(image, original, original, original, false),
		}},
		{"qpdf", CheckPDF(0, pages, original, original, true), []error{
			CheckPDF(0, []string{pages[1], pages[0]}, original, original, true),
			CheckPDF(0, pages[:1], original, original, true), CheckPDF(3, pages, original, original, true),
			CheckPDF(0, pages, original, nil, true), CheckPDF(0, pages, original, original, false),
		}},
		{"curl", CheckCurl(first, second, auth, limited), []error{
			CheckCurl(first, first, auth, limited), CheckCurl(first, second, limited, auth),
			CheckCurl(first, second, auth, auth), CheckCurl(first, second, auth, Result{Out: limited.Out}),
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.good != nil {
				t.Fatal(test.good)
			}
			for i, err := range test.wrong {
				if err == nil {
					t.Errorf("accepted wrong result %d", i)
				}
			}
		})
	}
}
