package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/providers/eagle/eaglefake"
	"github.com/rogpeppe/go-internal/testscript"
)

var (
	eagleFakeMu      sync.Mutex
	eagleFakeServers = map[string]*eaglefake.Server{}
)

// cmdEagleFake starts an in-process faithful Eagle 4 V2 + LM Studio V1 fake
// server for the named testscript scenario and exports EAGLE_URL and LM_URL.
func cmdEagleFake(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 1 {
		ts.Fatalf("usage: eaglefake <basic|faults|interrupt|outage|thousands>")
	}
	work := ts.Getenv("WORK")
	libDir := filepath.Join(work, "demo.library")
	srv := eaglefake.New(libDir)
	ts.Defer(func() {
		eagleFakeMu.Lock()
		delete(eagleFakeServers, work)
		eagleFakeMu.Unlock()
		srv.Close()
	})
	switch args[0] {
	case "basic":
		populateBasicFake(ts, srv)
	case "faults":
		populateFaultsFake(ts, srv)
	case "interrupt":
		populateInterruptFake(ts, srv, work)
	case "outage":
		populateOutageFake(ts, srv)
	case "thousands":
		populateThousandsFake(ts, srv, libDir)
	default:
		ts.Fatalf("eaglefake: unknown preset %q", args[0])
	}
	eagleFakeMu.Lock()
	eagleFakeServers[work] = srv
	eagleFakeMu.Unlock()
	ts.Setenv("EAGLE_URL", srv.EagleServer.URL)
	ts.Setenv("LM_URL", srv.LMServer.URL)
}

func currentEagleFake(ts *testscript.TestScript) *eaglefake.Server {
	eagleFakeMu.Lock()
	defer eagleFakeMu.Unlock()
	srv, ok := eagleFakeServers[ts.Getenv("WORK")]
	if !ok {
		ts.Fatalf("eaglefake server not started in this scenario")
	}
	return srv
}

// cmdEagleClearFaults clears injected faults or signal blocks before a resume call.
func cmdEagleClearFaults(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 0 {
		ts.Fatalf("usage: eagleclearfaults")
	}
	currentEagleFake(ts).ClearFaults()
}

// cmdEagleCheck asserts live state on the in-process fake Eagle/LM Studio servers.
func cmdEagleCheck(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 1 {
		ts.Fatalf("usage: eaglecheck <no-get-bug|chats N|updates N|tagged ID TAG|not-tagged ID TAG|annotation ID SUBSTR|annotation-eq ID TEXT|tags-eq ID CSV>")
	}
	srv := currentEagleFake(ts)
	switch args[0] {
	case "no-get-bug":
		if srv.LastGetFieldsBugHit {
			ts.Fatalf("Eagle GET /api/v2/item/get?fields bug was triggered")
		}
	case "chats":
		want, err := strconv.Atoi(args[1])
		ts.Check(err)
		got := len(srv.RecordedChats())
		if got != want {
			ts.Fatalf("LM Studio chat calls = %d, want %d", got, want)
		}
	case "updates":
		want, err := strconv.Atoi(args[1])
		ts.Check(err)
		if srv.UpdateCalls != want {
			ts.Fatalf("Eagle update calls = %d, want %d", srv.UpdateCalls, want)
		}
	case "tagged":
		rec, ok := srv.SnapshotItem(args[1])
		if !ok || !slices.Contains(rec.Item.Tags, args[2]) {
			ts.Fatalf("item %s missing tag %q: %+v", args[1], args[2], rec.Item.Tags)
		}
	case "not-tagged":
		rec, ok := srv.SnapshotItem(args[1])
		if !ok || slices.Contains(rec.Item.Tags, args[2]) {
			ts.Fatalf("item %s unexpectedly has tag %q: %+v", args[1], args[2], rec.Item.Tags)
		}
	case "annotation":
		rec, ok := srv.SnapshotItem(args[1])
		if !ok || !strings.Contains(rec.Item.Annotation, args[2]) {
			ts.Fatalf("item %s annotation %q lacks %q", args[1], rec.Item.Annotation, args[2])
		}
	case "annotation-eq":
		rec, ok := srv.SnapshotItem(args[1])
		if !ok || rec.Item.Annotation != args[2] {
			ts.Fatalf("item %s annotation = %q, want %q", args[1], rec.Item.Annotation, args[2])
		}
	case "tags-eq":
		rec, ok := srv.SnapshotItem(args[1])
		var want []string
		if args[2] != "" {
			want = strings.Split(args[2], ",")
		}
		if !ok || !slices.Equal(rec.Item.Tags, want) {
			ts.Fatalf("item %s tags = %v, want %v", args[1], rec.Item.Tags, want)
		}
	default:
		ts.Fatalf("eaglecheck: unknown assertion %q", args[0])
	}
}

func populateBasicFake(ts *testscript.TestScript, srv *eaglefake.Server) {
	srv.Folders = []client.EagleFolder{
		{
			ID: "F_PHOTOS", Name: "Photos", ImageCount: 3, DescendantImageCount: 5,
			Children: []client.EagleFolder{
				{ID: "F_TRIPS_1", Name: "Trips", ImageCount: 2, DescendantImageCount: 2},
			},
		},
		{
			ID: "F_ARCHIVE", Name: "Archive", ImageCount: 0, DescendantImageCount: 1,
			Children: []client.EagleFolder{
				{ID: "F_TRIPS_2", Name: "Trips", ImageCount: 1, DescendantImageCount: 1},
			},
		},
	}
	ts.Check(srv.AddItem(client.EagleItem{ID: "IMG1", Name: "alpha", Ext: "png", Tags: []string{"family", "keep"}, Folders: []string{"F_PHOTOS"}}, 5, "https://example.com/1", 1600, 800, false))
	ts.Check(srv.AddItem(client.EagleItem{ID: "IMG2", Name: "beta", Ext: "png", Annotation: "Keep this original note.", Tags: []string{"keep"}, Folders: []string{"F_PHOTOS"}}, 4, "", 64, 64, false))
	ts.Check(srv.AddItem(client.EagleItem{ID: "IMG3", Name: "gamma", Ext: "png", Annotation: "Already tagged.", Tags: []string{"keep", "ai-described"}, Folders: []string{"F_PHOTOS"}}, 3, "", 64, 64, false))
	ts.Check(srv.AddItem(client.EagleItem{ID: "IMG4", Name: "subphoto", Ext: "heic", Folders: []string{"F_TRIPS_1"}}, 0, "", 64, 64, true))
	ts.Check(srv.AddItem(client.EagleItem{ID: "IMG5", Name: "shared", Ext: "png", Folders: []string{"F_PHOTOS", "F_TRIPS_1"}}, 0, "", 64, 64, false))
	ts.Check(srv.AddItem(client.EagleItem{ID: "VID1", Name: "movie", Ext: "mp4", Folders: []string{"F_PHOTOS"}}, 0, "", 0, 0, false))

	srv.OnChatStart = func(callIndex int, _ eaglefake.ChatCall) {
		if callIndex == 0 {
			srv.MutateItem("IMG1", func(rec *eaglefake.ItemRecord) {
				if !slices.Contains(rec.Item.Tags, "concurrent-tag") {
					rec.Item.Tags = append(rec.Item.Tags, "concurrent-tag")
				}
			})
		}
	}
}

func populateFaultsFake(ts *testscript.TestScript, srv *eaglefake.Server) {
	srv.Folders = []client.EagleFolder{
		{ID: "F_FAULTS", Name: "FaultBatch", ImageCount: 5, DescendantImageCount: 5},
		{ID: "F_BADIMG", Name: "UnreadableBatch", ImageCount: 6, DescendantImageCount: 6},
	}
	for _, id := range []string{"B1", "B2", "B3", "B4", "B5"} {
		ts.Check(srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F_FAULTS"}}, 0, "", 32, 32, false))
	}
	for _, id := range []string{"U1", "U2", "U3", "U4", "U5"} {
		ts.Check(srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "heic", NoThumbnail: true, Folders: []string{"F_BADIMG"}}, 0, "", 0, 0, false))
	}
	ts.Check(srv.AddItem(client.EagleItem{ID: "GOOD1", Name: "good", Ext: "png", Folders: []string{"F_BADIMG"}}, 0, "", 32, 32, false))
	// B1 hits transient 503 on call:0 then succeeds on retry call:1.
	// B2 hangs on call:2 and retry call:3 past 80ms request-timeout.
	// B3 hits permanent 400 on call:4.
	// B4 and B5 succeed on call:5 and call:6.
	srv.FailItemOnce["call:0"] = 1
	srv.HangItem["call:2"] = 500 * time.Millisecond
	srv.HangItem["call:3"] = 500 * time.Millisecond
	srv.FailItemPermanent["call:4"] = "permanent model decode error"
}

func populateInterruptFake(ts *testscript.TestScript, srv *eaglefake.Server, work string) {
	srv.Folders = []client.EagleFolder{{ID: "F_INT", Name: "InterruptBatch", ImageCount: 5, DescendantImageCount: 5}}
	for _, id := range []string{"C1", "C2", "C3", "C4", "C5"} {
		ts.Check(srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F_INT"}}, 0, "", 32, 32, false))
	}
	srv.HangItem["call:2"] = 30 * time.Second
	srv.OnChatStart = func(callIndex int, _ eaglefake.ChatCall) {
		if callIndex == 2 {
			_ = os.WriteFile(filepath.Join(work, "item3.started"), []byte("ready\n"), 0o600)
		}
	}
}

// populateOutageFake loses LM Studio during the second item, then Eagle during the
// fourth, for longer than the per-request retries last.
func populateOutageFake(ts *testscript.TestScript, srv *eaglefake.Server) {
	srv.Folders = []client.EagleFolder{{ID: "F_OUT", Name: "OutageBatch", ImageCount: 5, DescendantImageCount: 5}}
	for _, id := range []string{"O1", "O2", "O3", "O4", "O5"} {
		ts.Check(srv.AddItem(client.EagleItem{ID: id, Name: id, Ext: "png", Tags: []string{"keep"}, Folders: []string{"F_OUT"}}, 0, "", 32, 32, false))
	}
	srv.HangItem["call:1"] = 30 * time.Second
	srv.OnChatStart = func(callIndex int, _ eaglefake.ChatCall) {
		switch callIndex {
		case 1:
			srv.Update(func(s *eaglefake.Server) { s.RejectLM = 3 })
		case 3:
			srv.Update(func(s *eaglefake.Server) { s.RejectEagle = 4 })
		}
	}
}

func populateThousandsFake(ts *testscript.TestScript, srv *eaglefake.Server, libDir string) {
	srv.Folders = []client.EagleFolder{{ID: "F_BIG", Name: "Massive", ImageCount: 2050, DescendantImageCount: 2050}}
	tmp := eaglefake.New(filepath.Join(libDir, ".seed"))
	ts.Check(tmp.AddItem(client.EagleItem{ID: "SEED", Name: "seed", Ext: "png"}, 0, "", 16, 16, false))
	raw, err := os.ReadFile(filepath.Join(tmp.LibraryPath, "images", "SEED.info", "seed.png"))
	tmp.Close()
	ts.Check(err)
	ts.Check(os.RemoveAll(filepath.Join(libDir, ".seed")))

	for i := range 2050 {
		id := fmt.Sprintf("M%04d", i)
		item := client.EagleItem{ID: id, Name: id, Ext: "png", Folders: []string{"F_BIG"}}
		switch {
		case i < 30:
			item.Annotation = "Previously done"
			item.Tags = []string{"ai-described"}
		case i < 50:
			item.Annotation = "Existing manual description"
		}
		ts.Check(srv.AddItem(item, 0, "", 0, 0, false))
		infoDir := filepath.Join(libDir, "images", id+".info")
		ts.Check(os.MkdirAll(infoDir, 0o700))
		ts.Check(os.WriteFile(filepath.Join(infoDir, id+".png"), raw, 0o600))
	}
}
