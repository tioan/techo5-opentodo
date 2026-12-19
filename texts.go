package main

import (
	"fmt"
	"strings"
	"time"
)

// texts are the words the add-on shows, in one language.
type texts struct {
	All, Today, Inbox, Overdue string
	Done, Undo                 string
	Yes, Cancel                string // the answers to the question before subtasks are completed
	AskOne, AskMany            string // that question, for one open subtask and for N
	NothingToday, NothingOpen  string
	Loading                    string
	NotConfigured              string
	TooMuch                    string // the page does not fit the device
	Encrypted, NoTitle         string
	ReadOnly, TokenWrong       string
	Unreachable, NotOpenTodo   string
	CompleteFailed             string
	ServerError                string
	NotUpdated                 string // with the time of the last update and why
	More                       string // N more
	MoreInToday                string // N more in Today
	Open                       string // N open
	TodayCount                 string // N today
	Since, By                  string // since Fri, by 19:00
	weekdays                   [7]string
	date                       func(time.Time, bool) string // a day, with its year or not
	clock                      func(hour, minute int, clock24 bool) string

	// The settings test's answers.
	TestNoServer, TestNoToken, TestSignedIn, TestAs, TestFound, TestNotFound, TestNone string
	TestBadServer                                                                      string
}

var english = texts{
	All: "All", Today: "Today", Inbox: "Inbox", Overdue: "Overdue",
	Done: "Done", Undo: "Undo",
	Yes: "All", Cancel: "Cancel",
	AskOne: "Complete 1 open subtask too?", AskMany: "Complete %d open subtasks too?",
	NothingToday: "Nothing for today", NothingOpen: "Nothing open",
	Loading:       "Asking OpenTodo…",
	NotConfigured: "Set the OpenTodo address and an API token on this device's setup page, on the add-on's card under Add-ons.",
	TooMuch:       "Too much to show on this page: choose fewer projects in the settings.",
	Encrypted:     "Encrypted task", NoTitle: "(no title)",
	ReadOnly: "Read-only token: Done needs a Full access token", TokenWrong: "OpenTodo refuses the API token",
	Unreachable: "OpenTodo not reachable", NotOpenTodo: "The address does not answer as OpenTodo",
	CompleteFailed: "Could not mark it done", ServerError: "OpenTodo answered with an error",
	TestNoServer: "Set the OpenTodo address, such as http://192.168.1.20:8093", TestBadServer: "The OpenTodo address: %s",
	TestNoToken: "%s answers; set an API token", TestSignedIn: "OpenTodo %s", TestAs: ", signed in as %s",
	TestFound: "Projects found: %s", TestNotFound: "not found: %s", TestNone: "none",
	NotUpdated: "Not updated since %s: %s",
	More:       "%d more", MoreInToday: "%d more in Today",
	Open: "%d open", TodayCount: "%d today",
	Since: "since %s", By: "by %s",
	weekdays: [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
	date: func(t time.Time, year bool) string {
		if year {
			return t.Format("Jan 2, 2006")
		}
		return t.Format("Jan 2")
	},
	clock: func(h, m int, clock24 bool) string {
		if clock24 {
			return fmt.Sprintf("%02d:%02d", h, m)
		}
		return time.Date(2000, 1, 1, h, m, 0, 0, time.UTC).Format("3:04 PM")
	},
}

var german = texts{
	All: "Alles", Today: "Heute", Inbox: "Inbox", Overdue: "Überfällig",
	Done: "Erledigt", Undo: "Rückgängig",
	Yes: "Alle", Cancel: "Abbrechen",
	AskOne: "1 offene Unteraufgabe miterledigen?", AskMany: "%d offene Unteraufgaben miterledigen?",
	NothingToday: "Nichts für heute", NothingOpen: "Nichts offen",
	Loading:       "Frage OpenTodo…",
	NotConfigured: "Adresse und API-Token von OpenTodo auf der Einrichtungsseite dieses Geräts eintragen, in der Karte des Add-ons unter Add-ons.",
	TooMuch:       "Zu viel für diese Seite: in den Einstellungen weniger Projekte wählen.",
	Encrypted:     "Verschlüsselte Aufgabe", NoTitle: "(ohne Titel)",
	ReadOnly: "Nur Lese-Token: Erledigt braucht ein Token mit vollem Zugriff", TokenWrong: "OpenTodo lehnt das API-Token ab",
	Unreachable: "OpenTodo nicht erreichbar", NotOpenTodo: "Unter der Adresse antwortet kein OpenTodo",
	CompleteFailed: "Konnte nicht als erledigt markiert werden", ServerError: "OpenTodo meldet einen Fehler",
	TestNoServer: "Adresse von OpenTodo eintragen, etwa http://192.168.1.20:8093", TestBadServer: "Die Adresse von OpenTodo: %s",
	TestNoToken: "%s antwortet; API-Token eintragen", TestSignedIn: "OpenTodo %s", TestAs: ", angemeldet als %s",
	TestFound: "Projekte gefunden: %s", TestNotFound: "nicht gefunden: %s", TestNone: "keine",
	NotUpdated: "Nicht aktualisiert seit %s: %s",
	More:       "%d weitere", MoreInToday: "%d weitere in Heute",
	Open: "%d offen", TodayCount: "%d heute",
	Since: "seit %s", By: "bis %s",
	weekdays: [7]string{"So.", "Mo.", "Di.", "Mi.", "Do.", "Fr.", "Sa."},
	date: func(t time.Time, year bool) string {
		if year {
			return fmt.Sprintf("%d.%d.%d", t.Day(), int(t.Month()), t.Year())
		}
		return fmt.Sprintf("%d.%d.", t.Day(), int(t.Month()))
	},
	clock: func(h, m int, _ bool) string { return fmt.Sprintf("%02d:%02d", h, m) },
}

// textsFor is the words for the screen's language: German for de, English otherwise.
func textsFor(language string) *texts {
	if strings.HasPrefix(strings.ToLower(language), "de") {
		return &german
	}
	return &english
}

// failure is why something failed, in words; completing says what failed was marking a task done.
func (x *texts) failure(f failure, completing bool) string {
	switch f {
	case failUnreachable:
		return x.Unreachable
	case failNotOpenTodo:
		return x.NotOpenTodo
	case failToken:
		return x.TokenWrong
	case failReadOnly:
		return x.ReadOnly
	}
	if completing {
		return x.CompleteFailed
	}
	return x.ServerError
}
