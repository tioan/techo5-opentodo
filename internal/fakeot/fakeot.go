// Package fakeot is a small stand-in for an OpenTodo server: the routes techo5-opentodo uses, with
// sample tasks dated from the day it is made. It serves cmd/fakeopentodo and the tests.
package fakeot

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Server is the fake OpenTodo server; it is an http.Handler.
type Server struct {
	Token    string // the full access token it takes
	ReadOnly string // a read token it takes, which may not change anything
	Version  string
	User     string
	KeepOpen bool // the account keeps open subtasks

	mu       sync.Mutex
	tasks    []map[string]any
	projects []map[string]any
	patches  []string // the ids of tasks marked done, in order
	fail     int      // answer this status to everything but /healthz, when set
}

// New is a server with the sample data, its dates counted from now in zone.
func New(token string, now time.Time, zone *time.Location) *Server {
	s := &Server{Token: token, Version: "1.4.2", User: "Anna"}
	s.tasks, s.projects = Sample(now, zone)
	return s
}

// Sample is the sample tasks and projects: a household's, a garden's and a home lab's, in German.
func Sample(now time.Time, zone *time.Location) (tasks, projects []map[string]any) {
	day := func(d int) string { return now.In(zone).AddDate(0, 0, d).Format("2006-01-02") }
	projects = []map[string]any{
		{"id": "p_haushalt", "name": "Haushalt", "archived": false, "position": 1000},
		{"id": "p_einkauf", "name": "Einkauf", "archived": false, "position": 2000},
		{"id": "p_lab", "name": "Lab", "archived": false, "position": 3000},
		{"id": "p_garten", "name": "Garten", "archived": false, "position": 4000},
		{"id": "p_alt", "name": "Umzug 2025", "archived": true, "position": 5000},
	}
	pos := 0.0
	task := func(id, title, project string, fields map[string]any) map[string]any {
		pos += 1000
		t := map[string]any{"id": id, "title": title, "project_id": nil, "parent_id": nil, "due": nil,
			"deadline": nil, "start": nil, "completed_at": nil, "deleted_at": nil, "priority": 4, "position": pos,
			"labels": []string{}, "fields": map[string]any{}}
		if project != "" {
			t["project_id"] = project
		}
		for k, v := range fields {
			t[k] = v
		}
		return t
	}
	due := func(d int, clock string) map[string]any {
		m := map[string]any{"date": day(d)}
		if clock != "" {
			m["time"] = clock
		}
		return m
	}
	tasks = []map[string]any{
		task("t01", "Steuererklärung abgeben", "", map[string]any{"due": due(-3, ""), "priority": 1}),
		task("t02", "Rechnung Stadtwerke bezahlen", "p_haushalt", map[string]any{"due": due(-1, "")}),
		task("t03", "Tomaten gießen", "p_garten", map[string]any{"due": due(0, "08:00"), "priority": 2}),
		task("t04", "Müll rausbringen", "p_haushalt", map[string]any{"due": due(0, "19:00")}),
		task("t05", "Milch, Brot, Eier", "p_einkauf", map[string]any{"due": due(0, "")}),
		task("t06", "Router-Firmware prüfen", "p_lab", map[string]any{"start": day(0)}),
		task("t07", "Idee: Regal für den Flur", "", nil),
		task("t08", "Fahrradschloss ölen", "", nil),
		task("t09", "enc:v1:QmFzZTY0IGRhdGE", "", nil),
		task("t10", "Fenster putzen", "p_haushalt", map[string]any{"due": due(2, "")}),
		task("t11", "Keller aufräumen", "p_haushalt", nil),
		task("t12", "Kisten beschriften", "p_haushalt", map[string]any{"parent_id": "t11"}),
		task("t13", "Glühbirnen E27", "p_einkauf", nil),
		task("t14", "Kaffeebohnen", "p_einkauf", nil),
		task("t15", "Backup testen", "p_lab", map[string]any{"deadline": day(5)}),
		task("t16", "Kabel beschriften", "p_lab", nil),
		task("t17", "3D-Drucker kalibrieren", "p_lab", map[string]any{"start": "someday"}),
		task("t18", "Hecke schneiden", "p_garten", map[string]any{"due": due(9, "")}),
		task("t19", "Rasenmäher warten", "p_garten", nil),
		task("t20", "Blumenzwiebeln setzen", "p_garten", map[string]any{"start": day(3)}),
		task("t21", "Altes Konto kündigen", "p_alt", map[string]any{"due": due(-10, "")}),
		task("t22", "Wasserfilter tauschen", "p_haushalt", map[string]any{"completed_at": now.UnixMilli() - 3600_000}),
		task("t23", "Etiketten drucken", "p_haushalt", map[string]any{"parent_id": "t12"}),
		task("t24", "Belege sammeln", "", map[string]any{"parent_id": "t01", "due": due(0, "")}),
	}
	return tasks, projects
}

// Done is the ids of the tasks marked done, in order.
func (s *Server) Done() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.patches...)
}

// Fail has the server answer status to every request but /healthz; 0 lets it answer again.
func (s *Server) Fail(status int) {
	s.mu.Lock()
	s.fail = status
	s.mu.Unlock()
}

// SetTasks replaces the tasks.
func (s *Server) SetTasks(tasks []map[string]any) {
	s.mu.Lock()
	s.tasks = tasks
	s.mu.Unlock()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func refuse(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// scope is the token's scope, or "" for none valid.
func (s *Server) scope(r *http.Request) string {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	switch {
	case !ok || tok == "":
		return ""
	case tok == s.Token:
		return "full"
	case s.ReadOnly != "" && tok == s.ReadOnly:
		return "read"
	}
	return ""
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	scope := s.scope(r)
	if r.URL.Path == "/healthz" && r.Method == http.MethodGet {
		version := ""
		if scope != "" {
			version = s.Version
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": version, "app_sign_in": true})
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
		http.NotFound(w, r)
		return
	}
	if s.fail != 0 {
		refuse(w, s.fail, "internal", "the fake fails as asked")
		return
	}
	if scope == "" {
		refuse(w, http.StatusUnauthorized, "unauthorized", "missing or invalid token")
		return
	}
	switch path := strings.TrimPrefix(r.URL.Path, "/api/v1/"); {
	case path == "me" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"user": map[string]any{"id": "u1", "name": s.User, "email": "anna@example.com", "role": "owner"},
			"auth": map[string]any{"method": "token", "scope": scope, "token_id": "k1", "token_name": "kitchen"}, "keep_open_subtasks": s.KeepOpen})
	case path == "tasks" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"tasks": s.tasks})
	case path == "projects" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"projects": s.projects})
	case strings.HasPrefix(path, "tasks/") && r.Method == http.MethodPatch:
		if scope != "full" {
			refuse(w, http.StatusForbidden, "insufficient_scope", "this token may only read")
			return
		}
		id := strings.TrimPrefix(path, "tasks/")
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			refuse(w, http.StatusBadRequest, "invalid_input", "not JSON")
			return
		}
		for _, t := range s.tasks {
			if t["id"] == id {
				for k, v := range body {
					if k == "completed_at" && t["recurrence"] != nil {
						continue // a recurring task stays open and moves on
					}
					t[k] = v
				}
				s.patches = append(s.patches, id)
				writeJSON(w, http.StatusOK, t)
				return
			}
		}
		refuse(w, http.StatusNotFound, "not_found", "no such task")
	default:
		refuse(w, http.StatusNotFound, "not_found", "unknown API route: "+r.Method+" "+r.URL.Path)
	}
}
