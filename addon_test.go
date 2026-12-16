package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/HuskerMinion/techo5/echod/pkg/addonapi"
)

// addon.json is what TECHO5's add-on catalog lists: it has to say what the code does.
func TestAddonJSON(t *testing.T) {
	b, err := os.ReadFile("addon.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ID           string            `json:"id"`
		Version      string            `json:"version"`
		Command      []string          `json:"command"`
		Ports        []json.RawMessage `json:"ports"`
		Root         bool              `json:"root"`
		MemoryMB     int               `json:"memory_mb"`
		API          int               `json:"api"`
		Capabilities []string          `json:"capabilities"`
		Settings     addonapi.Settings `json:"settings"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "techo5-opentodo" || !slices.Equal(m.Command, []string{"techo5-opentodo"}) || m.Root || len(m.Ports) != 0 {
		t.Errorf("id/command/root/ports: %+v", m)
	}
	if m.Version == "" || strings.HasPrefix(m.Version, "v") {
		t.Errorf("version %q: X.Y.Z, without a v", m.Version)
	}
	if m.API != addonapi.Version || !slices.Equal(m.Capabilities, []string{addonapi.CapSettings, addonapi.CapScreen}) || m.MemoryMB < 10 {
		t.Errorf("api %d, capabilities %v, memory %d", m.API, m.Capabilities, m.MemoryMB)
	}
	if err := m.Settings.Valid(); err != nil {
		t.Fatal(err)
	}
	if !m.Settings.Test {
		t.Error("no Test button")
	}
	var keys []string
	for _, f := range m.Settings.Fields {
		keys = append(keys, f.Key)
	}
	if want := []string{"server", "token", "lists", "projects", "repeat", "card", "card_projects"}; !slices.Equal(keys, want) {
		t.Errorf("settings %v, want %v", keys, want)
	}
	// The selects' options are the ones the code reads.
	for key, want := range map[string][]string{"lists": listOptions, "card": cardOptions} {
		f, _ := m.Settings.Field(key)
		if !slices.Equal(f.Options, want) {
			t.Errorf("%s: options %v, the code reads %v", key, f.Options, want)
		}
	}
	// Values a device would save for them are read as meant.
	values := map[string]any{"server": "http://192.168.1.20:8093", "token": "ot_abc", "lists": listsProjects,
		"projects": "Haushalt, Lab", "repeat": true, "card": cardMore, "card_projects": "Garten"}
	for _, f := range m.Settings.Fields {
		if err := f.Check(values[f.Key]); err != nil {
			t.Errorf("%s: %v", f.Key, err)
		}
	}
	c := parseConfig(values)
	if !c.configured() || c.Lists != listsProjects || c.Card != cardMore || !c.Repeat || len(c.Projects) != 2 || len(c.CardProjects) != 1 {
		t.Errorf("read as %+v", c)
	}
}
