package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
	"github.com/HuskerMinion/techo5/echod/pkg/addonapi/serve"
)

// device is the least of a device the daemon's own server needs: a Show in Berlin, in German.
type device struct {
	mu       sync.Mutex
	settings map[string]any
}

func (d *device) Info() addonapi.Device {
	return addonapi.Device{Family: "show", Width: 1280, Height: 800, Language: "de", Version: "test",
		TimeZone: "Europe/Berlin", Clock24: true, TextSize: 100}
}
func (d *device) Settings(string) map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.settings
}
func (d *device) Connected() bool                               { return true }
func (d *device) Quiet() bool                                   { return false }
func (d *device) Say(context.Context, string, string) error     { return nil }
func (d *device) PlaySound(string, string, *addonapi.WAV) error { return nil }
func (d *device) StartTimer(string, string, time.Duration) (string, error) {
	return "", addonapi.Errorf(addonapi.CodeUnavailable, "no timers here")
}
func (d *device) CancelTimer(string, string) bool                          { return false }
func (d *device) Timers(string) []addonapi.Timer                           { return nil }
func (d *device) SetAwake(bool)                                            {}
func (d *device) Fire(string, string, map[string]string) error             { return nil }
func (d *device) SetEntity(string, addonapi.Entity, any) error             { return nil }
func (d *device) Media(string, string, addonapi.MediaPlay) (string, error) { return "", nil }
func (d *device) MediaStatus(string) addonapi.MediaState                   { return addonapi.MediaState{State: "idle"} }

// harness is the add-on running against the daemon's server and a fake OpenTodo.
type harness struct {
	t    *testing.T
	srv  *serve.Server
	logs *syncBuffer
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func start(t *testing.T, settings map[string]any, tweak ...func(*app)) *harness {
	t.Helper()
	// A short folder: a socket's path is limited to about 100 bytes.
	dir, err := os.MkdirTemp("", "t5ot")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	b, err := os.ReadFile("addon.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ID       string             `json:"id"`
		Caps     []string           `json:"capabilities"`
		Settings *addonapi.Settings `json:"settings"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	uid := uint32(os.Getuid())
	if uid == 0 {
		t.Skip("the API refuses root")
	}
	srv := serve.New(dir, &device{settings: settings}, func(u uint32) bool { return u == uid })
	srv.Chown = func(string, int) error { return nil }
	srv.PeerUID = func(net.Conn) (uint32, error) { return uid, nil }
	srv.SetScreen(serve.NopScreen{})
	path, err := srv.Open(serve.Grant{ID: m.ID, UID: uid, Caps: m.Caps, Settings: m.Settings, Levels: []string{"api1", "screen1", "card1"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close(m.ID) })

	h := &harness{t: t, srv: srv, logs: &syncBuffer{}}
	a := newApp(log.New(h.logs, "", 0))
	a.dial = func(ctx context.Context) (*addonapi.Client, error) { return addonapi.Dial(ctx, path) }
	a.undo = 300 * time.Millisecond
	a.retryFirst = 50 * time.Millisecond
	for _, f := range tweak {
		f(a)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		<-done
		if t.Failed() {
			t.Logf("the add-on's log:\n%s", h.logs.String())
		}
	})
	return h
}

// wait is until cond holds, or fails the test.
func (h *harness) wait(what string, cond func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			h.t.Fatalf("waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (h *harness) scene(on string) (serve.Scene, string) {
	sc, ok := h.srv.Scene("techo5-opentodo", on)
	if !ok {
		return sc, ""
	}
	b, _ := json.Marshal(sc.Root)
	if sc.Form != "" {
		return sc, sc.Form + ":" + string(b)
	}
	return sc, string(b)
}

func (h *harness) has(on, words string) func() bool {
	return func() bool { _, s := h.scene(on); return strings.Contains(s, words) }
}

func (h *harness) touch(block string) {
	h.t.Helper()
	sc, _ := h.scene(addonapi.OnPage)
	if !h.srv.Touch("techo5-opentodo", addonapi.OnPage, block, sc.Rev) {
		h.t.Fatalf("the tap on %s was not taken", block)
	}
}

// rowOf is the row index of a task's title on the page.
func (h *harness) rowOf(title string) string {
	h.t.Helper()
	sc, _ := h.scene(addonapi.OnPage)
	var found string
	blocks(sc.Root, func(b addonapi.Block) {
		if found == "" && strings.HasPrefix(b.ID, rowPrefix) && strings.Contains(mustJSON(b), title) {
			found = strings.TrimPrefix(b.ID, rowPrefix)
		}
	})
	if found == "" {
		h.t.Fatalf("no row for %q", title)
	}
	return found
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestAddonMarksDone(t *testing.T) {
	f, ot := fakeServer(t)
	h := start(t, map[string]any{"server": ot.URL, "token": "good", "lists": listsProjects,
		"projects": "Haushalt, Lab", "card": cardCompact})
	h.wait("the page", h.has(addonapi.OnPage, "Müll rausbringen"))
	h.wait("the card", h.has(addonapi.OnCard, `"text":"7 offen"`))
	h.srv.Shown("techo5-opentodo", addonapi.OnPage, true)

	// Done, then Undo within the window: nothing is sent.
	n := h.rowOf("Müll rausbringen")
	before, _ := h.scene(addonapi.OnPage)
	h.touch(donePrefix + n)
	h.wait("the struck row", h.has(addonapi.OnPage, "✓ Müll rausbringen"))
	after, _ := h.scene(addonapi.OnPage)
	if after.Set != before.Set {
		t.Error("the page was set again rather than patched: its list would scroll to the top")
	}
	h.touch(undoPrefix + n)
	h.wait("the row back", func() bool { _, s := h.scene(addonapi.OnPage); return !strings.Contains(s, "✓") })
	time.Sleep(500 * time.Millisecond)
	if got := f.Done(); len(got) != 0 {
		t.Fatalf("sent despite the undo: %v", got)
	}

	// Done, and the window runs out: sent, and the task leaves the page and the card.
	n = h.rowOf("Tomaten gießen")
	h.touch(donePrefix + n)
	h.wait("the task sent", func() bool { return slices.Equal(f.Done(), []string{"t03"}) })
	h.wait("the task gone", func() bool { _, s := h.scene(addonapi.OnPage); return !strings.Contains(s, "Tomaten") })
	h.wait("the card counts it", h.has(addonapi.OnCard, `"text":"6 offen"`))

	// A chip switches the view.
	h.touch("v_p1")
	h.wait("the Lab view", func() bool {
		_, s := h.scene(addonapi.OnPage)
		return strings.Contains(s, `"heading":"Lab"`) && !strings.Contains(s, `"heading":"Heute"`)
	})
}

func TestAddonReadOnly(t *testing.T) {
	f, ot := fakeServer(t)
	h := start(t, map[string]any{"server": ot.URL, "token": "reader", "card": cardLine})
	h.wait("the line card", h.has(addonapi.OnCard, "line:"))
	h.wait("the page", h.has(addonapi.OnPage, "Müll rausbringen"))
	h.srv.Shown("techo5-opentodo", addonapi.OnPage, true)
	h.touch(donePrefix + h.rowOf("Müll rausbringen"))
	h.wait("the failure said", h.has(addonapi.OnPage, "Nur Lese-Token"))
	if _, s := h.scene(addonapi.OnPage); strings.Contains(s, "✓") || !strings.Contains(s, "Müll rausbringen") {
		t.Errorf("the task is not back: %s", s)
	}
	if len(f.Done()) != 0 {
		t.Error("a read token marked a task done")
	}

	// The card swiped away stays away while it says the same. The card is set after the page, so wait
	// for it to count the task again: a swipe before that sees a card that is about to change.
	h.wait("the card back to 7", h.has(addonapi.OnCard, "7 heute"))
	h.srv.DismissCard("techo5-opentodo")
	h.srv.Emit("techo5-opentodo", addonapi.EventSettings, addonapi.Values{Values: map[string]any{
		"server": ot.URL, "token": "reader", "card": cardLine, "repeat": true}})
	time.Sleep(300 * time.Millisecond)
	if _, s := h.scene(addonapi.OnCard); s != "" {
		t.Errorf("the card came back unchanged: %s", s)
	}
	// It comes back when it says something else.
	h.srv.Emit("techo5-opentodo", addonapi.EventSettings, addonapi.Values{Values: map[string]any{
		"server": ot.URL, "token": "reader", "card": cardCompact}})
	h.wait("the card back", h.has(addonapi.OnCard, `"bold":true`))
}

func TestAddonSettingsTest(t *testing.T) {
	_, ot := fakeServer(t)
	h := start(t, map[string]any{"server": ot.URL, "token": "good"})
	h.wait("the page", h.has(addonapi.OnPage, "Heute"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ok, text, err := h.srv.Test(ctx, "techo5-opentodo", map[string]any{"server": ot.URL, "token": ""})
	if err != nil || !ok || text != "OpenTodo 1.4.2, angemeldet als Anna" {
		t.Errorf("test: %v %q %v", ok, text, err)
	}
	ok, text, err = h.srv.Test(ctx, "techo5-opentodo", map[string]any{"server": "http://127.0.0.1:1", "token": "x"})
	if err != nil || ok || text != "OpenTodo nicht erreichbar" {
		t.Errorf("test: %v %q %v", ok, text, err)
	}
}

func TestAddonNotConfigured(t *testing.T) {
	h := start(t, nil)
	h.wait("the page", h.has(addonapi.OnPage, "Einrichtungsseite"))
	if _, s := h.scene(addonapi.OnCard); s != "" {
		t.Errorf("a card without settings: %s", s)
	}
}

func TestAddonReconnects(t *testing.T) {
	_, ot := fakeServer(t)
	h := start(t, map[string]any{"server": ot.URL, "token": "good", "card": cardLine})
	h.wait("the page", h.has(addonapi.OnPage, "Heute"))
	// The daemon restarts: its socket goes and comes back, and the add-on sets its scenes again.
	b, _ := os.ReadFile("addon.json")
	var m struct {
		Caps     []string           `json:"capabilities"`
		Settings *addonapi.Settings `json:"settings"`
	}
	json.Unmarshal(b, &m)
	uid := uint32(os.Getuid())
	if _, err := h.srv.Open(serve.Grant{ID: "techo5-opentodo", UID: uid, Caps: m.Caps, Settings: m.Settings,
		Levels: []string{"api1", "screen1", "card1"}}); err != nil {
		t.Fatal(err)
	}
	if _, s := h.scene(addonapi.OnPage); s != "" {
		t.Fatal("the page outlived its connection")
	}
	h.wait("the page again", h.has(addonapi.OnPage, "Heute"))
	h.wait("the card again", h.has(addonapi.OnCard, "line:"))
}

func TestAddonPollsOnlyWhenShown(t *testing.T) {
	f, _ := fakeServer(t)
	var rounds atomic.Int32
	ot := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/tasks" {
			rounds.Add(1)
		}
		f.ServeHTTP(w, r)
	}))
	t.Cleanup(ot.Close)
	h := start(t, map[string]any{"server": ot.URL, "token": "good"}, func(a *app) { a.poll = 100 * time.Millisecond })
	h.wait("the page", h.has(addonapi.OnPage, "Müll rausbringen"))

	// No card and the page not shown: nothing shows a newer list, so there is no round after the first.
	time.Sleep(500 * time.Millisecond)
	if n := rounds.Load(); n != 1 {
		t.Fatalf("%d rounds with nothing shown, want 1", n)
	}
	// Shown: it asks again, and keeps asking while it is shown.
	h.srv.Shown("techo5-opentodo", addonapi.OnPage, true)
	h.wait("rounds while shown", func() bool { return rounds.Load() >= 4 })
	// Hidden again: at most the round already planned.
	h.srv.Shown("techo5-opentodo", addonapi.OnPage, false)
	time.Sleep(200 * time.Millisecond)
	n := rounds.Load()
	time.Sleep(500 * time.Millisecond)
	if m := rounds.Load(); m != n {
		t.Errorf("%d more rounds after the page was hidden", m-n)
	}
	// A card asks for rounds of its own.
	h.srv.Emit("techo5-opentodo", addonapi.EventSettings, addonapi.Values{Values: map[string]any{
		"server": ot.URL, "token": "good", "card": cardCompact}})
	h.wait("rounds for the card", func() bool { return rounds.Load() >= n+3 })
}
