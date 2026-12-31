package eagle

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/pascalandy/nicely/sdk/provider"
)

func recoveryFake(t *testing.T, n int) *eaglefake.Server {
	t.Helper()
	isolateEnv(t)
	srv := eaglefake.New(t.TempDir())
	t.Cleanup(srv.Close)
	srv.Folders = []client.EagleFolder{{ID: "F1", Name: "Batch"}}
	for i := range n {
		id := fmt.Sprintf("R%d", i+1)
		if err := srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Tags: []string{"keep"}, Folders: []string{"F1"}}, 0, "", 32, 32, false); err != nil {
			t.Fatal(err)
		}
	}
	return srv
}

func describeBatch(t *testing.T, srv *eaglefake.Server, extra map[string]string) (batch.RunResult, int) {
	t.Helper()
	flags := map[string]string{
		"folder": "Batch", "tag": "ai-described", "model": "qwen/qwen4-35b-a3b",
		"retries": "0", "recovery-wait": "1ms",
		"eagle-url": srv.EagleServer.URL, "lm-url": srv.LMServer.URL,
	}
	maps.Copy(flags, extra)
	out := handleDescribe(t.Context(), provider.Call{Path: "eagle describe", Flags: flags, JSON: true, Printer: testPrinter(t)})
	res, ok := out.Data.(batch.RunResult)
	if !ok {
		t.Fatalf("no run result: %+v", out.Errors)
	}
	return res, len(out.Errors)
}

func requireAllTagged(t *testing.T, srv *eaglefake.Server, n int) {
	t.Helper()
	for i := range n {
		id := fmt.Sprintf("R%d", i+1)
		rec, _ := srv.SnapshotItem(id)
		if !slices.Equal(rec.Item.Tags, []string{"keep", "ai-described"}) || rec.Item.Annotation == "" {
			t.Errorf("%s: tags %v, annotation %q", id, rec.Item.Tags, rec.Item.Annotation)
		}
	}
}

func TestRunSurvivesServiceOutage(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault func(*eaglefake.Server)
		chats int
	}{
		// The rejected chat never reaches the model, so each item is inferred once.
		{"LM Studio", func(s *eaglefake.Server) { s.RejectLM = 3 }, 4},
		// The description made before Eagle went away is reused.
		{"Eagle", func(s *eaglefake.Server) { s.RejectEagle = 3 }, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := recoveryFake(t, 4)
			srv.OnChatStart = func(call int, _ eaglefake.ChatCall) {
				if call == 1 {
					srv.Update(tc.fault)
				}
			}
			res, errs := describeBatch(t, srv, nil)
			if errs != 0 || res.StoppedEarly || res.Counts.Described != 4 || res.Counts.Failed != 0 || res.Counts.Remaining != 0 {
				t.Fatalf("run did not recover: %+v", res)
			}
			if got := len(srv.RecordedChats()); got != tc.chats {
				t.Errorf("chats = %d, want %d", got, tc.chats)
			}
			requireAllTagged(t, srv, 4)
		})
	}
}

func TestLastingOutageStopsAfterFiveFailuresAndResumes(t *testing.T) {
	srv := recoveryFake(t, 8)
	srv.OnChatStart = func(call int, _ eaglefake.ChatCall) {
		if call == 1 {
			srv.Update(func(s *eaglefake.Server) { s.RejectLM = 1000 })
		}
	}
	res, errs := describeBatch(t, srv, nil)
	if errs != 1 || !res.StoppedEarly || res.StopReason != "service_failures" {
		t.Fatalf("lasting outage did not stop the run: %+v", res)
	}
	if res.Counts.Described != 2 || res.Counts.Failed != 1 || res.Counts.Remaining != 5 {
		t.Fatalf("unexpected counts: %+v", res.Counts)
	}
	srv.Update(func(s *eaglefake.Server) {
		// One failed chat and four failed checks make five consecutive failures.
		if used := 1000 - s.RejectLM; used != 5 {
			t.Errorf("requests during the outage = %d, want 5", used)
		}
	})
	srv.ClearFaults()
	res, errs = describeBatch(t, srv, nil)
	if errs != 0 || res.Counts.Described != 6 || res.Counts.AlreadyTagged != 2 {
		t.Fatalf("rerun did not finish the batch: %+v", res)
	}
	requireAllTagged(t, srv, 8)
}

func TestFailedItemIsTriedFiveTimesAfterTheOthers(t *testing.T) {
	srv := recoveryFake(t, 3)
	for _, call := range []int{0, 3, 4, 5} {
		srv.TruncateItem[fmt.Sprintf("call:%d", call)] = true
	}
	res, errs := describeBatch(t, srv, nil)
	if errs != 0 || res.Counts.Described != 3 || len(srv.RecordedChats()) != 7 {
		t.Fatalf("fifth attempt did not settle the item: %+v chats=%d", res, len(srv.RecordedChats()))
	}
	requireAllTagged(t, srv, 3)

	srv = recoveryFake(t, 3)
	for _, call := range []int{0, 3, 4, 5, 6} {
		srv.TruncateItem[fmt.Sprintf("call:%d", call)] = true
	}
	res, errs = describeBatch(t, srv, nil)
	if errs != 1 || res.Counts.Described != 2 || res.Counts.Failed != 1 || len(res.Failures) != 1 || len(srv.RecordedChats()) != 7 {
		t.Fatalf("item was not given up after five attempts: %+v chats=%d", res, len(srv.RecordedChats()))
	}
}

func TestSettingThatFailsEveryItemIsNotRepeated(t *testing.T) {
	srv := recoveryFake(t, 8)
	srv.TruncateItem["any"] = true
	res, _ := describeBatch(t, srv, nil)
	if res.Counts.Failed != 8 || len(srv.RecordedChats()) != 8 {
		t.Fatalf("hopeless batch was repeated: %+v chats=%d", res.Counts, len(srv.RecordedChats()))
	}
}

func TestLostTagIsWrittenAgain(t *testing.T) {
	for _, tc := range []struct {
		name, retries, annotation string
		flags                     map[string]string
		described, replaced       int
	}{
		{"within the write", "2", "", nil, 2, 0},
		{"on a later attempt", "0", "", nil, 2, 0},
		{"while replacing", "0", "Old text", map[string]string{"replace-existing": "true", "force": "true"}, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := recoveryFake(t, 2)
			for _, id := range []string{"R1", "R2"} {
				srv.MutateItem(id, func(r *eaglefake.ItemRecord) { r.Item.Annotation = tc.annotation })
			}
			srv.LoseTagOnce["R1"] = true
			flags := map[string]string{"retries": tc.retries}
			maps.Copy(flags, tc.flags)
			res, errs := describeBatch(t, srv, flags)
			if errs != 0 || res.Counts.Described != tc.described || res.Counts.Replaced != tc.replaced || res.Counts.ConcurrentEdit != 0 {
				t.Fatalf("lost tag was not repaired: %+v", res)
			}
			if got := len(srv.RecordedChats()); got != 2 {
				t.Errorf("repair repeated inference: chats = %d, want 2", got)
			}
			requireAllTagged(t, srv, 2)
		})
	}
}

func TestLibrarySwitchPausesThenStops(t *testing.T) {
	srv := recoveryFake(t, 8)
	items := srv.Items
	srv.OnChatStart = func(call int, _ eaglefake.ChatCall) {
		if call == 1 {
			srv.Update(func(s *eaglefake.Server) {
				s.LibraryPath += "-other"
				s.Items = map[string]*eaglefake.ItemRecord{}
				s.ItemOrder = nil
			})
		}
	}
	res, _ := describeBatch(t, srv, nil)
	if !res.StoppedEarly || res.StopReason != "library_changed" || res.Counts.Described != 1 || res.Counts.Remaining != 6 {
		t.Fatalf("library switch was not detected: %+v", res)
	}
	if got := len(srv.RecordedChats()); got != 2 {
		t.Errorf("run kept describing for the wrong library: chats = %d, want 2", got)
	}
	for id, rec := range items {
		if id != "R1" && rec.UpdateCount != 0 {
			t.Errorf("%s was written", id)
		}
	}
}
