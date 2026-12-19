package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// The views the page's chips switch between.
const (
	viewAll   = "v_all"
	viewToday = "v_today"
	viewInbox = "v_inbox"
	viewP0    = "v_p0" // the first chosen project; v_p1 the second
)

// Block ids of a task's row on the page: t_<n> the row, d_<n>_<key> its Done button, u_<n>_<key> its
// Undo button; n is an index into the page's rows, key stands for the task (taskKey). A tap tells the
// add-on only the block's id, and the list may have changed its order since the tap: the key, not n,
// says which task was tapped.
const (
	rowPrefix  = "t_"
	donePrefix = "d_"
	undoPrefix = "u_"
	yesPrefix  = "y_" // y_<n>_<key> and n_<n>_<key>: the answers of a row that asks
	noPrefix   = "n_"
)

// Limits of the page the add-on keeps to, inside the device's.
const (
	maxTitle        = 300 // characters of a title on the page
	maxCardTitle    = 80  // and on the card
	maxChipProjects = 2   // projects with a chip of their own
)

// sectionCaps are how many tasks a section shows, tried in turn until the page fits the device's
// limits (blocks, bytes).
var sectionCaps = []int{30, 20, 12, 6, 3}

// taskKey stands for a task in a block id, which may not hold the task's own id (lowercase letters,
// digits and underscores, 32 characters).
func taskKey(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// marking is where a task being marked done is: waiting for its undo window to end, or sent.
type marking int

const (
	markWaiting marking = iota + 1
	markSending
)

// render is everything a page or a card is drawn from.
type render struct {
	cfg     config
	x       *texts
	now     time.Time
	zone    *time.Location
	clock24 bool
	data    *snapshot
	fetch   failure // why the latest round failed, or failNone
	marks   map[string]marking
	ask     string // the task whose row asks before completing its subtasks, or ""
	banner  string // a failure to show at the top of the page
	view    string
}

// today is the day it is.
func (r render) today() string { return todayIn(r.now, r.zone) }

// chip is one of the page's view chips.
type chip struct{ id, label string }

// chips are the page's views: All and Today, and the Inbox or the first chosen projects. With only
// Today to show there are none.
func (r render) chips(b board) []chip {
	var out []chip
	if b.ShowInbox {
		out = append(out, chip{viewInbox, r.x.Inbox})
	}
	for i, p := range b.Projects {
		if i == maxChipProjects {
			break
		}
		out = append(out, chip{"v_p" + strconv.Itoa(i), cut(cleanText(p.Project.Name), addonapi.MaxBlockLabel)})
	}
	if len(out) == 0 {
		return nil
	}
	return append([]chip{{viewAll, r.x.All}, {viewToday, r.x.Today}}, out...)
}

// pageScene is the page, and the task id of each row index in it.
func (r render) pageScene() (addonapi.Block, []string) {
	if !r.cfg.configured() {
		return message(r.x.NotConfigured), nil
	}
	if r.data == nil {
		if r.fetch != failNone {
			return message(r.x.failure(r.fetch, false)), nil
		}
		return message(r.x.Loading), nil
	}
	b := buildBoard(r.cfg, r.data, r.now, r.zone, nil)
	var root addonapi.Block
	var rows []string
	for _, limit := range sectionCaps {
		root, rows = r.page(b, limit)
		if addonapi.ValidScene(addonapi.OnPage, root, nil) == nil {
			return root, rows
		}
	}
	// Not even the shortest lists fit (very long project names, say): words the device takes.
	return message(r.x.TooMuch), nil
}

// message is a page of a few words.
func message(words string) addonapi.Block {
	t := addonapi.Text(words)
	t.MaxLines = 8
	return addonapi.Column(t)
}

// page is the list of the view, with at most limit tasks in a section.
func (r render) page(b board, limit int) (addonapi.Block, []string) {
	chips := r.chips(b)
	view := viewAll
	for _, c := range chips {
		if c.id == r.view {
			view = r.view
		}
	}
	var rows []string
	var sections []addonapi.Section
	if note := r.note(); note != "" {
		t := addonapi.Text(note)
		t.Size, t.MaxLines = addonapi.SizeSmall, 3
		sections = append(sections, addonapi.Section{Items: []addonapi.Block{t}})
	}
	add := func(heading, color string, tasks []Task, inToday bool, hidden int, empty string) {
		s := addonapi.Section{Heading: cut(heading, addonapi.MaxLabel), Color: color}
		// Today is in its own order, not a tree: none of its tasks is indented.
		var depth map[string]int
		if !inToday {
			depth = depths(tasks)
		}
		for i, t := range tasks {
			if i == limit {
				s.Items = append(s.Items, small(fmt.Sprintf(r.x.More, len(tasks)-limit)))
				break
			}
			n := len(rows)
			rows = append(rows, t.ID)
			s.Items = append(s.Items, r.row(n, t, b, inToday, depth[t.ID]))
		}
		if hidden > 0 {
			s.Items = append(s.Items, small(fmt.Sprintf(r.x.MoreInToday, hidden)))
		}
		if len(s.Items) == 0 {
			if empty == "" {
				return
			}
			s.Items = append(s.Items, small(empty))
		}
		sections = append(sections, s)
	}
	showToday := func() {
		over := len(b.Overdue)
		add(r.x.Overdue, "rose", b.Overdue, true, 0, "")
		todayRest := b.Today[over:]
		empty := ""
		if over == 0 {
			empty = r.x.NothingToday
		}
		add(r.x.Today, "amber", todayRest, true, 0, empty)
	}
	project := func(p projectList) {
		add(cleanText(p.Project.Name), "green", p.Tasks, false, p.InToday, r.x.NothingOpen)
	}
	switch {
	case view == viewToday:
		showToday()
	case view == viewInbox:
		add(r.x.Inbox, "sky", b.Inbox, false, b.InboxInToday, r.x.NothingOpen)
	case strings.HasPrefix(view, "v_p"):
		i, _ := strconv.Atoi(strings.TrimPrefix(view, "v_p"))
		if i < len(b.Projects) {
			project(b.Projects[i])
		}
	default:
		showToday()
		if b.ShowInbox {
			add(r.x.Inbox, "sky", b.Inbox, false, b.InboxInToday, r.x.NothingOpen)
		}
		for _, p := range b.Projects {
			project(p)
		}
	}
	root := addonapi.List(sections...)
	for _, c := range chips {
		ch := addonapi.Chip(c.id, c.label, "")
		ch.Selected = c.id == view
		root.Bar = append(root.Bar, ch)
	}
	return root, rows
}

// note is what the top of the page says of a failure: a task that could not be marked done, or a
// round of asking that failed while the page shows the last one's.
func (r render) note() string {
	if r.banner != "" {
		return r.banner
	}
	if r.fetch != failNone && r.data != nil {
		at := r.data.At.In(r.zone)
		return fmt.Sprintf(r.x.NotUpdated, r.x.clock(at.Hour(), at.Minute(), r.clock24), r.x.failure(r.fetch, false))
	}
	return ""
}

func small(words string) addonapi.Block {
	t := addonapi.Text(words)
	t.Size = addonapi.SizeSmall
	return t
}

// row is a task's row, n its index: its title, with its project's name under it in Today; when it is
// due; and Done. A task being marked done is struck, with Undo while its undo window lasts. A subtask
// under its parent (depth above 0) is indented a step for each level, up to maxIndent; one shown
// without its parent above it names the parent under its title instead.
func (r render) row(n int, t Task, b board, inToday bool, depth int) addonapi.Block {
	id := strconv.Itoa(n)
	tap := id + "_" + taskKey(t.ID)
	title := r.title(t, maxTitle)
	if m := r.marks[t.ID]; m != 0 {
		words := addonapi.Text("✓ " + title)
		words.Size, words.MaxLines, words.Weight = addonapi.SizeSmall, 2, 1
		row := indented(depth, words)
		if m == markWaiting {
			row.Children = append(row.Children, addonapi.Button(undoPrefix+tap, r.x.Undo, "mdi:undo"))
		}
		row.ID = rowPrefix + id
		return row
	}
	asking := 0
	if r.ask == t.ID {
		asking = r.data.asks(t.ID)
	}
	words := addonapi.Text(title)
	words.MaxLines = 2
	main := words
	var under []string
	if name := b.project(t); inToday && name != "" {
		under = append(under, cut(cleanText(name), 64))
	}
	if p, ok := b.parent(t); ok && depth == 0 {
		under = append(under, parentMark+r.title(p, 64))
	}
	if asking == 1 {
		under = []string{r.x.AskOne}
	} else if asking > 1 {
		under = []string{fmt.Sprintf(r.x.AskMany, asking)}
	}
	if len(under) > 0 {
		p := small(strings.Join(under, " "))
		p.MaxLines = 1
		if asking > 0 {
			p.MaxLines = 2
		}
		main = addonapi.Column(words, p)
		main.Spacing = "none"
	}
	main.Weight = 1
	row := indented(depth, main)
	if asking > 0 {
		// Cancel is where Done was: a second tap in the same place completes nothing.
		row.Children = append(row.Children, addonapi.Button(yesPrefix+tap, r.x.Yes, "mdi:check-all"),
			addonapi.Button(noPrefix+tap, r.x.Cancel, "mdi:close"))
		row.ID = rowPrefix + id
		return row
	}
	if hint := r.dueHint(t); hint != "" {
		h := small(hint)
		h.MaxLines = 1
		row.Children = append(row.Children, h)
	}
	row.Children = append(row.Children, addonapi.Button(donePrefix+tap, r.x.Done, "mdi:check"))
	row.ID = rowPrefix + id
	return row
}

// parentMark comes before a parent's name under its subtask's title, and before a subtask's title on
// the card: a character the device's fonts have.
const parentMark = "› "

// indented is a row of first, after a step of room for each level of depth up to maxIndent: a spacer
// with no weight, which the device draws at a fixed width.
func indented(depth int, first addonapi.Block) addonapi.Block {
	kids := make([]addonapi.Block, 0, min(max(depth, 0), maxIndent)+3)
	for range min(max(depth, 0), maxIndent) {
		kids = append(kids, addonapi.Spacer())
	}
	return addonapi.Row(append(kids, first)...)
}

// title is a task's title as it can be shown: one line of words without hidden characters, at most
// max characters; an encrypted one says so.
func (r render) title(t Task, max int) string {
	if t.encrypted() {
		return r.x.Encrypted
	}
	s := cut(cleanText(t.Title), max)
	if s == "" {
		return r.x.NoTitle
	}
	return s
}

// cleanText is words on one line, without the characters a scene may not hold.
func cleanText(s string) string {
	s = strings.Join(strings.Fields(addonapi.StripHidden(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, s))), " ")
	return s
}

// cut is s at most max characters, ending with an ellipsis when it was cut.
func cut(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	rs := []rune(s)
	return strings.TrimSpace(string(rs[:max-1])) + "…"
}

// dueHint is when a task is due, in a few words: since when it is overdue, by what time today, or
// the day ahead (its weekday within the week, else its date).
func (r render) dueHint(t Task) string {
	today := r.today()
	day, clock, _ := dueMoment(t.Due, r.zone)
	if overdue(t, today, r.zone) {
		ref := day
		if ref == "" || ref >= today {
			ref = t.Deadline
		}
		return fmt.Sprintf(r.x.Since, r.dayWords(ref))
	}
	if day == "" {
		day = t.Deadline
		clock = ""
	}
	if day == "" || day < today {
		return ""
	}
	at := ""
	if clock != "" {
		hm, err := time.Parse("15:04", clock)
		if err == nil {
			at = r.x.clock(hm.Hour(), hm.Minute(), r.clock24)
		}
	}
	if day == today {
		if at == "" {
			return ""
		}
		return fmt.Sprintf(r.x.By, at)
	}
	words := r.dayWords(day)
	if at != "" {
		words += " " + at
	}
	return words
}

// dayWords is a day near today by its weekday (within six days either way), else by its date, with
// its year when it is not this year's.
func (r render) dayWords(day string) string {
	d, err := time.ParseInLocation(dateLayout, day, r.zone)
	if err != nil {
		return day
	}
	now := r.now.In(r.zone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, r.zone)
	days := int(d.Sub(today).Round(24*time.Hour) / (24 * time.Hour))
	if days >= -6 && days <= 6 {
		return r.x.weekdays[d.Weekday()]
	}
	return r.x.date(d, d.Year() != now.Year())
}
