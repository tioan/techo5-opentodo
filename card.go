package main

import (
	"fmt"
	"strings"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// Lines the card shows, under its header.
const (
	compactLines   = 2
	moreLines      = 6
	moreTodayLines = 1 // Today's lines on More, before the card's projects
)

// cardScene is the card over the clock as the settings ask for it, and its form ("" or
// addonapi.FormLine); nil when there is to be none: switched off, nothing to show, or nothing known.
func (r render) cardScene() (*addonapi.Block, string) {
	if r.cfg.Card == cardOff || !r.cfg.configured() || r.data == nil {
		return nil, ""
	}
	skip := map[string]bool{}
	for id := range r.marks {
		skip[id] = true
	}
	b := buildBoard(r.cfg, r.data, r.now, r.zone, skip)
	n := len(b.Today)
	switch r.cfg.Card {
	case cardLine:
		if n == 0 {
			return nil, ""
		}
		words := fmt.Sprintf(r.x.TodayCount, n) + " · " + r.title(b.Today[0], maxCardTitle)
		t := addonapi.Text(cut(words, addonapi.MaxCardText))
		t.MaxLines = 1
		root := addonapi.Row(t)
		return &root, addonapi.FormLine
	case cardCompact:
		if n == 0 {
			return nil, ""
		}
		root := addonapi.Column(r.cardHeader(n, nil))
		for i, t := range b.Today {
			if i == compactLines {
				break
			}
			root.Children = append(root.Children, r.cardLine("", t, false))
		}
		return &root, ""
	case cardMore:
		// The device cuts a card at its height (a Show 8 shows some three lines under the header, a
		// Show 5 one): the header counts every list, then one Today line, then the card's projects.
		var counts []string
		lines := make([]addonapi.Block, 0, moreLines)
		shown := map[string]bool{}
		for _, t := range b.Today {
			if len(lines) == moreTodayLines {
				break
			}
			shown[t.ID] = true
			lines = append(lines, r.cardLine("", t, false))
		}
		for _, p := range b.CardProjects {
			prefix := cleanText(p.Project.Name)
			if p.Project.ID == "" {
				prefix = r.x.Inbox
			}
			prefix = cut(prefix, 24)
			left := 0
			for _, t := range p.Tasks {
				if !shown[t.ID] {
					left++
				}
			}
			if left > 0 {
				counts = append(counts, fmt.Sprintf("%s %d", cut(prefix, 16), left))
			}
			here := map[string]bool{} // the project's tasks with a line, so far
			for _, t := range p.Tasks {
				if len(lines) == moreLines {
					break
				}
				if shown[t.ID] {
					continue
				}
				shown[t.ID] = true
				// A subtask right under its parent's line (the project's lines are in tree order)
				// is marked as one, without the project's name again.
				sub := t.ParentID != "" && here[t.ParentID]
				here[t.ID] = true
				lines = append(lines, r.cardLine(prefix, t, sub))
			}
		}
		if len(lines) == 0 {
			return nil, ""
		}
		root := addonapi.Column(append([]addonapi.Block{r.cardHeader(n, counts)}, lines...)...)
		return &root, ""
	}
	return nil, ""
}

// cardHeader is the card's top row: Today, and how many are open; and what counts says (the card's
// other lists, "Lab 3").
func (r render) cardHeader(n int, counts []string) addonapi.Block {
	title := addonapi.Text(r.x.Today)
	title.Bold, title.MaxLines = true, 1
	gap := addonapi.Spacer()
	gap.Weight = 1
	count := strings.Join(append([]string{fmt.Sprintf(r.x.Open, n)}, counts...), " · ")
	c := small(cut(count, addonapi.MaxCardText))
	c.MaxLines = 1
	return addonapi.Row(title, gap, c)
}

// cardLine is one task on the card, one line, with its project's name first when prefix is one and
// when it is due when it says something; a subtask under its parent's line (sub) with parentMark
// instead of the project's name.
func (r render) cardLine(prefix string, t Task, sub bool) addonapi.Block {
	words := r.title(t, maxCardTitle)
	if sub {
		words = parentMark + words
	} else if prefix != "" {
		words = prefix + ": " + words
	}
	if hint := r.dueHint(t); hint != "" {
		words += " · " + hint
	}
	line := addonapi.Text(cut(words, addonapi.MaxCardText))
	line.MaxLines = 1
	return line
}
