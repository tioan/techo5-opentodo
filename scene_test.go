package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"

	"github.com/tioan/techo5-opentodo/internal/fakeot"
)

// sample is the fake server's sample data as the add-on reads it.
func sample(t *testing.T, now time.Time, zone *time.Location) *snapshot {
	t.Helper()
	tasks, projects := fakeot.Sample(now, zone)
	b, _ := json.Marshal(map[string]any{"tasks": tasks, "projects": projects})
	var raw struct {
		Tasks    []Task    `json:"tasks"`
		Projects []Project `json:"projects"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	s := &snapshot{Projects: raw.Projects, At: now}
	for _, task := range raw.Tasks {
		if task.open() {
			s.Tasks = append(s.Tasks, task)
		}
	}
	return s
}

var sampleNow = time.Date(2026, 12, 16, 10, 0, 0, 0, berlin)

func sampleRender(t *testing.T, cfg config) render {
	return render{cfg: cfg, x: &german, now: sampleNow, zone: berlin, data: sample(t, sampleNow, berlin), marks: map[string]marking{}}
}

var allCfg = config{Server: "http://192.168.1.20:8093", Token: "demo", Lists: listsProjects,
	Projects: []string{"haushalt", "Lab", "Garten", "Nirgends"}, Card: cardMore}

func TestBoard(t *testing.T) {
	r := sampleRender(t, allCfg)
	b := buildBoard(r.cfg, r.data, r.now, r.zone, nil)
	// Overdue first, then by time, then the untimed by priority; the archived project's task is left out.
	if got, want := ids(b.Today), []string{"t01", "t02", "t03", "t04", "t05", "t24", "t06"}; !slices.Equal(got, want) {
		t.Errorf("Today %v, want %v", got, want)
	}
	if got := ids(b.Overdue); !slices.Equal(got, []string{"t01", "t02"}) {
		t.Errorf("Overdue %v", got)
	}
	if !slices.Equal(b.Missing, []string{"Nirgends"}) || len(b.Projects) != 3 {
		t.Fatalf("projects %d, missing %v", len(b.Projects), b.Missing)
	}
	// Haushalt without its Today tasks (t02, t04), a subtask after its parent, its own after it.
	h := b.Projects[0]
	if got := ids(h.Tasks); !slices.Equal(got, []string{"t10", "t11", "t12", "t23"}) || h.InToday != 2 {
		t.Errorf("Haushalt %v, %d in Today", got, h.InToday)
	}
	// Lab: the Someday task is not listed.
	if got := ids(b.Projects[1].Tasks); !slices.Equal(got, []string{"t15", "t16"}) {
		t.Errorf("Lab %v", got)
	}
	// Garten: the deferred task is not listed.
	if got := ids(b.Projects[2].Tasks); !slices.Equal(got, []string{"t18", "t19"}) {
		t.Errorf("Garten %v", got)
	}

	r.cfg.Repeat = true
	b = buildBoard(r.cfg, r.data, r.now, r.zone, nil)
	if got := ids(b.Projects[0].Tasks); !slices.Equal(got, []string{"t02", "t04", "t10", "t11", "t12", "t23"}) || b.Projects[0].InToday != 0 {
		t.Errorf("repeated: Haushalt %v", got)
	}

	r.cfg.Lists = listsInbox
	b = buildBoard(r.cfg, r.data, r.now, r.zone, nil)
	if got := ids(b.Inbox); !b.ShowInbox || !slices.Equal(got, []string{"t07", "t08", "t09"}) {
		t.Errorf("Inbox %v", got)
	}
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// blocks walks every block of a scene.
func blocks(b addonapi.Block, each func(addonapi.Block)) {
	each(b)
	for _, c := range b.Children {
		blocks(c, each)
	}
	for _, c := range b.Bar {
		blocks(c, each)
	}
	for _, s := range b.Sections {
		for _, it := range s.Items {
			blocks(it, each)
		}
	}
}

func TestPageScenes(t *testing.T) {
	for _, lists := range listOptions {
		for _, view := range []string{"", viewAll, viewToday, viewInbox, viewP0, "v_p1", "v_p7"} {
			for _, x := range []*texts{&english, &german} {
				cfg := allCfg
				cfg.Lists = lists
				r := sampleRender(t, cfg)
				r.x, r.view = x, view
				root, rows := r.pageScene()
				if err := addonapi.ValidScene(addonapi.OnPage, root, nil); err != nil {
					t.Fatalf("%s %s: %v", lists, view, err)
				}
				blocks(root, func(b addonapi.Block) {
					if b.ID != "" && !idPattern.MatchString(b.ID) {
						t.Errorf("id %q", b.ID)
					}
				})
				if len(rows) == 0 {
					t.Errorf("%s %s: no rows", lists, view)
				}
				if lists == listsToday && len(root.Bar) != 0 {
					t.Errorf("Today alone has chips: %v", root.Bar)
				}
				if lists == listsProjects && len(root.Bar) != 4 {
					t.Errorf("projects: %d chips", len(root.Bar))
				}
			}
		}
	}
}

func TestPageContent(t *testing.T) {
	r := sampleRender(t, allCfg)
	root, rows := r.pageScene()
	b, _ := json.Marshal(root)
	s := string(b)
	for _, want := range []string{`"heading":"Überfällig","color":"rose"`, `"heading":"Heute","color":"amber"`,
		`"heading":"Haushalt","color":"green"`, "2 weitere in Heute", "seit So.", "bis 19:00", `"label":"Erledigt"`,
		`"id":"v_all","label":"Alles","selected":true`, `"label":"Haushalt"`, `"label":"Lab"`} {
		if !strings.Contains(s, want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if strings.Contains(s, "Garten\",\"selected") || strings.Contains(s, "Umzug") {
		t.Error("a third project's chip or an archived project shown")
	}
	// Every row's index names its task; Done and Undo the same index.
	if rows[0] != "t01" {
		t.Errorf("rows %v", rows)
	}

	// A task waiting for its undo window, and one being sent.
	r.marks = map[string]marking{"t01": markWaiting, "t03": markSending}
	root, _ = r.pageScene()
	row0, _ := findBlock(root, "t_0")
	if row0.Children[0].Text != "✓ Steuererklärung abgeben" || row0.Children[1].ID != "u_0_"+taskKey("t01") || row0.Children[1].Label != "Rückgängig" {
		t.Errorf("waiting row %+v", row0)
	}
	row2, _ := findBlock(root, "t_2")
	if len(row2.Children) != 1 {
		t.Errorf("sending row has a button: %+v", row2)
	}
	if err := addonapi.ValidScene(addonapi.OnPage, root, nil); err != nil {
		t.Fatal(err)
	}

	// The Inbox: an encrypted title says so.
	r.cfg.Lists, r.view, r.x = listsInbox, viewInbox, &english
	root, _ = r.pageScene()
	b, _ = json.Marshal(root)
	if !strings.Contains(string(b), "Encrypted task") || strings.Contains(string(b), "enc:v1:") {
		t.Errorf("Inbox %s", b)
	}
}

func TestPageStates(t *testing.T) {
	r := sampleRender(t, config{})
	if root, _ := r.pageScene(); !strings.Contains(root.Children[0].Text, "Einrichtungsseite") {
		t.Errorf("not configured: %+v", root)
	}
	r = sampleRender(t, allCfg)
	r.data = nil
	if root, _ := r.pageScene(); root.Children[0].Text != german.Loading {
		t.Errorf("loading: %+v", root)
	}
	r.fetch = failToken
	if root, _ := r.pageScene(); root.Children[0].Text != german.TokenWrong {
		t.Errorf("token: %+v", root)
	}
	// Data, but the latest round failed: a note over the lists.
	r = sampleRender(t, allCfg)
	r.fetch = failUnreachable
	root, _ := r.pageScene()
	if got := root.Sections[0].Items[0].Text; got != "Nicht aktualisiert seit 10:00: OpenTodo nicht erreichbar" {
		t.Errorf("note %q", got)
	}
	// Nothing for today.
	r = sampleRender(t, config{Server: "x", Token: "y", Lists: listsToday})
	r.data.Tasks = nil
	root, _ = r.pageScene()
	if got := root.Sections[0].Items[0].Text; got != "Nichts für heute" {
		t.Errorf("empty %q", got)
	}
}

func TestPageLimits(t *testing.T) {
	// Many long tasks in many projects: the page still fits, with "N more" where it cut.
	r := sampleRender(t, allCfg)
	var names []string
	for p := range maxNames {
		id := fmt.Sprintf("p%d", p)
		r.data.Projects = append(r.data.Projects, Project{ID: id, Name: fmt.Sprintf("Project %c", 'A'+p)})
		names = append(names, fmt.Sprintf("Project %c", 'A'+p))
		for i := range 80 {
			r.data.Tasks = append(r.data.Tasks, Task{ID: fmt.Sprintf("%s_%d", id, i), ProjectID: id, Position: float64(i),
				Title: strings.Repeat("Ein sehr langer Titel ", 30)})
		}
	}
	for i := range 80 {
		r.data.Tasks = append(r.data.Tasks, Task{ID: fmt.Sprintf("today_%d", i), Due: &Due{Date: today}, Title: "Heute " + fmt.Sprint(i)})
	}
	r.cfg.Projects = names
	root, rows := r.pageScene()
	if err := addonapi.ValidScene(addonapi.OnPage, root, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(root)
	if !strings.Contains(string(b), "weitere") || len(rows) == 0 {
		t.Errorf("no cut said, %d rows", len(rows))
	}
}

func TestPageTooMuch(t *testing.T) {
	// When not even the shortest lists fit, the page says so in words the device takes.
	defer func(caps []int) { sectionCaps = caps }(sectionCaps)
	sectionCaps = []int{80}
	r := sampleRender(t, allCfg)
	var names []string
	for p := range maxNames {
		id := fmt.Sprintf("p%d", p)
		r.data.Projects = append(r.data.Projects, Project{ID: id, Name: fmt.Sprintf("Project %c", 'A'+p)})
		names = append(names, fmt.Sprintf("Project %c", 'A'+p))
		for i := range 80 {
			r.data.Tasks = append(r.data.Tasks, Task{ID: fmt.Sprintf("%s_%d", id, i), ProjectID: id, Position: float64(i),
				Title: strings.Repeat("Ein sehr langer Titel ", 30)})
		}
	}
	r.cfg.Projects = names
	root, rows := r.pageScene()
	if err := addonapi.ValidScene(addonapi.OnPage, root, nil); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 || !strings.Contains(mustJSON(root), german.TooMuch) {
		t.Errorf("not the message: %d rows, %s", len(rows), mustJSON(root))
	}
}

func TestCardScenes(t *testing.T) {
	for _, mode := range cardOptions {
		for _, lists := range listOptions {
			cfg := allCfg
			cfg.Card, cfg.Lists = mode, lists
			r := sampleRender(t, cfg)
			root, form := r.cardScene()
			if mode == cardOff {
				if root != nil {
					t.Errorf("Off sets a card")
				}
				continue
			}
			if root == nil {
				t.Fatalf("%s: no card", mode)
			}
			if err := addonapi.ValidSceneForm(addonapi.OnCard, form, *root, nil); err != nil {
				t.Fatalf("%s %s: %v", mode, lists, err)
			}
			if (mode == cardLine) != (form == addonapi.FormLine) {
				t.Errorf("%s: form %q", mode, form)
			}
		}
	}
	r := sampleRender(t, allCfg)
	r.cfg.Card = cardLine
	root, _ := r.cardScene()
	if got := root.Children[0].Text; got != "7 heute · Steuererklärung abgeben" {
		t.Errorf("line %q", got)
	}
	r.cfg.Card = cardCompact
	root, _ = r.cardScene()
	b, _ := json.Marshal(root)
	for _, want := range []string{`"text":"Heute","bold":true`, `"text":"7 offen"`, "Steuererklärung abgeben · seit So.",
		"Rechnung Stadtwerke bezahlen · seit Di."} {
		if !strings.Contains(string(b), want) {
			t.Errorf("compact lacks %s: %s", want, b)
		}
	}
	if len(root.Children) != 3 {
		t.Errorf("compact has %d children", len(root.Children))
	}
	r.cfg.Card = cardMore
	r.cfg.CardProjects = []string{"Garten"}
	root, _ = r.cardScene()
	// One Today line, then the card's projects; the header counts both, as the device may show only
	// the first line or two.
	if len(root.Children) != 4 || root.Children[0].Children[2].Text != "7 offen · Garten 2" ||
		!strings.HasPrefix(root.Children[1].Text, "Steuererklärung") || !strings.HasPrefix(root.Children[2].Text, "Garten: ") {
		t.Errorf("more: %+v", root.Children)
	}
	r.cfg.Lists, r.cfg.CardProjects = listsInbox, nil
	r.data.Tasks = slices.DeleteFunc(r.data.Tasks, func(t Task) bool { return inToday(t, today, berlin) })
	root, _ = r.cardScene()
	b, _ = json.Marshal(root)
	if !strings.Contains(string(b), "0 offen · Inbox 3") || !strings.Contains(string(b), "Inbox: Idee") {
		t.Errorf("more with the Inbox: %s", b)
	}
	// Nothing in Today: no card for Line and Compact.
	for _, mode := range []string{cardLine, cardCompact} {
		r.cfg.Card = mode
		if root, _ := r.cardScene(); root != nil {
			t.Errorf("%s with nothing to show: %+v", mode, root)
		}
	}
	// A task being marked done is not on the card.
	r = sampleRender(t, allCfg)
	r.cfg.Card, r.marks = cardLine, map[string]marking{"t01": markWaiting}
	root, _ = r.cardScene()
	if got := root.Children[0].Text; got != "6 heute · Rechnung Stadtwerke bezahlen" {
		t.Errorf("line while marking %q", got)
	}
}

func TestReplaceBlock(t *testing.T) {
	r := sampleRender(t, allCfg)
	root, _ := r.pageScene()
	before, _ := json.Marshal(root)
	with := addonapi.Text("x")
	with.ID = "t_1"
	got := replaceBlock(root, "t_1", with)
	if b, _ := json.Marshal(root); string(b) != string(before) {
		t.Error("the tree given was changed")
	}
	if f, ok := findBlock(got, "t_1"); !ok || f.Text != "x" {
		t.Errorf("not replaced: %+v", f)
	}
}
