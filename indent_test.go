package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

func TestDepths(t *testing.T) {
	list := treeOrder([]Task{
		{ID: "a", Position: 1},
		{ID: "a1", ParentID: "a", Position: 1},
		{ID: "a1x", ParentID: "a1", Position: 1},
		{ID: "a1xy", ParentID: "a1x", Position: 1},
		{ID: "a1xyz", ParentID: "a1xy", Position: 1},
		{ID: "lost", ParentID: "gone", Position: 2},
		{ID: "self", ParentID: "self", Position: 3},
	})
	d := depths(list)
	want := map[string]int{"a": 0, "a1": 1, "a1x": 2, "a1xy": 3, "a1xyz": 4, "lost": 0, "self": 0}
	for id, w := range want {
		if d[id] != w {
			t.Errorf("%s at %d, want %d", id, d[id], w)
		}
	}
	// A parent after its subtask (not tree order) does not indent it.
	if d := depths([]Task{{ID: "k", ParentID: "p"}, {ID: "p"}}); d["k"] != 0 {
		t.Errorf("subtask before its parent at %d", d["k"])
	}
}

// spacers is how many spacers a row starts with.
func spacers(row addonapi.Block) int {
	n := 0
	for _, c := range row.Children {
		if c.Type != addonapi.BlockSpacer {
			break
		}
		n++
	}
	return n
}

// rowFor is the page's row of the task with this id.
func rowFor(t *testing.T, root addonapi.Block, rows []string, id string) addonapi.Block {
	t.Helper()
	n := slices.Index(rows, id)
	if n < 0 {
		t.Fatalf("%s has no row in %v", id, rows)
	}
	row, ok := findBlock(root, rowPrefix+itoa(n))
	if !ok {
		t.Fatalf("no block for row %d", n)
	}
	return row
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestPageIndent(t *testing.T) {
	r := sampleRender(t, allCfg)
	r.view = "v_p0" // Haushalt: t10, t11, its subtask t12, and t12's own t23
	root, rows := r.pageScene()
	for id, want := range map[string]int{"t10": 0, "t11": 0, "t12": 1, "t23": 2} {
		row := rowFor(t, root, rows, id)
		if got := spacers(row); got != want {
			t.Errorf("%s indented %d, want %d", id, got, want)
		}
		// Done is still the row's last block.
		if last := row.Children[len(row.Children)-1]; !strings.HasPrefix(last.ID, donePrefix) {
			t.Errorf("%s ends with %+v", id, last)
		}
	}
	if err := addonapi.ValidScene(addonapi.OnPage, root, nil); err != nil {
		t.Fatal(err)
	}

	// Being marked done, the row stays where it is, Undo beside it.
	r.marks = map[string]marking{"t23": markWaiting}
	root, rows = r.pageScene()
	row := rowFor(t, root, rows, "t23")
	if spacers(row) != 2 || !strings.HasPrefix(row.Children[2].Text, "✓ ") || !strings.HasPrefix(row.Children[3].ID, undoPrefix) {
		t.Errorf("waiting subtask %+v", row)
	}

	// Deeper than maxIndent stays at it.
	if got := spacers(indented(9, addonapi.Text("x"))); got != maxIndent {
		t.Errorf("depth 9 indented %d", got)
	}
}

// under is the small line under a row's title, or "".
func under(row addonapi.Block) string {
	for _, c := range row.Children {
		if c.Type == addonapi.BlockColumn && len(c.Children) == 2 {
			return c.Children[1].Text
		}
	}
	return ""
}

func TestPageParentName(t *testing.T) {
	r := sampleRender(t, allCfg)
	root, rows := r.pageScene()
	// In Today a subtask is not indented and names its parent.
	row := rowFor(t, root, rows, "t24")
	if spacers(row) != 0 || under(row) != "› Steuererklärung abgeben" {
		t.Errorf("Today's subtask: %d spacers, %q under", spacers(row), under(row))
	}
	// With a project, its name first.
	r.data.Tasks = append(r.data.Tasks, Task{ID: "t30", Title: "Quittung", ProjectID: "p_haushalt", ParentID: "t11",
		Due: &Due{Date: todayIn(r.now, r.zone)}, Position: 1})
	root, rows = r.pageScene()
	if got := under(rowFor(t, root, rows, "t30")); got != "Haushalt › Keller aufräumen" {
		t.Errorf("Today's subtask in a project: %q", got)
	}
	// In a project, a subtask whose parent Today shows (and the project leaves out) names it too.
	r.view = "v_p0"
	r.data.Tasks = append(r.data.Tasks, Task{ID: "t31", Title: "Sack zubinden", ProjectID: "p_haushalt", ParentID: "t04", Position: 1})
	root, rows = r.pageScene()
	row = rowFor(t, root, rows, "t31")
	if spacers(row) != 0 || under(row) != "› Müll rausbringen" {
		t.Errorf("project's subtask of a Today task: %d spacers, %q under", spacers(row), under(row))
	}
	// Under its parent, no name.
	if got := under(rowFor(t, root, rows, "t12")); got != "" {
		t.Errorf("indented subtask names %q", got)
	}
}

func TestCardSubtasks(t *testing.T) {
	r := sampleRender(t, allCfg)
	r.cfg.Card, r.cfg.CardProjects = cardMore, []string{"Haushalt"}
	root, _ := r.cardScene()
	var lines []string
	for _, c := range root.Children[1:] {
		lines = append(lines, c.Text)
	}
	want := []string{"Steuererklärung abgeben · seit So.", "Haushalt: Fenster putzen · Fr.", "Haushalt: Keller aufräumen",
		"› Kisten beschriften", "› Etiketten drucken"}
	if !slices.Equal(lines, want) {
		t.Errorf("more lines\n%q\nwant\n%q", lines, want)
	}
	if err := addonapi.ValidScene(addonapi.OnCard, *root, nil); err != nil {
		t.Fatal(err)
	}
	// Compact shows Today, in its own order: no marks.
	r.cfg.Card = cardCompact
	root, _ = r.cardScene()
	for _, c := range root.Children[1:] {
		if strings.HasPrefix(c.Text, parentMark) {
			t.Errorf("compact marks %q", c.Text)
		}
	}
}
