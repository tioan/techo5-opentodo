package main

import (
	"slices"
	"testing"
	"time"
)

var berlin = mustZone("Europe/Berlin")

func mustZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func ms(v float64) *float64 { return &v }
func prio(v int) *int       { return &v }

const today = "2026-12-16" // a Wednesday

func TestInTodayAndOverdue(t *testing.T) {
	for _, c := range []struct {
		name           string
		task           Task
		inToday, early bool
	}{
		{"due today", Task{Due: &Due{Date: today}}, true, false},
		{"due yesterday", Task{Due: &Due{Date: "2026-12-15"}}, true, true},
		{"due tomorrow", Task{Due: &Due{Date: "2026-12-17"}}, false, false},
		{"deadline today", Task{Deadline: today}, true, false},
		{"deadline passed", Task{Deadline: "2026-12-14"}, true, true},
		{"deadline passed, planned today", Task{Deadline: "2026-12-14", Due: &Due{Date: today}}, true, false},
		{"started today", Task{Start: today}, true, false},
		{"started before", Task{Start: "2026-12-01"}, true, false},
		{"starts later", Task{Start: "2026-12-20"}, false, false},
		{"someday", Task{Start: "someday"}, false, false},
		{"someday but due", Task{Start: "someday", Due: &Due{Date: today}}, true, false},
		{"done", Task{Due: &Due{Date: today}, CompletedAt: ms(1)}, false, false},
		{"deleted", Task{Due: &Due{Date: today}, DeletedAt: ms(1)}, false, false},
		{"nothing", Task{}, false, false},
		// 23:30 in New York on the 15th is the 16th in Berlin.
		{"zoned time moves the day", Task{Due: &Due{Date: "2026-12-15", Time: "23:30", TZ: "America/New_York"}}, true, false},
		{"zoned time a day ahead", Task{Due: &Due{Date: "2026-12-17", Time: "00:30", TZ: "Europe/Berlin"}}, false, false},
	} {
		if got := inToday(c.task, today, berlin); got != c.inToday {
			t.Errorf("%s: in Today %v, want %v", c.name, got, c.inToday)
		}
		if got := overdue(c.task, today, berlin); c.inToday && got != c.early {
			t.Errorf("%s: overdue %v, want %v", c.name, got, c.early)
		}
	}
}

func TestInbox(t *testing.T) {
	byID := map[string]Task{
		"placed":   {ID: "placed", ProjectID: "p"},
		"loose":    {ID: "loose"},
		"due":      {ID: "due", Due: &Due{Date: today}},
		"grand":    {ID: "grand", ParentID: "placed"},
		"orphan":   {ID: "orphan", ParentID: "missing"},
		"cycle_a":  {ID: "cycle_a", ParentID: "cycle_b"},
		"cycle_b":  {ID: "cycle_b", ParentID: "cycle_a"},
		"deadline": {ID: "deadline", Deadline: today},
	}
	for _, c := range []struct {
		task Task
		want bool
	}{
		{Task{ID: "a"}, true},
		{Task{ID: "b", ProjectID: "p"}, false},
		{Task{ID: "c", Due: &Due{Date: today}}, false},
		{Task{ID: "d", Start: "someday"}, false},
		{Task{ID: "e", CompletedAt: ms(5)}, false},
		{Task{ID: "f", ParentID: "loose"}, true},
		{Task{ID: "g", ParentID: "placed"}, false},
		{Task{ID: "h", ParentID: "grand"}, false}, // a grandparent placed
		{Task{ID: "i", ParentID: "orphan"}, true},
		{Task{ID: "j", ParentID: "cycle_a"}, true}, // a cycle ends
		{Task{ID: "k", Deadline: today}, true},     // a deadline does not place a task
		{Task{ID: "l", CompletedAt: ms(0)}, true},  // 0 is not done
	} {
		if got := inInbox(c.task, byID); got != c.want {
			t.Errorf("%s: in Inbox %v, want %v", c.task.ID, got, c.want)
		}
	}
}

func TestInProject(t *testing.T) {
	for _, c := range []struct {
		task Task
		want bool
	}{
		{Task{ProjectID: "p"}, true},
		{Task{ProjectID: "q"}, false},
		{Task{ProjectID: "p", Start: "someday"}, false},
		{Task{ProjectID: "p", Start: "2026-12-20"}, false},
		{Task{ProjectID: "p", Start: today}, true},
		{Task{ProjectID: "p", CompletedAt: ms(9)}, false},
	} {
		if got := inProject(c.task, "p", today); got != c.want {
			t.Errorf("%+v: %v, want %v", c.task, got, c.want)
		}
	}
}

func ids(ts []Task) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}

func TestSortToday(t *testing.T) {
	tasks := []Task{
		{ID: "undated", Start: today, Priority: prio(1)},
		{ID: "today_untimed_p4", Due: &Due{Date: today}, Position: 1},
		{ID: "today_untimed_p1", Due: &Due{Date: today}, Priority: prio(1), Position: 2},
		{ID: "today_0800", Due: &Due{Date: today, Time: "08:00"}},
		{ID: "today_1900", Due: &Due{Date: today, Time: "19:00"}},
		{ID: "yesterday", Due: &Due{Date: "2026-12-15"}},
		{ID: "b_tie", Due: &Due{Date: today}, Priority: prio(4), Position: 1},
	}
	sortToday(tasks, berlin)
	want := []string{"yesterday", "today_0800", "today_1900", "today_untimed_p1", "b_tie", "today_untimed_p4", "undated"}
	if got := ids(tasks); !slices.Equal(got, want) {
		t.Errorf("order %v\nwant %v", got, want)
	}
}

func TestTreeOrder(t *testing.T) {
	tasks := []Task{
		{ID: "b", Position: 2},
		{ID: "a", Position: 1},
		{ID: "a2", ParentID: "a", Position: 9},
		{ID: "a1", ParentID: "a", Position: 3},
		{ID: "a1x", ParentID: "a1", Position: 1},
		{ID: "lost", ParentID: "gone", Position: 1.5},
		{ID: "c1", ParentID: "c2"},
		{ID: "c2", ParentID: "c1"},
	}
	want := []string{"a", "a1", "a1x", "a2", "lost", "b", "c1", "c2"}
	if got := ids(treeOrder(tasks)); !slices.Equal(got, want) {
		t.Errorf("order %v\nwant %v", got, want)
	}
}

func TestNormalizeServer(t *testing.T) {
	for in, want := range map[string]string{
		"":                                 "",
		"192.168.1.20:8093":                "http://192.168.1.20:8093",
		" http://192.168.1.20:8093/ ":      "http://192.168.1.20:8093",
		"https://todo.example.com/api/v1/": "https://todo.example.com",
		"https://example.com/todo/api/v1":  "https://example.com/todo",
		"todo.local/?x=1#y":                "http://todo.local",
	} {
		got, err := normalizeServer(in)
		if err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"ftp://x", "http://user:pw@x", "http://", "http://:80"} {
		if got, err := normalizeServer(in); err == nil {
			t.Errorf("%q taken as %q", in, got)
		}
	}
}

func TestSplitNames(t *testing.T) {
	if got := splitNames(" Haushalt, ,garten,Garten ,Lab"); !slices.Equal(got, []string{"Haushalt", "garten", "Lab"}) {
		t.Errorf("%q", got)
	}
}

func TestParseConfig(t *testing.T) {
	c := parseConfig(map[string]any{"server": "192.168.1.20:8093", "token": " ot_x ", "lists": "nonsense", "repeat": true})
	if c.Server != "http://192.168.1.20:8093" || c.Token != "ot_x" || c.Lists != listsToday || c.Card != cardOff || !c.Repeat {
		t.Errorf("%+v", c)
	}
	if !c.configured() || (config{Server: "x"}).configured() {
		t.Error("configured")
	}
}

func TestDueHint(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, berlin) // Wednesday
	for _, c := range []struct {
		task   Task
		en, de string
	}{
		{Task{Due: &Due{Date: "2026-12-11"}}, "since Fri", "seit Fr."},
		{Task{Due: &Due{Date: "2026-12-01"}}, "since Dec 1", "seit 1.12."},
		{Task{Deadline: "2026-12-15"}, "since Tue", "seit Di."},
		{Task{Due: &Due{Date: today, Time: "19:00"}}, "by 7:00 PM", "bis 19:00"},
		{Task{Due: &Due{Date: today}}, "", ""},
		{Task{Due: &Due{Date: "2026-12-19"}}, "Sat", "Sa."},
		{Task{Due: &Due{Date: "2026-12-19", Time: "09:30"}}, "Sat 9:30 AM", "Sa. 09:30"},
		{Task{Due: &Due{Date: "2026-12-30"}}, "Dec 30", "30.12."},
		{Task{Due: &Due{Date: "2027-01-05"}}, "Jan 5, 2027", "5.1.2027"},
		{Task{Deadline: "2026-12-18"}, "Fri", "Fr."},
		{Task{Start: today}, "", ""},
	} {
		for _, l := range []struct {
			x    *texts
			want string
		}{{&english, c.en}, {&german, c.de}} {
			r := render{x: l.x, now: now, zone: berlin}
			if got := r.dueHint(c.task); got != l.want {
				t.Errorf("%+v: %q, want %q", c.task, got, l.want)
			}
		}
	}
	r := render{x: &english, now: now, zone: berlin, clock24: true}
	if got := r.dueHint(Task{Due: &Due{Date: today, Time: "19:00"}}); got != "by 19:00" {
		t.Errorf("24-hour clock: %q", got)
	}
}

func TestCleanAndCut(t *testing.T) {
	if got := cleanText("Buy​ milk\n\tnow‮"); got != "Buy milk now" {
		t.Errorf("%q", got)
	}
	if got := cut("abcdef", 4); got != "abc…" {
		t.Errorf("%q", got)
	}
	if got := textsFor("de-CH"); got != &german {
		t.Error("de-CH is German")
	}
	if got := textsFor("fr"); got != &english {
		t.Error("fr falls back to English")
	}
}
