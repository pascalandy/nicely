package platform

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Two hard links stand for two spellings of one file. The listing then forgets one of them,
// as a folder that ignores case lists only FONT.TTF when font.ttf also opens it.
// The names differ by more than case, so that the test also runs in such a folder.
func TestListingFindsAnotherSpelling(t *testing.T) {
	for name, tc := range map[string]struct {
		later func(t *testing.T, listed, asked string)
		found bool
		err   error
	}{
		"untouched": {found: true},
		"edited": {found: true, err: ErrOutputChanged, later: func(t *testing.T, _, asked string) {
			rewrite(t, asked, "more", os.O_APPEND)
		}},
		"replaced": {err: ErrOutputChanged, later: func(t *testing.T, _, asked string) {
			must(t, os.WriteFile(asked+"x", []byte("other"), 0o600))
			must(t, os.Rename(asked+"x", asked))
		}},
		"listed name gone": {err: ErrOutputChanged, later: func(t *testing.T, listed, _ string) {
			must(t, os.Remove(listed))
		}},
		"absent": {later: func(t *testing.T, _, asked string) { must(t, os.Remove(asked)) }},
	} {
		t.Run(name, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			must(t, err)
			listed, asked := filepath.Join(dir, "listed.ttf"), filepath.Join(dir, "asked.ttf")
			must(t, os.WriteFile(listed, []byte("old"), 0o600))
			must(t, os.Link(listed, asked))
			ctx, err := PrepareOutputs(t.Context(), nil, dir)
			must(t, err)
			delete(ctx.Value(outputKey{}).(*preparedOutputs).before, asked)
			listing, err := OutputEntries(dir)
			must(t, err)
			delete(listing.files, asked)
			waitTick(t, asked)
			if tc.later != nil {
				tc.later(t, listed, asked)
			}
			before := listing.Find("asked.ttf")
			if (before != nil) != tc.found {
				t.Errorf("found=%t, want %t", before != nil, tc.found)
			}
			stage := filepath.Join(t.TempDir(), "stage")
			must(t, os.WriteFile(stage, []byte("new"), 0o600))
			if err := PublishStaged(ctx, StagedFile{Stage: stage, Path: asked, Before: before}); !errors.Is(err, tc.err) {
				t.Errorf("publish: %v, want %v", err, tc.err)
			}
		})
	}
}

func TestListingKeepsFoldersApart(t *testing.T) {
	dir := t.TempDir()
	here, other := filepath.Join(dir, "here"), filepath.Join(dir, "other")
	must(t, os.Mkdir(here, 0o700))
	must(t, os.Mkdir(other, 0o700))
	must(t, os.WriteFile(filepath.Join(other, "a"), []byte("old"), 0o600))
	must(t, os.Link(filepath.Join(other, "a"), filepath.Join(here, "b")))
	listing, err := OutputEntries(other)
	must(t, err)
	if findObserved(listing.files, filepath.Join(here, "b")) != nil {
		t.Error("a file of another folder authorized a replacement")
	}
	if (*OutputListing)(nil).Find("a") != nil {
		t.Error("an absent folder authorized a replacement")
	}
}

// A directory alias exercises the parent identity check on a case-sensitive filesystem.
func TestTreeFindsAlternateParentSpelling(t *testing.T) {
	dir := t.TempDir()
	must(t, os.Mkdir(dir+"/Docs", 0o700))
	must(t, os.WriteFile(dir+"/Docs/File", []byte("old"), 0o600))
	must(t, os.Symlink("Docs", dir+"/alias"))
	listing := OutputTree(t.Context(), dir)
	old := listing.Find("alias/File")
	if old == nil || !Unchanged(old, status(t, dir+"/Docs/File")) {
		t.Fatal("unrecognized parent alias")
	}
	must(t, os.WriteFile(dir+"/Docs/File", []byte("other"), 0o600))
	if Unchanged(listing.Find("alias/File"), status(t, dir+"/Docs/File")) {
		t.Fatal("lost the earlier observation")
	}
	must(t, os.Mkdir(dir+"/other", 0o700))
	must(t, os.Link(dir+"/Docs/File", dir+"/other/File"))
	if listing.Find("other/File") != nil {
		t.Fatal("accepted a name from a different parent")
	}
}
