package img2pdf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/img2pdf/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := folder(t)
	if err := os.Symlink("wide.png", filepath.Join(dir, "alias.pdf")); err != nil {
		t.Fatal(err)
	}
	usage, image := contract.UsageInvalid, client.CodeImageInvalid
	for name, tc := range map[string]struct {
		output, input string
		flags         flags
		code          contract.Code
	}{
		"missing input":       {"x.pdf", "none.png", nil, usage},
		"missing parent":      {"x.pdf", "none/../wide.png", nil, usage},
		"folder input":        {"x.pdf", "", nil, usage},
		"extension":           {"x.png", "wide.png", nil, usage},
		"no folder":           {"none/x.pdf", "wide.png", nil, usage},
		"link to input":       {"alias.pdf", "wide.png", flags{"force": "true"}, usage},
		"empty flag":          {"x.pdf", "wide.png", flags{"title": ""}, usage},
		"page size":           {"x.pdf", "wide.png", flags{"pagesize": "A9"}, usage},
		"image size":          {"x.pdf", "wide.png", flags{"imgsize": "0dpi"}, usage},
		"border":              {"x.pdf", "wide.png", flags{"border": "1:"}, usage},
		"crop border":         {"x.pdf", "wide.png", flags{"crop-border": "-1"}, usage},
		"two lines":           {"x.pdf", "wide.png", flags{"title": "a\nb"}, usage},
		"broken text":         {"x.pdf", "wide.png", flags{"author": "\xff"}, usage},
		"date":                {"x.pdf", "wide.png", flags{"creationdate": "yesterday"}, usage},
		"page zero":           {"x.pdf", "wide.png", flags{"viewer-initial-page": "0"}, usage},
		"page two of one":     {"x.pdf", "wide.png", flags{"viewer-initial-page": "2"}, usage},
		"magnification":       {"x.pdf", "wide.png", flags{"viewer-magnification": "NaN"}, usage},
		"photo declared gray": {"x.pdf", "photo.jpg", flags{"colorspace": "L"}, usage},
		"empty image":         {"x.pdf", "empty.png", nil, image},
		"cut photo":           {"x.pdf", "cut.jpg", nil, image},
		"half photo":          {"x.pdf", "hole.jpg", nil, image},
		"damaged PNG":         {"x.pdf", "hole.png", nil, image},
		"damaged JPEG 2000":   {"x.pdf", "badpart.jp2", nil, image},
		"cut TIFF":            {"x.pdf", "cut.tif", nil, image},
		"cut thumbnail":       {"x.pdf", "cutthumb.mpo", flags{"include-thumbnails": "true"}, image},
		"animation":           {"x.pdf", "moving.png", nil, image},
		"occupied":            {"old.pdf", "wide.png", nil, contract.ConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, "convert", tc.flags, dir+"/"+tc.output, dir+"/"+tc.input)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	for name, tc := range map[string]struct {
		output, profile string
		code            contract.Code
	}{
		"new profile":       {"x.pdf", "v4.icc", usage},
		"cut profile":       {"x.pdf", "short.icc", usage},
		"image as profile":  {"x.pdf", "wide.png", usage},
		"no profile":        {"x.pdf", "none.icc", usage},
		"occupied document": {"old.pdf", "srgb.icc", contract.ConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, "archive", flags{"profile": dir + "/" + tc.profile}, dir+"/"+tc.output, dir+"/wide.png")
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestToolRefusals(t *testing.T) {
	bad := contract.Verdict{Lead: client.CodeImageInvalid, Exit: contract.ExitUsage}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		script string
		flags  flags
		want   contract.Verdict
	}{
		"truncated":     {`echo "error: image file is truncated" >&2; exit 1`, nil, bad},
		"transparent":   {`echo "error: This function must not be called on images with alpha" >&2; exit 1`, nil, bad},
		"mirrored":      {`echo "error: Unsupported flipped rotation mode (2): use" >&2; exit 1`, nil, bad},
		"huge":          {`echo "error: Image size (9 pixels) exceeds limit" >&2; exit 1`, nil, bad},
		"border":        {`echo "error: one border dimension is larger than half of it" >&2; exit 1`, nil, usage},
		"unknown":       {`echo "error: division by zero" >&2; exit 1`, nil, failed},
		"traceback":     {`echo "Traceback" >&2; exit 1`, nil, failed},
		"no file":       {`exit 0`, nil, failed},
		"empty":         {`: > "$out"; exit 0`, nil, failed},
		"cut":           {`/usr/bin/head -c 600 "$DATA/plain.pdf.real" > "$out"; exit 0`, nil, failed},
		"other format":  {`echo other > "$out"; exit 0`, nil, failed},
		"title dropped": {``, flags{"title": "Scans"}, failed},
		"size ignored":  {``, flags{"pagesize": "A4"}, failed},
		"turn ignored":  {``, flags{"rotation": "90"}, failed},
		"crop ignored":  {``, flags{"crop-border": "1"}, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := folder(t)
			f := flags{"force": "true"}
			for k, v := range tc.flags {
				f[k] = v
			}
			providertest.Refuses(t, Provider, newCall(t, "convert", f, dir+"/old.pdf", dir+"/wide.png"), tc.want, dir)
		})
	}
	t.Run("photo not copied", func(t *testing.T) {
		tool(t, "")
		dir := folder(t)
		providertest.Refuses(t, Provider, newCall(t, "convert", nil, dir+"/x.pdf", dir+"/photo.jpg"), failed, dir)
	})
	t.Run("page lost", func(t *testing.T) {
		tool(t, "")
		dir := folder(t)
		providertest.Refuses(t, Provider, newCall(t, "convert", nil, dir+"/x.pdf", dir+"/wide.png", dir+"/wide.png"), failed, dir)
	})
	t.Run("unsuitable for PDF/A", func(t *testing.T) {
		tool(t, "name=jp2")
		dir := folder(t)
		call := newCall(t, "archive", flags{"profile": dir + "/srgb.icc"}, dir+"/x.pdf", dir+"/gray.jp2")
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeArchiveUnsuitable, Exit: contract.ExitUsage}, dir)
	})
	t.Run("not marked as PDF/A", func(t *testing.T) {
		tool(t, "name=plain")
		dir := folder(t)
		call := newCall(t, "archive", flags{"profile": dir + "/srgb.icc"}, dir+"/x.pdf", dir+"/wide.png")
		providertest.Refuses(t, Provider, call, failed, dir)
	})
}

// TestBadImageIsNamed gives several images. The error of img2pdf names none of them.
func TestBadImageIsNamed(t *testing.T) {
	tool(t, `case "$*" in *bad.png*) echo "error: broken data stream" >&2; exit 1;; esac`)
	dir := folder(t)
	writeFile(t, filepath.Join(dir, "bad.png"), "bad")
	out := write(t.Context(), newCall(t, "convert", nil, dir+"/x.pdf", dir+"/wide.png", dir+"/bad.png"))
	if len(out.Errors) != 1 || out.Errors[0].Code != client.CodeImageInvalid || !strings.Contains(out.Errors[0].Message, "bad.png") {
		t.Fatalf("errors %+v", out.Errors)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := folder(t)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	providertest.Refuses(t, Provider, newCall(t, "convert", nil, dir+"/x.pdf", dir+"/wide.png"), want, dir)
	providertest.Refuses(t, Provider, newCall(t, "archive", flags{"profile": dir + "/srgb.icc"}, dir+"/x.pdf", dir+"/wide.png"), want, dir)
}
