package main

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// Which list a task is in, and in what order, by the rules OpenTodo's apps use for Today, the Inbox
// and a project's list. Dates are compared as "YYYY-MM-DD" strings, which sort as the days do.

// ciphertextPrefix starts every value an end-to-end encrypted account keeps, which the server cannot
// read and neither can the add-on.
const ciphertextPrefix = "enc:v1:"

// maxParents is how far up a chain of parents is followed, so a cycle in synced data ends.
const maxParents = 64

// maxIndent is how many steps a subtask is indented at most on the page; deeper ones stay at it.
const maxIndent = 3

const dateLayout = "2006-01-02"

func (t Task) open() bool {
	return (t.CompletedAt == nil || *t.CompletedAt == 0) && (t.DeletedAt == nil || *t.DeletedAt == 0)
}

func (t Task) recurring() bool { return len(t.Recurrence) > 0 && string(t.Recurrence) != "null" }

func (t Task) encrypted() bool { return strings.HasPrefix(t.Title, ciphertextPrefix) }

func (t Task) priority() int {
	if t.Priority == nil || *t.Priority < 1 || *t.Priority > 4 {
		return 4
	}
	return *t.Priority
}

// dueMoment is when the task is due in zone: the day, and the wall time when it has one. A floating
// time is read in zone; one with its own zone is moved into zone, which can change its day.
func dueMoment(d *Due, zone *time.Location) (day string, clock string, ok bool) {
	if d == nil || d.Date == "" {
		return "", "", false
	}
	date, err := time.ParseInLocation(dateLayout, d.Date, zone)
	if err != nil {
		return "", "", false
	}
	if d.Time == "" {
		return d.Date, "", true
	}
	hm, err := time.Parse("15:04", d.Time)
	if err != nil {
		return d.Date, "", true
	}
	from := zone
	if d.TZ != "" {
		if loc, err := time.LoadLocation(d.TZ); err == nil {
			from = loc
		}
	}
	at := time.Date(date.Year(), date.Month(), date.Day(), hm.Hour(), hm.Minute(), 0, 0, from).In(zone)
	return at.Format(dateLayout), at.Format("15:04"), true
}

// dueDay is the task's due day in zone, or "".
func dueDay(t Task, zone *time.Location) string {
	day, _, _ := dueMoment(t.Due, zone)
	return day
}

// startDate is the task's start date, when it has one (not Someday).
func startDate(t Task) string {
	if t.Start == "" || t.Start == "someday" {
		return ""
	}
	return t.Start
}

// inToday: open, and due today or before, its deadline reached, or its start date come.
func inToday(t Task, today string, zone *time.Location) bool {
	if !t.open() {
		return false
	}
	if due := dueDay(t, zone); due != "" && due <= today {
		return true
	}
	if t.Deadline != "" && t.Deadline <= today {
		return true
	}
	start := startDate(t)
	return start != "" && start <= today
}

// overdue is Today's earlier part: due before today, or past its deadline and not planned for today.
func overdue(t Task, today string, zone *time.Location) bool {
	due := dueDay(t, zone)
	if due != "" && due < today {
		return true
	}
	return t.Deadline != "" && t.Deadline < today && due != today
}

// placed is a task in a project, or with a due date or a start (Someday included).
func placed(t Task) bool { return t.ProjectID != "" || t.Due != nil || t.Start != "" }

// inInbox: open, not placed, and no parent of it placed either.
func inInbox(t Task, byID map[string]Task) bool {
	if !t.open() || placed(t) {
		return false
	}
	parent := t.ParentID
	for range maxParents {
		if parent == "" {
			break
		}
		p, ok := byID[parent]
		if !ok {
			break
		}
		if placed(p) {
			return false
		}
		parent = p.ParentID
	}
	return true
}

// active is a task neither parked in Someday nor deferred to a start date ahead.
func active(t Task, today string) bool {
	if t.Start == "someday" {
		return false
	}
	start := startDate(t)
	return start == "" || start <= today
}

// inProject is a task shown in its project's list: open, active and of that project.
func inProject(t Task, project, today string) bool {
	return t.open() && active(t, today) && t.ProjectID == project
}

// byPosition is the manual order: ascending position, ties by id.
func byPosition(a, b Task) int {
	return cmp.Or(cmp.Compare(a.Position, b.Position), strings.Compare(a.ID, b.ID))
}

// sortToday puts Today's tasks in its order: by due day (undated last), on a day the timed ones first
// by time, then by priority (1 first), then by the manual order.
func sortToday(tasks []Task, zone *time.Location) {
	type key struct {
		undated   bool
		day, time string
	}
	keys := make(map[string]key, len(tasks))
	for _, t := range tasks {
		day, clock, ok := dueMoment(t.Due, zone)
		if clock == "" {
			clock = "99:99" // untimed after every time of the day
		}
		keys[t.ID] = key{undated: !ok, day: day, time: clock}
	}
	slices.SortStableFunc(tasks, func(a, b Task) int {
		ka, kb := keys[a.ID], keys[b.ID]
		if ka.undated != kb.undated {
			if ka.undated {
				return 1
			}
			return -1
		}
		return cmp.Or(strings.Compare(ka.day, kb.day), strings.Compare(ka.time, kb.time),
			cmp.Compare(a.priority(), b.priority()), byPosition(a, b))
	})
}

// treeOrder is a project's or the Inbox's order: tasks by position, each one's subtasks right after
// it, by position too. A subtask whose parent is not among tasks stands on its own.
func treeOrder(tasks []Task) []Task {
	ids := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		ids[t.ID] = true
	}
	children := map[string][]Task{}
	var roots []Task
	for _, t := range tasks {
		if t.ParentID != "" && t.ParentID != t.ID && ids[t.ParentID] {
			children[t.ParentID] = append(children[t.ParentID], t)
		} else {
			roots = append(roots, t)
		}
	}
	slices.SortFunc(roots, byPosition)
	out := make([]Task, 0, len(tasks))
	seen := make(map[string]bool, len(tasks))
	var walk func(Task, int)
	walk = func(t Task, depth int) {
		if seen[t.ID] || depth > maxParents {
			return
		}
		seen[t.ID] = true
		out = append(out, t)
		kids := children[t.ID]
		slices.SortFunc(kids, byPosition)
		for _, k := range kids {
			walk(k, depth+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	// A cycle of parents leaves its tasks unreached: they still show, at the end.
	for _, t := range tasks {
		if !seen[t.ID] {
			out = append(out, t)
		}
	}
	return out
}

// depths is how far each task of list, in tree order, sits under a parent shown before it in the same
// list: 1 under a parent that is itself 0, and so on. A task whose parent is not in list is 0, as is
// every task not a subtask.
func depths(list []Task) map[string]int {
	out := make(map[string]int, len(list))
	for _, t := range list {
		d := 0
		if p, ok := out[t.ParentID]; ok && t.ParentID != "" && t.ParentID != t.ID {
			d = p + 1
		}
		out[t.ID] = d
	}
	return out
}
