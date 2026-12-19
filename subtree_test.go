package main

import (
	"context"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/tioan/techo5-opentodo/internal/fakeot"
)

// tree is a parent "a" with a subtask "b" and its own "c", a completed "d" with an open "e" below it,
// and a task of its own "x".
func tree(extra map[string]any) []map[string]any {
	task := func(id, parent string, done bool) map[string]any {
		t := map[string]any{"id": id, "title": id, "parent_id": nil, "completed_at": nil}
		if parent != "" {
			t["parent_id"] = parent
		}
		if done {
			t["completed_at"] = 1.0
		}
		return t
	}
	a := task("a", "", false)
	for k, v := range extra {
		a[k] = v
	}
	return []map[string]any{a, task("b", "a", false), task("c", "b", false), task("d", "a", true),
		task("e", "d", false), task("x", "", false)}
}

func TestCompleteSubtree(t *testing.T) {
	for name, tc := range map[string]struct {
		keep  bool
		extra map[string]any
		open  bool
		done  []string
		left  []string
	}{
		"with its subtasks": {done: []string{"b", "c", "e", "a"}, left: []string{"x"}},
		"keeping them":      {keep: true, done: []string{"a"}, left: []string{"x"}},
		"recurring":         {extra: map[string]any{"recurrence": "every day"}, open: true, done: []string{"a"}, left: []string{"a", "b", "c", "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			fake := fakeot.New("tok", time.Now(), time.UTC)
			fake.KeepOpen = tc.keep
			fake.SetTasks(tree(tc.extra))
			srv := httptest.NewServer(fake)
			defer srv.Close()
			c := newClient(srv.URL, "tok")
			ctx := context.Background()
			open, err := c.complete(ctx, "a", time.Now(), true)
			if err != nil || open != tc.open {
				t.Fatalf("open %v, err %v", open, err)
			}
			if got := fake.Done(); !slices.Equal(got, tc.done) {
				t.Errorf("sent %v, want %v", got, tc.done)
			}
			tasks, err := c.tasks(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(tasks); !slices.Equal(got, tc.left) {
				t.Errorf("listed %v, want %v", got, tc.left)
			}
		})
	}
}

func TestAsks(t *testing.T) {
	list := []Task{{ID: "a"}, {ID: "b", ParentID: "a"}, {ID: "c", ParentID: "b"}, {ID: "x"}}
	s := &snapshot{Tasks: list}
	for id, want := range map[string]int{"a": 2, "b": 1, "c": 0, "x": 0} {
		if got := s.asks(id); got != want {
			t.Errorf("%s asks for %d, want %d", id, got, want)
		}
	}
	s.KeepOpen = true
	if got := s.asks("a"); got != 0 {
		t.Errorf("keeping open subtasks, asks for %d", got)
	}
	list[0].Recurrence = []byte(`"every day"`)
	if got := (&snapshot{Tasks: list}).asks("a"); got != 0 {
		t.Errorf("a recurring task asks for %d", got)
	}
}
