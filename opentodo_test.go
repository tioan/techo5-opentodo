package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"

	"github.com/tioan/techo5-opentodo/internal/fakeot"
)

func fakeServer(t *testing.T) (*fakeot.Server, *httptest.Server) {
	t.Helper()
	f := fakeot.New("good", time.Now(), berlin)
	f.ReadOnly = "reader"
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func TestClient(t *testing.T) {
	f, srv := fakeServer(t)
	ctx := context.Background()
	c := newClient(srv.URL, "good")
	tasks, err := c.tasks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 23 { // the completed one is not kept
		t.Errorf("%d tasks", len(tasks))
	}
	projects, err := c.projects(ctx)
	if err != nil || len(projects) != 5 || !projects[4].Archived {
		t.Fatalf("projects %+v %v", projects, err)
	}
	if v, err := c.health(ctx, true); err != nil || v != "1.4.2" {
		t.Errorf("health %q %v", v, err)
	}
	if v, err := c.health(ctx, false); err != nil || v != "" {
		t.Errorf("health without the token %q %v", v, err)
	}
	if _, err := c.complete(ctx, "t05", time.Now(), true); err != nil {
		t.Fatal(err)
	}
	if got := f.Done(); len(got) != 1 || got[0] != "t05" {
		t.Errorf("done %v", got)
	}

	for _, cl := range []struct {
		c    *otClient
		want failure
	}{
		{newClient(srv.URL, "bad"), failToken},
		{newClient("http://127.0.0.1:1", "good"), failUnreachable},
	} {
		if _, err := cl.c.tasks(ctx); classify(err) != cl.want {
			t.Errorf("%s: %v (%v)", cl.c.base, classify(err), err)
		}
	}
	if _, err := newClient(srv.URL, "reader").complete(ctx, "t06", time.Now(), true); classify(err) != failReadOnly {
		t.Errorf("read token: %v", err)
	}
	// Something else at the address: a web page, or JSON that is not OpenTodo's.
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.Write([]byte(`{"status":"pass"}`))
			return
		}
		w.Write([]byte("<html>router</html>"))
	}))
	defer page.Close()
	if _, err := newClient(page.URL, "x").health(ctx, false); classify(err) != failNotOpenTodo {
		t.Errorf("health of another server: %v", err)
	}
	if _, err := newClient(page.URL, "x").tasks(ctx); classify(err) != failNotOpenTodo {
		t.Errorf("tasks of another server: %v", err)
	}
}

func TestSettingsTest(t *testing.T) {
	_, srv := fakeServer(t)
	ctx := context.Background()
	values := func(kv ...any) map[string]any {
		m := map[string]any{"server": srv.URL, "token": "good"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	for _, c := range []struct {
		name   string
		values map[string]any
		saved  config
		ok     bool
		text   string
	}{
		{"fine", values(), config{}, true, "OpenTodo 1.4.2, signed in as Anna"},
		{"saved token", values("token", ""), config{Token: "good"}, true, "OpenTodo 1.4.2, signed in as Anna"},
		{"no address", map[string]any{}, config{}, false, english.TestNoServer},
		{"bad address", values("server", "ftp://x"), config{}, false, "The OpenTodo address: the address starts with http:// or https://"},
		{"no token", values("token", ""), config{}, false, "OpenTodo answers; set an API token"},
		{"wrong token", values("token", "nope"), config{}, false, "OpenTodo refuses the API token"},
		{"read token", values("token", "reader"), config{}, false, "OpenTodo 1.4.2, signed in as Anna. Read-only token: Done needs a Full access token"},
		{"unreachable", values("server", "http://127.0.0.1:1"), config{}, false, "OpenTodo not reachable"},
		{"projects", values("lists", listsProjects, "projects", "haushalt, Lab, Nirgends", "card", cardMore, "card_projects", "Garten, Umzug 2025"),
			config{}, false, "OpenTodo 1.4.2, signed in as Anna. Projects found: Haushalt, Lab, Garten; not found: Nirgends, Umzug 2025"},
		{"projects not asked for", values("projects", "Nirgends"), config{}, true, "OpenTodo 1.4.2, signed in as Anna"},
	} {
		ok, text := testSettings(ctx, c.values, c.saved, &english, newClient)
		if ok != c.ok || text != c.text {
			t.Errorf("%s: %v %q\nwant %v %q", c.name, ok, text, c.ok, c.text)
		}
	}

	// Long names: the answer stays within what the setup page shows.
	var long []string
	for i := range 12 {
		long = append(long, fmt.Sprintf("Haushalt %d %s", i, strings.Repeat("x", 30)))
	}
	ok, text := testSettings(ctx, values("lists", listsProjects, "projects", strings.Join(long, ",")+",Lab"), config{}, &german, newClient)
	if ok || len([]rune(text)) > addonapi.MaxTestAnswer || !strings.HasPrefix(text, "OpenTodo 1.4.2, angemeldet als Anna. Projekte gefunden: 1; nicht gefunden: Haushalt 0") {
		t.Errorf("long: %v %q", ok, text)
	}
}
