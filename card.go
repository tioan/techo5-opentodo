package main

import (
	"fmt"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// Lines the card shows, under its header.
const (
	compactLines = 2
	moreLines    = 6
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
		root := addonapi.Column(r.cardHeader(n, -1))
		for i, t := range b.Today {
			if i == compactLines {
				break
			}
			root.Children = append(root.Children, r.cardLine("", t))
		}
		return &root, ""
	case cardMore:
		inbox := -1
		if b.ShowInbox {
			inbox = len(b.Inbox)
		}
		lines := make([]addonapi.Block, 0, moreLines)
		shown := map[string]bool{}
		for _, t := range b.Today {
			if len(lines) == moreLines {
				break
			}
			shown[t.ID] = true
			lines = append(lines, r.cardLine("", t))
		}
		for _, p := range b.CardProjects {
			prefix := cleanText(p.Project.Name)
			if p.Project.ID == "" {
				prefix = r.x.Inbox
			}
			for _, t := range p.Tasks {
				if len(lines) == moreLines {
					break
				}
				if shown[t.ID] {
					continue
				}
				shown[t.ID] = true
				lines = append(lines, r.cardLine(cut(prefix, 24), t))
			}
		}
		if len(lines) == 0 {
			return nil, ""
		}
		root := addonapi.Column(append([]addonapi.Block{r.cardHeader(n, inbox)}, lines...)...)
		return &root, ""
	}
	return nil, ""
}

// cardHeader is the card's top row: Today, and how many are open; with inbox at 0 or more, how many
// wait in the Inbox too.
func (r render) cardHeader(n, inbox int) addonapi.Block {
	title := addonapi.Text(r.x.Today)
	title.Bold, title.MaxLines = true, 1
	gap := addonapi.Spacer()
	gap.Weight = 1
	count := fmt.Sprintf(r.x.Open, n)
	if inbox > 0 {
		count += fmt.Sprintf(" · %s %d", r.x.Inbox, inbox)
	}
	c := small(count)
	c.MaxLines = 1
	return addonapi.Row(title, gap, c)
}

// cardLine is one task on the card, one line, with its project's name first when prefix is one and
// when it is due when it says something.
func (r render) cardLine(prefix string, t Task) addonapi.Block {
	words := r.title(t, maxCardTitle)
	if prefix != "" {
		words = prefix + ": " + words
	}
	if hint := r.dueHint(t); hint != "" {
		words += " · " + hint
	}
	line := addonapi.Text(cut(words, addonapi.MaxCardText))
	line.MaxLines = 1
	return line
}
