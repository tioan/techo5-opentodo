package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// How often the add-on asks OpenTodo, and how it backs off.
const (
	pollEvery   = 2 * time.Minute
	pollMax     = 10 * time.Minute
	shownFresh  = 15 * time.Second // a page shown within this of the last round asks again only then
	fetchWithin = 30 * time.Second
	sendWithin  = time.Minute     // a task with many subtasks is as many requests
	testWithin  = 8 * time.Second // the device waits 10 for the answer
	callWithin  = 5 * time.Second // one request to the daemon
	undoWindow  = 5 * time.Second
	dialFirst   = time.Second
	dialMax     = 30 * time.Second
	flushWithin = 3 * time.Second // marking done what waited, as the add-on is stopped
)

// mark is a task being marked done: seq tells one tap from the next on the same task. cl is the
// server the task was shown from, taken at the tap: the settings may change before it is sent, and it
// must not go to another one.
type mark struct {
	state marking
	seq   int
	timer *time.Timer
	cl    *otClient

	cascade bool // its open subtasks complete with it
}

type fetchResult struct {
	gen  int
	snap *snapshot
	err  error
}

type expiry struct {
	id  string
	seq int
}

type completion struct {
	id   string
	seq  int
	open bool // the task stays open: a recurring one, moved to its next date
	err  error
}

// app is the add-on: one loop owns all of this; the goroutines it starts (dialing, asking the server,
// marking done) report back on its channels.
type app struct {
	log        *log.Logger
	dial       func(context.Context) (*addonapi.Client, error)
	client     func(base, token string) *otClient
	now        func() time.Time
	undo       time.Duration
	poll       time.Duration
	language   string // set to show the page in this language whatever the device's is
	retryFirst time.Duration

	c      *addonapi.Client
	screen <-chan addonapi.ScreenEvent

	cfg     config
	x       *texts
	zone    *time.Location
	clock24 bool

	data      *snapshot
	fail      failure
	failText  string
	fetching  bool
	failures  int
	gen       int
	lastRound time.Time
	timer     *time.Timer

	marks   map[string]*mark
	ask     string // the task whose row asks before completing its subtasks
	seq     int
	banner  string
	view    string
	shown   bool
	rows    []string
	page    []byte
	root    addonapi.Block
	card    string // what the card shows now, as set; "" for none
	cardOff string // what the card showed when it was swiped away

	dialed    chan *addonapi.Client
	fetched   chan fetchResult
	expired   chan expiry
	completed chan completion
}

func newApp(logger *log.Logger) *app {
	return &app{
		log:        logger,
		dial:       func(ctx context.Context) (*addonapi.Client, error) { return addonapi.Dial(ctx, "") },
		client:     newClient,
		now:        time.Now,
		undo:       undoWindow,
		poll:       pollEvery,
		retryFirst: dialFirst,
		x:          &english,
		zone:       time.UTC,
		marks:      map[string]*mark{},
		dialed:     make(chan *addonapi.Client, 1),
		fetched:    make(chan fetchResult, 1),
		expired:    make(chan expiry, 16),
		completed:  make(chan completion, 16),
	}
}

// run is the add-on until ctx ends: it connects to the daemon and connects again whenever the
// connection ends (the daemon restarted), and keeps asking OpenTodo meanwhile.
func (a *app) run(ctx context.Context) {
	a.timer = time.NewTimer(time.Hour)
	a.timer.Stop()
	go a.connect(ctx, 0)
	for {
		var done <-chan struct{}
		var events <-chan addonapi.Event
		if a.c != nil {
			done, events = a.c.Done(), a.c.Events()
		}
		select {
		case <-ctx.Done():
			a.flush()
			return
		case c := <-a.dialed:
			a.attach(ctx, c)
		case <-done:
			a.detach(ctx)
		case ev, ok := <-events:
			if !ok {
				a.detach(ctx)
				continue
			}
			a.onEvent(ctx, ev)
		case ev, ok := <-a.screen:
			if !ok {
				a.screen = nil
				continue
			}
			a.onScreen(ctx, ev)
		case <-a.timer.C:
			a.fetch(ctx)
		case r := <-a.fetched:
			a.onFetched(ctx, r)
		case e := <-a.expired:
			a.send(ctx, e)
		case r := <-a.completed:
			a.onCompleted(ctx, r)
		}
	}
}

// connect dials the daemon after delay, again and again with a longer wait until it answers.
func (a *app) connect(ctx context.Context, delay time.Duration) {
	logged := ""
	for {
		if delay > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
		c, err := a.dial(ctx)
		if err == nil {
			select {
			case a.dialed <- c:
			case <-ctx.Done():
				c.Close()
			}
			return
		}
		if ctx.Err() != nil {
			return
		}
		if msg := err.Error(); msg != logged {
			a.log.Printf("cannot reach the device's add-on API, trying again: %v", err)
			logged = msg
		}
		delay = min(max(delay*2, a.retryFirst), dialMax)
	}
}

func (a *app) attach(ctx context.Context, c *addonapi.Client) {
	a.c, a.screen = c, c.WatchScreen()
	w := c.Welcome()
	lang := w.Device.Language
	if a.language != "" {
		lang = a.language
	}
	a.x = textsFor(lang)
	a.setZone(w.Device.TimeZone)
	a.clock24 = w.Device.Clock24
	a.page, a.rows, a.card, a.cardOff, a.shown = nil, nil, "", "", false
	a.log.Printf("connected to the device (%s, %s)", w.Device.Family, w.Device.Version)
	a.applySettings(ctx, w.Settings, true)
}

func (a *app) detach(ctx context.Context) {
	if a.c == nil {
		return
	}
	a.log.Printf("the connection to the device ended (%v); connecting again", a.c.Err())
	a.c.Close()
	a.c, a.screen = nil, nil
	go a.connect(ctx, a.retryFirst)
}

func (a *app) setZone(tz string) {
	loc, err := addonapi.Device{TimeZone: tz}.Location()
	if err != nil {
		if tz != "" {
			a.log.Printf("the device's time zone %q cannot be read (%v); using UTC", tz, err)
		}
		loc = time.UTC
	}
	a.zone = loc
}

// applySettings takes the settings' values: what they change is shown, and asked for, at once.
func (a *app) applySettings(ctx context.Context, values map[string]any, connected bool) {
	cfg := parseConfig(values)
	changed := !cfg.equal(a.cfg)
	if cfg.Server != a.cfg.Server || cfg.Token != a.cfg.Token {
		a.data, a.fail, a.failText, a.failures, a.banner, a.ask = nil, failNone, "", 0, "", ""
	}
	a.cfg = cfg
	if changed {
		a.gen++
	}
	if cfg.ServerErr != nil {
		a.log.Printf("the OpenTodo address in the settings is not one: %v", cfg.ServerErr)
	}
	a.render(ctx, "")
	if changed || (connected && a.data == nil) {
		a.fetch(ctx)
	}
}

func (a *app) onEvent(ctx context.Context, ev addonapi.Event) {
	switch ev.Event {
	case addonapi.EventSettings:
		var v addonapi.Values
		if ev.Decode(&v) == nil {
			a.applySettings(ctx, v.Values, false)
		}
	case addonapi.EventSettingsTest:
		var t addonapi.SettingsTest
		if ev.Decode(&t) != nil {
			return
		}
		c, saved, x, mk := a.c, a.cfg, a.x, a.client
		go func() {
			tctx, cancel := context.WithTimeout(ctx, testWithin)
			defer cancel()
			ok, text := testSettings(tctx, t.Values, saved, x, mk)
			rctx, rcancel := context.WithTimeout(ctx, callWithin)
			defer rcancel()
			if err := c.ReplyTest(rctx, t.Call, ok, text); err != nil {
				a.log.Printf("answering the settings test: %v", err)
			}
		}()
	case addonapi.EventLocale:
		var l addonapi.Locale
		if ev.Decode(&l) == nil {
			a.setZone(l.TimeZone)
			a.clock24 = l.Clock24
			a.render(ctx, "")
		}
	}
}

func (a *app) onScreen(ctx context.Context, ev addonapi.ScreenEvent) {
	switch ev.Event {
	case addonapi.EventScreenState:
		st := ev.State
		if st.On == addonapi.OnCard {
			if st.Dismissed {
				a.cardOff, a.card = a.card, ""
			}
			return
		}
		a.shown = st.Shown
		if st.Shown {
			switch {
			case a.fetching:
			case a.now().Sub(a.lastRound) > shownFresh:
				a.fetch(ctx)
			default:
				a.timer.Reset(a.poll) // fresh enough: polling starts again while it is shown
			}
		} else if a.banner != "" || a.ask != "" {
			a.banner, a.ask = "", ""
			a.render(ctx, "")
		}
	case addonapi.EventTouch:
		if ev.Touch.On == addonapi.OnPage {
			a.touch(ctx, ev.Touch.ID)
		}
	}
}

// row is the task a button's block id (d_3_<key>) was drawn for, when the page still has it: found by
// its key, wherever it is in the list by now.
func (a *app) row(id, prefix string) (string, bool) {
	_, key, ok := strings.Cut(strings.TrimPrefix(id, prefix), "_")
	if !ok {
		return "", false
	}
	for _, task := range a.rows {
		if taskKey(task) == key {
			return task, true
		}
	}
	return "", false
}

// listed is whether the task is in what the server of the settings last gave. A page that could not be
// set anew may still show another server's tasks.
func (a *app) listed(id string) bool {
	return a.data != nil && slices.ContainsFunc(a.data.Tasks, func(t Task) bool { return t.ID == id })
}

func (a *app) touch(ctx context.Context, id string) {
	switch {
	case strings.HasPrefix(id, "v_"):
		a.view = id
		a.render(ctx, "")
	case strings.HasPrefix(id, donePrefix):
		task, ok := a.row(id, donePrefix)
		if !ok || a.marks[task] != nil || !a.listed(task) {
			return
		}
		if a.data.asks(task) > 0 {
			a.ask, a.banner = task, ""
			a.render(ctx, "")
			return
		}
		// A recurring task with subtasks does not ask, so it takes none with it at its last time.
		a.mark(ctx, task, openBelow(a.data.Tasks, task) == 0)
	case strings.HasPrefix(id, yesPrefix):
		if task, ok := a.row(id, yesPrefix); ok && task == a.ask && a.marks[task] == nil && a.listed(task) {
			a.mark(ctx, task, true)
		}
	case strings.HasPrefix(id, noPrefix):
		if task, ok := a.row(id, noPrefix); ok && task == a.ask {
			a.ask = ""
			a.render(ctx, "")
		}
	case strings.HasPrefix(id, undoPrefix):
		task, ok := a.row(id, undoPrefix)
		if m := a.marks[task]; ok && m != nil && m.state == markWaiting {
			m.timer.Stop()
			delete(a.marks, task)
			a.render(ctx, task)
		}
	}
}

// mark strikes the task and starts its undo window.
func (a *app) mark(ctx context.Context, task string, cascade bool) {
	a.seq++
	seq := a.seq
	m := &mark{state: markWaiting, seq: seq, cl: a.client(a.cfg.Server, a.cfg.Token), cascade: cascade}
	m.timer = time.AfterFunc(a.undo, func() {
		select {
		case a.expired <- expiry{task, seq}:
		case <-ctx.Done():
		}
	})
	a.marks[task] = m
	a.ask, a.banner = "", ""
	a.render(ctx, task)
}

// send marks the task done on the server, its undo window over.
func (a *app) send(ctx context.Context, e expiry) {
	m := a.marks[e.id]
	if m == nil || m.seq != e.seq || m.state != markWaiting {
		return
	}
	m.state = markSending
	a.render(ctx, e.id)
	cl, at, cascade := m.cl, a.now(), m.cascade
	go func() {
		sctx, cancel := context.WithTimeout(ctx, sendWithin)
		defer cancel()
		open, err := cl.complete(sctx, e.id, at, cascade)
		select {
		case a.completed <- completion{e.id, e.seq, open, err}:
		case <-ctx.Done():
		}
	}()
}

func (a *app) onCompleted(ctx context.Context, r completion) {
	if m := a.marks[r.id]; m != nil && m.seq == r.seq {
		delete(a.marks, r.id)
	}
	if r.err != nil {
		f := classify(r.err)
		a.banner = a.x.failure(f, true)
		a.log.Printf("marking a task done: %v", r.err)
		a.render(ctx, "")
		return
	}
	if a.data != nil {
		// Its subtasks leave the lists with it, completed or kept, until the next round says.
		parents := make(map[string]string, len(a.data.Tasks))
		for _, t := range a.data.Tasks {
			parents[t.ID] = t.ParentID
		}
		kept := a.data.Tasks[:0:0]
		for _, t := range a.data.Tasks {
			if t.ID != r.id && (r.open || !hasAbove(t.ID, parents, func(id string) bool { return id == r.id })) {
				kept = append(kept, t)
			}
		}
		a.data = &snapshot{Tasks: kept, Projects: a.data.Projects, At: a.data.At, KeepOpen: a.data.KeepOpen}
	}
	a.render(ctx, "")
	a.fetch(ctx)
}

// flush marks done what still waits for its undo window, as the add-on is stopped: the owner tapped
// Done and did not undo it.
func (a *app) flush() {
	ctx, cancel := context.WithTimeout(context.Background(), flushWithin)
	defer cancel()
	for id, m := range a.marks {
		if m.state != markWaiting {
			continue
		}
		m.timer.Stop()
		if _, err := m.cl.complete(ctx, id, a.now(), m.cascade); err != nil {
			a.log.Printf("marking a task done as the add-on stops: %v", err)
		}
	}
}

// fetch starts a round of asking the server, unless one is under way or there is nothing to ask.
func (a *app) fetch(ctx context.Context) {
	a.timer.Stop()
	if a.fetching || !a.cfg.configured() {
		return
	}
	a.fetching = true
	gen, cl := a.gen, a.client(a.cfg.Server, a.cfg.Token)
	go func() {
		fctx, cancel := context.WithTimeout(ctx, fetchWithin)
		defer cancel()
		r := fetchResult{gen: gen}
		tasks, err := cl.tasks(fctx)
		if err == nil {
			var projects []Project
			projects, err = cl.projects(fctx)
			var me account
			if err == nil {
				me, err = cl.me(fctx)
			}
			r.snap = &snapshot{Tasks: tasks, Projects: projects, At: time.Now(), KeepOpen: me.KeepOpen}
		}
		r.err = err
		select {
		case a.fetched <- r:
		case <-ctx.Done():
		}
	}()
}

func (a *app) onFetched(ctx context.Context, r fetchResult) {
	a.fetching = false
	a.lastRound = a.now()
	if r.gen != a.gen {
		a.fetch(ctx) // the settings changed meanwhile: ask again with the new ones
		return
	}
	next := a.poll
	if r.err != nil {
		a.failures++
		next = min(a.poll<<min(a.failures-1, 8), pollMax)
		f := classify(r.err)
		if text := r.err.Error(); f != a.fail || text != a.failText {
			a.log.Printf("asking OpenTodo: %v", r.err)
		}
		a.fail, a.failText = f, r.err.Error()
	} else {
		if a.fail != failNone {
			a.log.Printf("OpenTodo answers again")
		}
		a.failures, a.fail, a.failText = 0, failNone, ""
		r.snap.At = a.now()
		a.data = r.snap
	}
	if a.polling() {
		a.timer.Reset(next)
	}
	a.render(ctx, "")
}

// polling is whether anything shows the tasks between rounds: the card, or the page while it is
// shown. With neither, the next round is when the page is opened or the settings change.
func (a *app) polling() bool { return a.cfg.Card != cardOff || a.shown }

// state is what a page or a card is drawn from now.
func (a *app) state() render {
	marks := make(map[string]marking, len(a.marks))
	for id, m := range a.marks {
		marks[id] = m.state
	}
	return render{cfg: a.cfg, x: a.x, now: a.now(), zone: a.zone, clock24: a.clock24, data: a.data, fetch: a.fail,
		marks: marks, ask: a.ask, banner: a.banner, view: a.view}
}

// render draws the page and the card anew, sending only what changed: changed names the task whose
// rows alone may have changed, which are patched rather than the page set again (which would scroll
// its list back to the top).
func (a *app) render(ctx context.Context, changed string) {
	if a.c == nil {
		return
	}
	r := a.state()
	a.renderPage(ctx, r, changed)
	a.renderCard(ctx, r)
}

func (a *app) renderPage(ctx context.Context, r render, changed string) {
	root, rows := r.pageScene()
	b, err := json.Marshal(root)
	if err != nil {
		return
	}
	if string(b) == string(a.page) {
		a.rows = rows
		return
	}
	cctx, cancel := context.WithTimeout(ctx, callWithin)
	defer cancel()
	if changed != "" && a.page != nil && slices.Equal(rows, a.rows) {
		// Patch the task's rows when that makes the page that is wanted.
		patched := a.root
		var ids []string
		for n, id := range rows {
			if id == changed {
				bid := rowPrefix + strconv.Itoa(n)
				if blk, ok := findBlock(root, bid); ok {
					patched = replaceBlock(patched, bid, blk)
					ids = append(ids, bid)
				}
			}
		}
		if pb, err := json.Marshal(patched); err == nil && string(pb) == string(b) && len(ids) > 0 {
			ok := true
			for _, bid := range ids {
				blk, _ := findBlock(root, bid)
				if err := a.c.PatchScene(cctx, addonapi.OnPage, bid, blk); err != nil {
					a.log.Printf("patching the page: %v", err)
					ok = false
					break
				}
			}
			if ok {
				a.page, a.root, a.rows = b, root, rows
				return
			}
		}
	}
	if err := a.c.SetScene(cctx, addonapi.OnPage, root); err != nil {
		a.log.Printf("setting the page: %v", err)
		return
	}
	a.page, a.root, a.rows = b, root, rows
}

func (a *app) renderCard(ctx context.Context, r render) {
	root, form := r.cardScene()
	cctx, cancel := context.WithTimeout(ctx, callWithin)
	defer cancel()
	if root == nil {
		if a.card != "" {
			if err := a.c.ClearCard(cctx); err != nil {
				a.log.Printf("clearing the card: %v", err)
				return
			}
		}
		a.card, a.cardOff = "", ""
		return
	}
	b, err := json.Marshal(root)
	if err != nil {
		return
	}
	key := form + "|" + string(b)
	if key == a.card || key == a.cardOff {
		return // as it is, or swiped away and not changed since
	}
	if form != "" {
		err = a.c.SetCardForm(cctx, form, *root)
	} else {
		err = a.c.SetScene(cctx, addonapi.OnCard, *root)
	}
	if err != nil {
		a.log.Printf("setting the card: %v", err)
		return
	}
	a.card, a.cardOff = key, ""
}

// findBlock is the block with this id in the tree.
func findBlock(b addonapi.Block, id string) (addonapi.Block, bool) {
	if b.ID == id {
		return b, true
	}
	for _, c := range b.Children {
		if f, ok := findBlock(c, id); ok {
			return f, true
		}
	}
	for _, s := range b.Sections {
		for _, it := range s.Items {
			if f, ok := findBlock(it, id); ok {
				return f, true
			}
		}
	}
	for _, c := range b.Bar {
		if c.ID == id {
			return c, true
		}
	}
	return addonapi.Block{}, false
}

// replaceBlock is the tree with the block of this id replaced, as scene.patch does; the tree given is
// not changed.
func replaceBlock(b addonapi.Block, id string, with addonapi.Block) addonapi.Block {
	if b.ID == id {
		return with
	}
	if len(b.Children) > 0 {
		kids := make([]addonapi.Block, len(b.Children))
		for i, c := range b.Children {
			kids[i] = replaceBlock(c, id, with)
		}
		b.Children = kids
	}
	if len(b.Sections) > 0 {
		secs := make([]addonapi.Section, len(b.Sections))
		for i, s := range b.Sections {
			items := make([]addonapi.Block, len(s.Items))
			for j, it := range s.Items {
				items[j] = replaceBlock(it, id, with)
			}
			s.Items = items
			secs[i] = s
		}
		b.Sections = secs
	}
	return b
}

// testSettings answers the settings' Test: whether the server answers as OpenTodo, whom the token
// signs in as and whether it may mark tasks done, and which of the projects named are there.
func testSettings(ctx context.Context, values map[string]any, saved config, x *texts, mk func(string, string) *otClient) (bool, string) {
	cfg := parseConfig(values)
	if cfg.Token == "" {
		cfg.Token = saved.Token // a secret left empty in the form is the one saved
	}
	if cfg.ServerErr != nil {
		return false, fitTest(fmt.Sprintf(x.TestBadServer, cfg.ServerErr))
	}
	if cfg.Server == "" {
		return false, x.TestNoServer
	}
	cl := mk(cfg.Server, cfg.Token)
	// Without the token first: whether it is OpenTodo at all, whatever the token is.
	if _, err := cl.health(ctx, false); err != nil {
		return false, fitTest(x.failure(classify(err), false))
	}
	if cfg.Token == "" {
		return false, fitTest(fmt.Sprintf(x.TestNoToken, "OpenTodo"))
	}
	acc, err := cl.me(ctx)
	if err != nil {
		return false, fitTest(x.failure(classify(err), false))
	}
	head := "OpenTodo"
	// The server says its version only to a valid token.
	if version, err := cl.health(ctx, true); err == nil && version != "" {
		head = fmt.Sprintf(x.TestSignedIn, version)
	}
	if acc.Name != "" {
		head += fmt.Sprintf(x.TestAs, cleanText(acc.Name))
	}
	ok := true
	if acc.Scope == "read" {
		ok = false
		head += ". " + x.ReadOnly
	}
	var names []string
	if cfg.Lists == listsProjects {
		names = append(names, cfg.Projects...)
	}
	if cfg.Card == cardMore {
		names = append(names, cfg.CardProjects...)
	}
	names = splitNames(strings.Join(names, ","))
	if len(names) == 0 {
		return ok, fitTest(head)
	}
	projects, err := cl.projects(ctx)
	if err != nil {
		return false, fitTest(head + ". " + x.failure(classify(err), false))
	}
	found, missing := findProjects(names, projects)
	if len(missing) > 0 {
		ok = false
	}
	var foundNames []string
	for _, p := range found {
		foundNames = append(foundNames, cleanText(p.Name))
	}
	list := func(names []string) string {
		if len(names) == 0 {
			return x.TestNone
		}
		return strings.Join(names, ", ")
	}
	tail := func(found string) string {
		s := fmt.Sprintf(x.TestFound, found)
		if len(missing) > 0 {
			s += "; " + fmt.Sprintf(x.TestNotFound, list(missing))
		}
		return s
	}
	full := head + ". " + tail(list(foundNames))
	if len([]rune(full)) > addonapi.MaxTestAnswer && len(foundNames) > 0 {
		// The names found say least: their count does.
		full = head + ". " + tail(strconv.Itoa(len(foundNames)))
	}
	return ok, fitTest(full)
}

// fitTest is a test's answer within what the setup page shows.
func fitTest(s string) string { return cut(s, addonapi.MaxTestAnswer) }
