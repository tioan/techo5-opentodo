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
	Name  string
	Scope string
}

// me is /api/v1/me.
func (c *otClient) me(ctx context.Context) (account, error) {
	var m struct {
		User map[string]any `json:"user"`
		Auth struct {
			Scope string `json:"scope"`
		} `json:"auth"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/me", nil, maxBody, decodeInto(&m)); err != nil {
		return account{}, err
	}
	a := account{Scope: m.Auth.Scope}
	for _, key := range []string{"display_name", "name", "email"} {
		if s, ok := m.User[key].(string); ok && strings.TrimSpace(s) != "" {
			a.Name = strings.TrimSpace(s)
			break
		}
	}
	return a, nil
}

// tasks is every open, live task the account can read. The list is read one task at a time, so the
// completed ones it also holds never take memory together.
func (c *otClient) tasks(ctx context.Context) ([]Task, error) {
	var out []Task
	err := c.do(ctx, http.MethodGet, "/api/v1/tasks", nil, maxTasksBody, func(r io.Reader) error {
		return eachInList(r, "tasks", func(dec *json.Decoder) error {
			var t Task
			if err := dec.Decode(&t); err != nil {
				return err
			}
			if t.open() && t.ID != "" {
				out = append(out, t)
			}
			return nil
		})
	})
	return out, err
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

// complete marks a task done, as of at. A recurring task stays open and moves to its next date on the
// server's side, so this cannot be undone by sending it back: the add-on's undo never sends it.
func (c *otClient) complete(ctx context.Context, id string, at time.Time) error {
	return c.do(ctx, http.MethodPatch, "/api/v1/tasks/"+url.PathEscape(id),
		map[string]any{"completed_at": at.UnixMilli()}, maxBody, nil)
}
