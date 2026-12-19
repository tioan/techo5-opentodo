package main

import (
	"strings"
	"time"
)

// snapshot is what one round of asking the server gave: the open tasks and the projects.
type snapshot struct {
	Tasks    []Task
	Projects []Project
	At       time.Time
	KeepOpen bool // the account keeps the subtasks of a completed task open
}

// projectList is one project chosen in the settings, with its open tasks in its order. InToday is how
// many of them are left out because Today shows them already.
type projectList struct {
	Project Project
	Tasks   []Task
	InToday int
}

// board is every list the settings ask for, worked out for one moment.
type board struct {
	Today, Overdue []Task // Today's tasks in its order, Overdue the earlier part of them
	ShowInbox      bool
	Inbox          []Task
	InboxInToday   int
	Projects       []projectList // the chosen projects, in the settings' order
	Missing        []string      // names in the settings no live, active project has
	CardProjects   []projectList // the card's projects (More), or the page's when it names none
	projectName    map[string]string
	tasks          map[string]Task // every task of the snapshot, by id, for a subtask's parent
}

// todayIn is the day it is at now in zone.
func todayIn(now time.Time, zone *time.Location) string { return now.In(zone).Format(dateLayout) }

// findProjects is the projects of the names given, in their order: by name (in any case) or by id,
// never an archived one; and the names no project has.
func findProjects(names []string, projects []Project) (found []Project, missing []string) {
	for _, name := range names {
		var hit *Project
		for i := range projects {
			p := &projects[i]
			if p.Archived {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(p.Name), name) || p.ID == name {
				hit = p
				break
			}
		}
		if hit == nil {
			missing = append(missing, name)
			continue
		}
		dup := false
		for _, f := range found {
			dup = dup || f.ID == hit.ID
		}
		if !dup {
			found = append(found, *hit)
		}
	}
	return found, missing
}

// buildBoard works out the lists of cfg from s, at now in zone; skip are tasks not to show (being
// marked done).
func buildBoard(cfg config, s *snapshot, now time.Time, zone *time.Location, skip map[string]bool) board {
	b := board{projectName: map[string]string{}}
	if s == nil {
		return b
	}
	today := todayIn(now, zone)
	archived := map[string]bool{}
	for _, p := range s.Projects {
		b.projectName[p.ID] = p.Name
		if p.Archived {
			archived[p.ID] = true
		}
	}
	byID := make(map[string]Task, len(s.Tasks))
	for _, t := range s.Tasks {
		byID[t.ID] = t
	}
	b.tasks = byID
	var tasks []Task
	for _, t := range s.Tasks {
		if t.open() && !skip[t.ID] {
			tasks = append(tasks, t)
		}
	}

	inTodayList := map[string]bool{}
	for _, t := range tasks {
		if inToday(t, today, zone) && !archived[t.ProjectID] {
			b.Today = append(b.Today, t)
			inTodayList[t.ID] = true
		}
	}
	sortToday(b.Today, zone)
	for _, t := range b.Today {
		if overdue(t, today, zone) {
			b.Overdue = append(b.Overdue, t)
		}
	}

	// rest is a list's tasks without those Today shows, unless the settings repeat them, and how many
	// were left out.
	rest := func(list []Task) ([]Task, int) {
		if cfg.Repeat {
			return list, 0
		}
		var out []Task
		n := 0
		for _, t := range list {
			if inTodayList[t.ID] {
				n++
				continue
			}
			out = append(out, t)
		}
		return out, n
	}

	var inbox []Task
	for _, t := range tasks {
		if inInbox(t, byID) {
			inbox = append(inbox, t)
		}
	}
	inbox = treeOrder(inbox)
	projectTasks := func(p Project) projectList {
		var list []Task
		for _, t := range tasks {
			if inProject(t, p.ID, today) {
				list = append(list, t)
			}
		}
		pl := projectList{Project: p}
		pl.Tasks, pl.InToday = rest(treeOrder(list))
		return pl
	}

	if cfg.Lists == listsInbox {
		b.ShowInbox = true
		b.Inbox, b.InboxInToday = rest(inbox)
	}
	if cfg.Lists == listsProjects {
		found, missing := findProjects(cfg.Projects, s.Projects)
		b.Missing = missing
		for _, p := range found {
			b.Projects = append(b.Projects, projectTasks(p))
		}
	}
	if cfg.Card == cardMore {
		if len(cfg.CardProjects) > 0 {
			found, _ := findProjects(cfg.CardProjects, s.Projects)
			for _, p := range found {
				b.CardProjects = append(b.CardProjects, projectTasks(p))
			}
		} else if b.ShowInbox {
			b.CardProjects = []projectList{{Project: Project{ID: ""}, Tasks: b.Inbox}}
		} else {
			b.CardProjects = b.Projects
		}
	}
	return b
}

// project is the name of a task's project, or "" for none.
func (b board) project(t Task) string { return b.projectName[t.ProjectID] }

// parent is a subtask's parent, when the snapshot has it.
func (b board) parent(t Task) (Task, bool) {
	if t.ParentID == "" || t.ParentID == t.ID {
		return Task{}, false
	}
	p, ok := b.tasks[t.ParentID]
	return p, ok
}

// openBelow is how many open tasks of tasks are under id, at any depth.
func openBelow(tasks []Task, id string) int {
	parents := make(map[string]string, len(tasks))
	for _, t := range tasks {
		parents[t.ID] = t.ParentID
	}
	n := 0
	for _, t := range tasks {
		if t.ID != id && t.open() && hasAbove(t.ID, parents, func(up string) bool { return up == id }) {
			n++
		}
	}
	return n
}

// asks is how many open subtasks Done on this task would complete with it: above 0, it asks first.
// A recurring task moves on instead, and an account that keeps open subtasks completes none.
func (s *snapshot) asks(id string) int {
	if s == nil || s.KeepOpen {
		return 0
	}
	for _, t := range s.Tasks {
		if t.ID == id && t.recurring() {
			return 0
		}
	}
	return openBelow(s.Tasks, id)
}
