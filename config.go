package main

import (
	"errors"
	"net/url"
	"slices"
	"strings"
)

// The options of the select settings, word for word as addon.json lists them (addon_test.go holds the
// two to each other).
const (
	listsToday    = "Today"
	listsInbox    = "Today and Inbox"
	listsProjects = "Today and projects"

	cardOff     = "Off"
	cardLine    = "Line"
	cardCompact = "Compact"
	cardMore    = "More"
)

var (
	listOptions = []string{listsToday, listsInbox, listsProjects}
	cardOptions = []string{cardOff, cardLine, cardCompact, cardMore}
)

// maxNames is the most project names a setting is read for.
const maxNames = 16

// config is the add-on's settings, read.
type config struct {
	Server       string // the server's base URL, normalized; "" when not set or not an address
	ServerErr    error  // why the address given is not one
	Token        string
	Lists        string
	Projects     []string
	Repeat       bool
	Card         string
	CardProjects []string
}

// configured is whether there is enough to ask the server.
func (c config) configured() bool { return c.Server != "" && c.Token != "" }

// equal is whether two configs say the same.
func (c config) equal(o config) bool {
	return c.Server == o.Server && c.Token == o.Token && c.Lists == o.Lists && c.Repeat == o.Repeat &&
		c.Card == o.Card && slices.Equal(c.Projects, o.Projects) && slices.Equal(c.CardProjects, o.CardProjects)
}

// parseConfig reads the settings' values, as hello, the settings event or a test gives them. A select
// left unset reads as its first option, which is what the setup page shows for it.
func parseConfig(values map[string]any) config {
	str := func(key string) string {
		s, _ := values[key].(string)
		return strings.TrimSpace(s)
	}
	c := config{Token: str("token"), Lists: listsToday, Card: cardOff}
	c.Server, c.ServerErr = normalizeServer(str("server"))
	if s := str("lists"); slices.Contains(listOptions, s) {
		c.Lists = s
	}
	if s := str("card"); slices.Contains(cardOptions, s) {
		c.Card = s
	}
	c.Repeat, _ = values["repeat"].(bool)
	c.Projects = splitNames(str("projects"))
	c.CardProjects = splitNames(str("card_projects"))
	return c
}

// normalizeServer is the base URL of an OpenTodo server as the owner may type it: http:// is added
// when no scheme is given, and a trailing slash or /api/v1 is taken off, as are a query and a fragment.
func normalizeServer(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("not an address")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("the address starts with http:// or https://")
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", errors.New("the address has no host")
	}
	if u.User != nil {
		return "", errors.New("the address holds a user name; the token goes in its own field")
	}
	path := strings.TrimRight(u.Path, "/")
	path = strings.TrimSuffix(path, "/api/v1")
	path = strings.TrimRight(path, "/")
	return u.Scheme + "://" + u.Host + path, nil
}

// splitNames is a comma-separated list of names, trimmed, without empty ones or one given twice (in
// any case), at most maxNames.
func splitNames(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		name := strings.TrimSpace(part)
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, name)
		if len(out) == maxNames {
			break
		}
	}
	return out
}
