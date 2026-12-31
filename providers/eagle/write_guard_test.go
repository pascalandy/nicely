package eagle

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
)

func TestSameItemIDInAnotherLibraryIsNotWritten(t *testing.T) {
	srv := recoveryFake(t, 1)
	srv.OnChatStart = func(int, eaglefake.ChatCall) {
		srv.Update(func(s *eaglefake.Server) { s.LibraryPath += "-other" })
	}
	res, _ := describeBatch(t, srv, map[string]string{"item-attempts": "2"})
	rec, _ := srv.SnapshotItem("R1")
	if rec.UpdateCount != 0 || res.StopReason != "library_changed" {
		t.Fatalf("other library was written %d times: %+v", rec.UpdateCount, res)
	}
}

func TestUserTextEqualToTheModelTextStaysUntouched(t *testing.T) {
	srv := recoveryFake(t, 1)
	const typed = "  Une photographie montrant un sujet net (appel 1, 32x32). Texte visible : \"DEMO\".\n"
	srv.OnChatStart = func(int, eaglefake.ChatCall) {
		srv.MutateItem("R1", func(r *eaglefake.ItemRecord) { r.Item.Annotation = typed })
	}
	res, _ := describeBatch(t, srv, nil)
	rec, _ := srv.SnapshotItem("R1")
	if res.Counts.ConcurrentEdit != 1 || rec.UpdateCount != 0 || rec.Item.Annotation != typed {
		t.Fatalf("user text was claimed: %+v item=%+v", res.Counts, rec)
	}
}

func TestPartlySavedUpdateIsWrittenAgain(t *testing.T) {
	for _, tc := range []struct {
		name string
		lose func(*client.EagleItem)
	}{
		{"text", func(i *client.EagleItem) { i.Annotation = "" }},
		{"earlier tag", func(i *client.EagleItem) { i.Tags = []string{"ai-described"} }},
	} {
		for _, retries := range []string{"0", "2"} {
			t.Run(tc.name+" with retries "+retries, func(t *testing.T) {
				srv := recoveryFake(t, 2)
				srv.DamageOnce["R1"] = tc.lose
				res, errs := describeBatch(t, srv, map[string]string{"retries": retries})
				if errs != 0 || res.Counts.Described != 2 || len(srv.RecordedChats()) != 2 {
					t.Fatalf("partial update was not repaired: %+v", res)
				}
				rec, _ := srv.SnapshotItem("R1")
				slices.Sort(rec.Item.Tags)
				if !slices.Equal(rec.Item.Tags, []string{"ai-described", "keep"}) || rec.Item.Annotation == "" {
					t.Errorf("saved item is incomplete: %+v", rec.Item)
				}
			})
		}
	}
}

func TestStartedWriteIsFinishedWhenEveryOtherItemFails(t *testing.T) {
	srv := recoveryFake(t, 7)
	srv.LoseTagOnce["R1"] = true
	srv.OnChatStart = func(call int, _ eaglefake.ChatCall) {
		if call == 0 {
			srv.Update(func(s *eaglefake.Server) {
				for i := 1; i < 50; i++ {
					s.TruncateItem[fmt.Sprintf("call:%d", i)] = true
				}
			})
		}
	}
	res, _ := describeBatch(t, srv, nil)
	if res.Counts.Described != 1 || res.Counts.Failed != 6 || len(srv.RecordedChats()) != 7 {
		t.Fatalf("marker repair was abandoned: %+v chats=%d", res.Counts, len(srv.RecordedChats()))
	}
	requireAllTagged(t, srv, 1)
}

func TestOverallDeadlineIsNotAnItemFailure(t *testing.T) {
	for _, stage := range []string{"infer", "write"} {
		t.Run(stage, func(t *testing.T) {
			srv := recoveryFake(t, 1)
			if stage == "infer" {
				srv.HangItem["any"] = 5 * time.Second
			} else {
				srv.HangEagle["/api/v2/item/update"] = 5 * time.Second
			}
			res, _ := describeBatch(t, srv, map[string]string{"timeout": "500ms", "item-attempts": "1"})
			if res.StopReason != "deadline" || res.Counts.Failed != 0 || res.Counts.Remaining != 1 {
				t.Fatalf("deadline was misreported: %+v", res)
			}
		})
	}
}

func TestReasoningFollowsARestartedModel(t *testing.T) {
	srv := recoveryFake(t, 3)
	srv.OnChatStart = func(call int, _ eaglefake.ChatCall) {
		if call == 0 {
			srv.Update(func(s *eaglefake.Server) {
				s.RejectLM = 1
				s.Models[0].Capabilities = &client.LMCapabilities{Vision: true}
			})
		}
	}
	res, errs := describeBatch(t, srv, nil)
	if errs != 0 || res.Counts.Described != 3 || res.Reasoning != "" {
		t.Fatalf("run kept a setting the model no longer offers: %+v", res)
	}
}

func TestTimeoutsShareOneRequestBudget(t *testing.T) {
	srv := recoveryFake(t, 1)
	srv.HangItem["any"] = 5 * time.Second
	res, _ := describeBatch(t, srv, map[string]string{"retries": "2", "request-timeout": "150ms"})
	if got := len(srv.RecordedChats()); got != 5 || res.Counts.Failed != 1 || res.StoppedEarly {
		t.Fatalf("inference requests = %d, want 5: %+v", got, res)
	}
}

func TestStopDetailNamesTheServiceThatStayedDown(t *testing.T) {
	srv := recoveryFake(t, 2)
	srv.FailItemOnce["call:0"] = 1
	srv.OnChatStart = func(int, eaglefake.ChatCall) {
		srv.Update(func(s *eaglefake.Server) { s.EagleToken = "rotated" })
	}
	res, _ := describeBatch(t, srv, nil)
	if res.StopReason != "service_failures" || !strings.Contains(res.StopDetail, "eagle unreachable") {
		t.Fatalf("stop detail hides the cause: %+v", res)
	}
}
