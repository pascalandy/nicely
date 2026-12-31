// Package eaglefake provides faithful local HTTP fakes for Eagle 4 Web API v2
// and LM Studio REST API v1 for offline testing and verification.
package eaglefake

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/pascalandy/nicely/providers/eagle/client"
)

// ItemRecord stores mutable state for one fake Eagle item.
type ItemRecord struct {
	Item        client.EagleItem
	Star        int
	URL         string
	UpdateCount int
}

// ChatCall records one received POST /api/v1/chat request.
type ChatCall struct {
	Model           string
	SystemPrompt    string
	Reasoning       string
	Store           *bool
	MaxOutputTokens int
	DataURL         string
	DecodedWidth    int
	DecodedHeight   int
}

// Server serves faithful Eagle 4 V2 and LM Studio V1 endpoints over loopback.
type Server struct {
	EagleServer *httptest.Server
	LMServer    *httptest.Server
	LibraryPath string

	mu                     sync.Mutex
	Folders                []client.EagleFolder
	Items                  map[string]*ItemRecord
	ItemOrder              []string
	Models                 []client.LMModel
	EagleToken             string
	LMToken                string
	FolderError            string
	FailFolderOnce         int
	FailItemOnce           map[string]int
	FailItemPermanent      map[string]string
	HangItem               map[string]time.Duration
	LeakThinkItem          map[string]bool
	UnclosedThinkItem      map[string]bool
	TruncateItem           map[string]bool
	FailUpdateOnce         map[string]int
	DropUpdateResponseOnce map[string]bool
	HangEagle              map[string]time.Duration
	HangLMModels           time.Duration
	FailThumbStatus        int
	MalformedItemGet       map[string]string
	OnChatStart            func(callIndex int, call ChatCall)
	OnBeforeUpdate         func(itemID string, rec *ItemRecord)
	ChatCalls              []ChatCall
	UpdateCalls            int
	LastGetFieldsBugHit    bool
	// RejectEagle and RejectLM make the next N requests to a service return 503.
	RejectEagle int
	RejectLM    int
	// LoseTagOnce acknowledges an update but saves the item without its last tag.
	LoseTagOnce map[string]bool
	// UpdateStatus answers every update with this status, without saving it.
	UpdateStatus int
	// DamageOnce acknowledges an update, then changes what was really saved.
	DamageOnce map[string]func(*client.EagleItem)
}

// New creates a running pair of Eagle V2 and LM Studio V1 fake HTTP servers.
func New(libraryPath string) *Server {
	s := &Server{
		LibraryPath:            libraryPath,
		Items:                  map[string]*ItemRecord{},
		FailItemOnce:           map[string]int{},
		FailItemPermanent:      map[string]string{},
		HangItem:               map[string]time.Duration{},
		LeakThinkItem:          map[string]bool{},
		UnclosedThinkItem:      map[string]bool{},
		TruncateItem:           map[string]bool{},
		FailUpdateOnce:         map[string]int{},
		DropUpdateResponseOnce: map[string]bool{},
		HangEagle:              map[string]time.Duration{},
		MalformedItemGet:       map[string]string{},
		LoseTagOnce:            map[string]bool{},
		DamageOnce:             map[string]func(*client.EagleItem){},
		Models: []client.LMModel{{
			Key:              "qwen/qwen4-35b-a3b",
			MaxContextLength: 262144,
			LoadedInstances: []client.LMModelInstance{{
				ID: "qwen/qwen4-35b-a3b",
			}},
			Capabilities: &client.LMCapabilities{
				Vision: true,
				Reasoning: &client.LMReasoning{
					AllowedOptions: []string{"off", "low", "high", "xhigh", "on"},
					Default:        "high",
				},
			},
		}},
	}
	s.EagleServer = httptest.NewServer(http.HandlerFunc(s.handleEagle))
	s.LMServer = httptest.NewServer(http.HandlerFunc(s.handleLM))
	return s
}

// Close shuts down both fake HTTP servers.
func (s *Server) Close() {
	s.EagleServer.Close()
	s.LMServer.Close()
}

// AddItem registers an item in the fake Eagle library and optionally creates its image file.
func (s *Server) AddItem(item client.EagleItem, star int, sourceURL string, width, height int, createThumbOnly bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.Tags == nil {
		item.Tags = []string{}
	}
	if item.Folders == nil {
		item.Folders = []string{}
	}
	s.Items[item.ID] = &ItemRecord{
		Item: item,
		Star: star,
		URL:  sourceURL,
	}
	s.ItemOrder = append(s.ItemOrder, item.ID)

	if s.LibraryPath == "" || width <= 0 || height <= 0 {
		return nil
	}
	infoDir := filepath.Join(s.LibraryPath, "images", item.ID+".info")
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		return err
	}
	pngBytes, err := makeSamplePNG(width, height)
	if err != nil {
		return err
	}
	if createThumbOnly {
		if err := os.WriteFile(filepath.Join(infoDir, item.Name+"."+item.Ext), []byte("FAKE-RAW-CONTAINER"), 0o600); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(infoDir, item.Name+"_thumbnail.png"), pngBytes, 0o600)
	}
	return os.WriteFile(filepath.Join(infoDir, item.Name+"."+item.Ext), pngBytes, 0o600)
}

// MutateItem applies fn to one stored item under the server mutex.
func (s *Server) MutateItem(id string, fn func(*ItemRecord)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.Items[id]; ok {
		fn(rec)
	}
}

// ClearFaults resets all Eagle and LM Studio fault maps, OnChatStart, and OnBeforeUpdate.
func (s *Server) ClearFaults() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.FailFolderOnce = 0
	s.FailItemOnce = map[string]int{}
	s.FailItemPermanent = map[string]string{}
	s.HangItem = map[string]time.Duration{}
	s.LeakThinkItem = map[string]bool{}
	s.UnclosedThinkItem = map[string]bool{}
	s.TruncateItem = map[string]bool{}
	s.FailUpdateOnce = map[string]int{}
	s.DropUpdateResponseOnce = map[string]bool{}
	s.HangEagle = map[string]time.Duration{}
	s.HangLMModels = 0
	s.FailThumbStatus = 0
	s.MalformedItemGet = map[string]string{}
	s.RejectEagle = 0
	s.UpdateStatus = 0
	s.RejectLM = 0
	s.LoseTagOnce = map[string]bool{}
	s.DamageOnce = map[string]func(*client.EagleItem){}
	s.OnChatStart = nil
	s.OnBeforeUpdate = nil
}

// Update applies fn to the server state under its mutex, for faults that start mid-run.
func (s *Server) Update(fn func(*Server)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s)
}

// rejected consumes one injected outage response, if any is left.
func (s *Server) rejected(left *int, w http.ResponseWriter) bool {
	s.mu.Lock()
	down := *left > 0
	if down {
		*left--
	}
	s.mu.Unlock()
	if down {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "message": "service restarting"})
	}
	return down
}

// SnapshotItem returns a copy of one item record for assertions.
func (s *Server) SnapshotItem(id string) (ItemRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.Items[id]
	if !ok {
		return ItemRecord{}, false
	}
	cp := *rec
	cp.Item.Tags = slices.Clone(rec.Item.Tags)
	cp.Item.Folders = slices.Clone(rec.Item.Folders)
	return cp, true
}

// RecordedChats returns a snapshot of every POST /api/v1/chat call received.
func (s *Server) RecordedChats() []ChatCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.ChatCalls)
}
