package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// What the add-on reads of OpenTodo's HTTP API (docs/api.md in OpenTodoApp/OpenTodo). Fields it does
// not use are not read; the API only grows within 1.x, so unknown fields are ignored.

// Due is a task's do-on date, with a wall time and its zone when it has them.
type Due struct {
	Date string `json:"date"`
	Time string `json:"time,omitempty"`
	TZ   string `json:"tz,omitempty"`
}

// Task is one OpenTodo task, as much of it as the add-on needs.
type Task struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	ProjectID   string   `json:"project_id"`
	ParentID    string   `json:"parent_id"`
	Due         *Due     `json:"due"`
	Deadline    string   `json:"deadline"`
	Start       string   `json:"start"`
	CompletedAt *float64 `json:"completed_at"`
	DeletedAt   *float64 `json:"deleted_at"`
	Priority    *int     `json:"priority"`
	Position    float64  `json:"position"`

	Recurrence json.RawMessage `json:"recurrence"`
}

// Project is one OpenTodo project.
type Project struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Archived  bool     `json:"archived"`
	DeletedAt *float64 `json:"deleted_at"`
}

// Limits on what is read from the server: a big account's task list is large, but never this large.
const (
	maxTasksBody = 32 << 20
	maxBody      = 1 << 20
)

// otClient talks to one OpenTodo server with one bearer token.
type otClient struct {
	base  string
	token string
	http  *http.Client
}

func newClient(base, token string) *otClient {
	return &otClient{base: base, token: token, http: &http.Client{Timeout: 30 * time.Second}}
}

// apiError is the server refusing a request, with its error envelope's code.
type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

// errNotOpenTodo is an address that answers, but not as OpenTodo does.
var errNotOpenTodo = errors.New("the address does not answer as OpenTodo")

// unreachableError is a request that got no answer.
type unreachableError struct{ err error }

func (e *unreachableError) Error() string { return "not reachable: " + e.err.Error() }
func (e *unreachableError) Unwrap() error { return e.err }

// failure is what went wrong, as the owner is told it.
type failure int

const (
	failNone failure = iota
	failUnreachable
	failNotOpenTodo
	failToken    // 401: missing, wrong or revoked
	failReadOnly // 403 insufficient_scope: a read token
	failOther
)

func classify(err error) failure {
	var api *apiError
	var down *unreachableError
	switch {
	case err == nil:
		return failNone
	case errors.As(err, &down):
		return failUnreachable
	case errors.Is(err, errNotOpenTodo):
		return failNotOpenTodo
	case errors.As(err, &api) && api.Status == http.StatusUnauthorized:
		return failToken
	case errors.As(err, &api) && api.Status == http.StatusForbidden && api.Code == "insufficient_scope":
		return failReadOnly
	}
	return failOther
}

// do sends one request; read gets the body of a 2xx answer.
func (c *otClient) do(ctx context.Context, method, path string, body any, limit int64, read func(io.Reader) error) error {
	var in io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		in = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, in)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return &unreachableError{ctx.Err()}
		}
		return &unreachableError{err}
	}
	defer resp.Body.Close()
	r := io.LimitReader(resp.Body, limit)
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(r, maxBody))
		var env struct {
			Error *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(b, &env) != nil || env.Error == nil {
			if resp.StatusCode == http.StatusUnauthorized {
				return &apiError{Status: resp.StatusCode, Code: "unauthorized"}
			}
			return fmt.Errorf("%w (HTTP %d)", errNotOpenTodo, resp.StatusCode)
		}
		return &apiError{Status: resp.StatusCode, Code: env.Error.Code, Message: env.Error.Message}
	}
	if read == nil {
		return nil
	}
	if err := read(r); err != nil {
		var down *unreachableError
		if errors.As(err, &down) {
			return err
		}
		if ctx.Err() != nil {
			return &unreachableError{ctx.Err()}
		}
		return fmt.Errorf("%w: %v", errNotOpenTodo, err)
	}
	return nil
}

func decodeInto(v any) func(io.Reader) error {
	return func(r io.Reader) error { return json.NewDecoder(r).Decode(v) }
}

// health is /healthz: the server's version, which it gives only with a valid token (withToken). An
// answer that is not OpenTodo's is errNotOpenTodo.
func (c *otClient) health(ctx context.Context, withToken bool) (string, error) {
	var h struct {
		Status  string  `json:"status"`
		Version *string `json:"version"`
	}
	asked := c
	if !withToken {
		asked = &otClient{base: c.base, http: c.http}
	}
	err := asked.do(ctx, http.MethodGet, "/healthz", nil, maxBody, decodeInto(&h))
	var api *apiError
	if errors.As(err, &api) {
		return "", fmt.Errorf("%w (%v)", errNotOpenTodo, err)
	}
	if err != nil {
		return "", err
	}
	if h.Status != "ok" || h.Version == nil {
		return "", errNotOpenTodo
	}
	return *h.Version, nil
}

// account is who the token signs in as, and what it may do.
type account struct {
	Name     string
	Scope    string
	KeepOpen bool // completing a task leaves its subtasks open (Complete subtasks with parent, off)
}

// me is /api/v1/me.
func (c *otClient) me(ctx context.Context) (account, error) {
	var m struct {
		User map[string]any `json:"user"`
		Auth struct {
			Scope string `json:"scope"`
		} `json:"auth"`
		KeepOpen bool `json:"keep_open_subtasks"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/me", nil, maxBody, decodeInto(&m)); err != nil {
		return account{}, err
	}
	a := account{Scope: m.Auth.Scope, KeepOpen: m.KeepOpen}
	for _, key := range []string{"display_name", "name", "email"} {
		if s, ok := m.User[key].(string); ok && strings.TrimSpace(s) != "" {
			a.Name = strings.TrimSpace(s)
			break
		}
	}
	return a, nil
}

// taskTree is the live tasks as far as their tree needs them: the open ones, and of the completed
// ones only each one's parent.
type taskTree struct {
	open []Task
	done map[string]string // a completed task's id to its parent's
}

// taskTree reads the task list one task at a time, so the completed ones it also holds never take
// memory together.
func (c *otClient) taskTree(ctx context.Context) (taskTree, error) {
	tree := taskTree{done: map[string]string{}}
	err := c.do(ctx, http.MethodGet, "/api/v1/tasks", nil, maxTasksBody, func(r io.Reader) error {
		return eachInList(r, "tasks", func(dec *json.Decoder) error {
			var t Task
			if err := dec.Decode(&t); err != nil {
				return err
			}
			switch {
			case t.ID == "":
			case t.open():
				tree.open = append(tree.open, t)
			case t.DeletedAt == nil || *t.DeletedAt == 0:
				tree.done[t.ID] = t.ParentID
			}
			return nil
		})
	})
	return tree, err
}

// tasks is every open task the account's lists show: without the kept ones, open under a completed
// task at any depth, which OpenTodo's apps show only inside that task.
func (c *otClient) tasks(ctx context.Context) ([]Task, error) {
	tree, err := c.taskTree(ctx)
	if err != nil {
		return nil, err
	}
	parents := tree.parents()
	var out []Task
	for _, t := range tree.open {
		kept := hasAbove(t.ID, parents, func(id string) bool { _, done := tree.done[id]; return done })
		if !kept {
			out = append(out, t)
		}
	}
	return out, nil
}

// parents is each live task's parent.
func (tree taskTree) parents() map[string]string {
	out := make(map[string]string, len(tree.open)+len(tree.done))
	for id, parent := range tree.done {
		out[id] = parent
	}
	for _, t := range tree.open {
		out[t.ID] = t.ParentID
	}
	return out
}

// hasAbove is whether a task above id, at any depth, matches. A missing parent ends the walk, and so does
// a cycle.
func hasAbove(id string, parents map[string]string, match func(string) bool) bool {
	up := parents[id]
	for range maxParents {
		if _, live := parents[up]; !live || up == id {
			return false
		}
		if match(up) {
			return true
		}
		up = parents[up]
	}
	return false
}

// projects is every live project the account can read, archived ones included.
func (c *otClient) projects(ctx context.Context) ([]Project, error) {
	var out []Project
	err := c.do(ctx, http.MethodGet, "/api/v1/projects", nil, maxTasksBody, func(r io.Reader) error {
		return eachInList(r, "projects", func(dec *json.Decoder) error {
			var p Project
			if err := dec.Decode(&p); err != nil {
				return err
			}
			if p.ID != "" && (p.DeletedAt == nil || *p.DeletedAt == 0) {
				out = append(out, p)
			}
			return nil
		})
	})
	return out, err
}

// eachInList calls each for every element of the array under key in the JSON object r holds, and
// skips every other key.
func eachInList(r io.Reader, key string, each func(*json.Decoder) error) error {
	dec := json.NewDecoder(r)
	if err := expectDelim(dec, '{'); err != nil {
		return err
	}
	found := false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		name, _ := tok.(string)
		if name != key {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return err
			}
			continue
		}
		found = true
		if err := expectDelim(dec, '['); err != nil {
			return err
		}
		for dec.More() {
			if err := each(dec); err != nil {
				return err
			}
		}
		if err := expectDelim(dec, ']'); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("the answer has no %s", key)
	}
	return nil
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		return fmt.Errorf("expected %q in the answer", want)
	}
	return nil
}

// complete marks a task done, as of at, and like OpenTodo's apps its open subtasks at every depth
// with it when cascade says so, unless the account keeps them open. A recurring task stays open and moves to its next date
// on the server's side, its subtasks left to the server, and open says so. None of this can be undone
// by sending it back: the add-on's undo never sends it.
//
// The REST API writes only what it is sent, so each subtask is a request of its own. They go before
// the task itself: a failure on the way leaves the task in its list, to be tapped again. A recurring
// task goes first, since only its answer says whether this was its last time.
func (c *otClient) complete(ctx context.Context, id string, at time.Time, cascade bool) (open bool, err error) {
	me, err := c.me(ctx)
	if err != nil {
		return false, err
	}
	var below []string
	recurring := false
	if cascade && !me.KeepOpen {
		tree, err := c.taskTree(ctx)
		if err != nil {
			return false, err
		}
		parents := tree.parents()
		for _, t := range tree.open {
			switch {
			case t.ID == id:
				recurring = t.recurring()
			case hasAbove(t.ID, parents, func(up string) bool { return up == id }):
				below = append(below, t.ID)
			}
		}
	}
	subtasks := func() error {
		for _, sub := range below {
			_, err := c.patchDone(ctx, sub, at)
			var api *apiError
			if errors.As(err, &api) && api.Status == http.StatusNotFound {
				continue // gone meanwhile
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	if !recurring {
		if err := subtasks(); err != nil {
			return false, err
		}
	}
	open, err = c.patchDone(ctx, id, at)
	if err != nil || open || !recurring {
		return open, err
	}
	return false, subtasks()
}

// patchDone sends one task's completion; open is whether the server's answer still has it open.
func (c *otClient) patchDone(ctx context.Context, id string, at time.Time) (open bool, err error) {
	var t struct {
		ID          string   `json:"id"`
		CompletedAt *float64 `json:"completed_at"`
	}
	err = c.do(ctx, http.MethodPatch, "/api/v1/tasks/"+url.PathEscape(id),
		map[string]any{"completed_at": at.UnixMilli()}, maxBody, decodeInto(&t))
	return err == nil && t.ID != "" && (t.CompletedAt == nil || *t.CompletedAt == 0), err
}
