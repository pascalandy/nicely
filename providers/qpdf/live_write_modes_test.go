package qpdf

import (
	"io/fs"
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type liveWriteCase struct {
	command string
	input   string
	flags   []string
}

func (c liveWriteCase) args(output string) []string {
	return append(append(strings.Fields(c.command), c.input, output), c.flags...)
}

func (r liveRun) writeCases(t *testing.T) []liveWriteCase {
	t.Helper()
	input, pdf := r.fixture(t, nil)
	attached := r.attachedPDF(t, pdf, liveAttachmentID)
	user, owner := r.passwords(t)
	return []liveWriteCase{
		{"json write", pdf, []string{"--stream-data=file", liveFlag("stream-prefix", r.path("stream"))}},
		{"json create", input, nil},
		{"json update", pdf, []string{liveFlag("json-file", input)}},
		{"page select", pdf, []string{liveFlag("source", pdf)}},
		{"page split", pdf, []string{"--pages-per-file=2"}},
		{"page rotate", pdf, []string{"--spec=+90:1"}},
		{"page overlay", pdf, []string{liveFlag("stamp", pdf)}},
		{"page underlay", pdf, []string{liveFlag("stamp", pdf)}},
		{"page set-labels", pdf, []string{"--spec=1:D"}},
		{"page remove-labels", pdf, nil},
		{"encrypt", pdf, []string{liveFlag("user-password-file", user), liveFlag("owner-password-file", owner)}},
		{"decrypt", pdf, nil},
		{"remove-restrictions", pdf, nil},
		{"copy-encryption", pdf, []string{liveFlag("source", pdf)}},
		{"linearize", pdf, nil},
		{"attachment export", attached, []string{"--attachment-id=report"}},
		{"attachment add", pdf, []string{liveFlag("file", input)}},
		{"attachment copy", pdf, []string{liveFlag("source", attached)}},
		{"attachment remove", attached, []string{"--attachment-id=report"}},
		{"form flatten-annotations", pdf, nil},
		{"form generate-appearances", pdf, nil},
		{"form remove", pdf, nil},
		{"metadata remove", pdf, []string{"--info", "--xmp", "--structure"}},
		{"rewrite", pdf, nil},
		{"optimize-images", pdf, nil},
	}
}

func TestLiveDryRunNoChanges(t *testing.T) {
	r := newLiveRun(t)
	cases := r.writeCases(t)
	liveEqual(t, len(cases), 25)
	scratch := filepath.Dir(r.dir)
	before := liveSnapshot(t, scratch)
	for _, c := range cases {
		t.Run(strings.ReplaceAll(c.command, " ", "-"), func(t *testing.T) {
			output := r.path("planned-" + strings.ReplaceAll(c.command, " ", "-"))
			got := liveDecode[struct {
				DryRun        bool                           `json:"dry_run"`
				PendingChecks []struct{ ID, Message string } `json:"pending_checks"`
				Output        string
			}](t, r.qpdf(t, append(c.args(output), "--dry-run")...))
			if !got.DryRun || got.Output != output || len(got.PendingChecks) == 0 ||
				got.PendingChecks[0].ID == "" || got.PendingChecks[0].Message == "" {
				t.Fatalf("expected a dry run with pending checks and output %q: %+v", output, got)
			}
			liveSameSnapshot(t, scratch, before)
		})
	}
	liveSameSnapshot(t, scratch, before)
}

func TestLiveConfirmEveryOverwrite(t *testing.T) {
	r := newLiveRun(t)
	cases := r.writeCases(t)
	existing := liveWriteFile(t, r.path("existing"), []byte("existing output\n"))
	before := liveSnapshot(t, r.dir)
	for _, c := range cases {
		t.Run(strings.ReplaceAll(c.command, " ", "-"), func(t *testing.T) {
			r.fail(t, "CONFIRMATION_REQUIRED", 2, c.args(existing)...)
			liveSameSnapshot(t, r.dir, before)
		})
	}
}

func TestLiveConfirmDestructiveOptions(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	attached := r.attachedPDF(t, pdf, liveAttachmentID)
	payload := r.path("attachment.bin")
	out := r.path("new-output")
	splitPattern := r.path("derived-%d.pdf")
	streamPrefix := r.path("derived-stream")
	liveWriteFile(t, r.path("derived-1-2.pdf"), []byte("existing split output"))
	liveWriteFile(t, r.path("derived-stream-6"), []byte("existing stream output"))
	before := liveSnapshot(t, r.dir)
	for _, c := range []struct {
		name string
		args []string
	}{
		{"page-remove-labels", []string{"page", "remove-labels", pdf, out}},
		{"remove-restrictions", []string{"remove-restrictions", pdf, out}},
		{"attachment-remove", []string{"attachment", "remove", attached, out, "--attachment-id=report"}},
		{"attachment-replace", []string{"attachment", "add", attached, out, liveFlag("file", payload), "--attachment-id=report", "--replace-existing"}},
		{"form-remove", []string{"form", "remove", pdf, out}},
		{"metadata-remove", []string{"metadata", "remove", pdf, out, "--info", "--xmp", "--structure"}},
		{"rewrite-replace-input", []string{"rewrite", pdf, "--replace-input"}},
		{"rewrite-remove-resources", []string{"rewrite", pdf, out, "--remove-unreferenced-resources=yes"}},
		{"split-derived-output", []string{"page", "split", pdf, splitPattern, "--pages-per-file=2"}},
		{"json-derived-output", []string{"json", "write", pdf, out, "--stream-data=file", liveFlag("stream-prefix", streamPrefix)}},
		{"attachment-output-flag", []string{"attachment", "export", attached, "--attachment-id=report", liveFlag("output", payload)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r.fail(t, "CONFIRMATION_REQUIRED", 2, c.args...)
			liveSameSnapshot(t, r.dir, before)
		})
	}
}

type liveFileState struct {
	Size     int64
	Modified time.Time
}

func liveSnapshot(t *testing.T, dir string) map[string]liveFileState {
	t.Helper()
	files := make(map[string]liveFileState)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files[path] = liveFileState{info.Size(), info.ModTime()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func liveSameSnapshot(t *testing.T, dir string, before map[string]liveFileState) {
	t.Helper()
	if after := liveSnapshot(t, dir); !maps.Equal(before, after) {
		t.Fatalf("file names, sizes, or modification times changed:\nbefore: %v\nafter: %v", before, after)
	}
}
