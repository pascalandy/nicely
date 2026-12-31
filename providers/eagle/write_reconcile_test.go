package eagle

import (
	"os"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
)

// whileR2Runs applies one user edit to R1 after its first write attempt failed.
func whileR2Runs(srv *eaglefake.Server, edit func(*client.EagleItem)) {
	srv.OnChatStart = func(call int, _ eaglefake.ChatCall) {
		if call == 1 {
			srv.MutateItem("R1", func(r *eaglefake.ItemRecord) { edit(&r.Item) })
		}
	}
}

func TestEditAfterARefusedUpdateIsKept(t *testing.T) {
	const same = "Une photographie montrant un sujet net (appel 1, 32x32). Texte visible : \"DEMO\".  "
	for _, tc := range []struct {
		name string
		edit func(*client.EagleItem)
	}{
		{"cleared text", func(i *client.EagleItem) { i.Annotation = "" }},
		{"marker added", func(i *client.EagleItem) { i.Tags = append(i.Tags, "ai-described") }},
		{"same text typed", func(i *client.EagleItem) { i.Annotation = same }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := recoveryFake(t, 2)
			srv.MutateItem("R1", func(r *eaglefake.ItemRecord) { r.Item.Annotation = "Old text" })
			srv.FailUpdateOnce["R1"] = 1
			whileR2Runs(srv, tc.edit)
			res, _ := describeBatch(t, srv, map[string]string{"replace-existing": "true", "force": "true"})
			rec, _ := srv.SnapshotItem("R1")
			if rec.UpdateCount != 0 || res.Counts.ConcurrentEdit+res.Counts.AlreadyTagged != 1 {
				t.Fatalf("user edit was overwritten: %+v item=%+v", res.Counts, rec)
			}
		})
	}
}

func TestEditAfterADamagedUpdateIsKept(t *testing.T) {
	srv := recoveryFake(t, 2)
	srv.LoseTagOnce["R1"] = true
	whileR2Runs(srv, func(i *client.EagleItem) { i.Tags = []string{"new"} })
	res, _ := describeBatch(t, srv, nil)
	rec, _ := srv.SnapshotItem("R1")
	if !slices.Equal(rec.Item.Tags, []string{"new", "ai-described"}) || res.Counts.Described != 2 {
		t.Fatalf("removed tag came back or marker is missing: %v %+v", rec.Item.Tags, res.Counts)
	}
}

func TestLostTagsAreFoundWhateverHidesThem(t *testing.T) {
	dropKeep := func(i *client.EagleItem) { i.Tags = []string{"ai-described"} }
	for _, tc := range []struct {
		name  string
		fault func(*eaglefake.Server)
	}{
		{"lost response", func(s *eaglefake.Server) { s.DropUpdateResponseOnce["R1"] = true; s.DamageOnce["R1"] = dropKeep }},
		{"failed read-back", func(s *eaglefake.Server) {
			s.DamageOnce["R1"] = func(i *client.EagleItem) { dropKeep(i); s.RejectEagle = 1 }
		}},
		{"cut text", func(s *eaglefake.Server) {
			s.DamageOnce["R1"] = func(i *client.EagleItem) { i.Annotation = i.Annotation[:10] }
		}},
	} {
		for _, retries := range []string{"0", "2"} {
			t.Run(tc.name+" with retries "+retries, func(t *testing.T) {
				srv := recoveryFake(t, 2)
				tc.fault(srv)
				res, errs := describeBatch(t, srv, map[string]string{"retries": retries})
				rec, _ := srv.SnapshotItem("R1")
				slices.Sort(rec.Item.Tags)
				if errs != 0 || res.Counts.Described != 2 || !slices.Equal(rec.Item.Tags, []string{"ai-described", "keep"}) || len(rec.Item.Annotation) < 40 {
					t.Fatalf("damage was accepted: %+v item=%+v", res.Counts, rec.Item)
				}
			})
		}
	}
}

func TestPreviewFromAnotherLibraryIsNotDescribed(t *testing.T) {
	srv := recoveryFake(t, 1)
	if err := srv.AddItem(client.EagleItem{ID: "R2", Name: "R2", Ext: "heic", Folders: []string{"F1"}}, 0, "", 32, 32, false); err != nil {
		t.Fatal(err)
	}
	// The other library holds an image under the same item ID.
	other := t.TempDir()
	if err := os.CopyFS(other, os.DirFS(srv.LibraryPath)); err != nil {
		t.Fatal(err)
	}
	srv.DamageOnce["R1"] = func(*client.EagleItem) { srv.LibraryPath = other }
	res, _ := describeBatch(t, srv, map[string]string{"retries": "2"})
	if res.StopReason != "library_changed" || len(srv.RecordedChats()) != 1 {
		t.Fatalf("other library was read: %+v chats=%d", res, len(srv.RecordedChats()))
	}
}

func TestModelSettingsAreCheckedBeforeARetry(t *testing.T) {
	srv := recoveryFake(t, 3)
	srv.FailItemOnce["call:0"] = 1
	srv.OnChatStart = func(call int, _ eaglefake.ChatCall) {
		if call == 0 {
			srv.Update(func(s *eaglefake.Server) { s.Models[0].Capabilities = &client.LMCapabilities{Vision: true} })
		}
	}
	res, errs := describeBatch(t, srv, map[string]string{"retries": "2"})
	if errs != 0 || res.Counts.Described != 3 || len(srv.RecordedChats()) != 4 {
		t.Fatalf("restart invalidated the batch: %+v chats=%d", res, len(srv.RecordedChats()))
	}
}

func TestRefusedStorageStopsTheRun(t *testing.T) {
	srv := recoveryFake(t, 8)
	srv.UpdateStatus = 507
	res, _ := describeBatch(t, srv, nil)
	if res.StopReason != "service_failures" || srv.UpdateCalls != 5 {
		t.Fatalf("refused updates did not stop the run: %+v updates=%d", res, srv.UpdateCalls)
	}
}

func TestTextClearedAfterADamagedUpdateStaysClear(t *testing.T) {
	srv := recoveryFake(t, 2)
	srv.LoseTagOnce["R1"] = true
	whileR2Runs(srv, func(i *client.EagleItem) { i.Annotation = "" })
	res, _ := describeBatch(t, srv, nil)
	rec, _ := srv.SnapshotItem("R1")
	if rec.Item.Annotation != "" || rec.UpdateCount != 1 || res.Counts.ConcurrentEdit != 1 {
		t.Fatalf("cleared text came back: %+v item=%+v", res.Counts, rec)
	}
}

func TestMissingModelAfterARestartIsAServiceFailure(t *testing.T) {
	srv := recoveryFake(t, 8)
	srv.FailItemOnce["call:0"] = 1
	srv.OnChatStart = func(call int, _ eaglefake.ChatCall) {
		if call == 0 {
			srv.Update(func(s *eaglefake.Server) { s.Models = nil })
		}
	}
	res, _ := describeBatch(t, srv, map[string]string{"retries": "1"})
	if res.StopReason != "service_failures" || res.Counts.Failed != 1 || res.Counts.Remaining != 7 || len(srv.RecordedChats()) != 1 {
		t.Fatalf("run went on without its model: %+v chats=%d", res, len(srv.RecordedChats()))
	}
}
