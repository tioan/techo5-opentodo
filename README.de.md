# techo5-opentodo

*[English](README.md)*

Ein Add-on für [TECHO5](https://github.com/HuskerMinion/techo5), das deine Aufgaben aus
[OpenTodo](https://github.com/OpenTodoApp/OpenTodo) auf einem Echo Show zeigt: eine Seite unter dem
Reiter **Add-ons** mit Heute und dazu der Inbox oder den Projekten deiner Wahl, wo ein Tippen eine
Aufgabe erledigt; und eine Karte über der Uhr mit dem, was heute ansteht.

Es fragt deinen OpenTodo-Server direkt, mit einem eigenen API-Token, und schreibt nichts in den
Speicher des Geräts.

| Seite | Karte |
| --- | --- |
| ![Die Seite auf einem Echo Show 8](docs/screenshots/de/page-show8.png) | ![Die kompakte Karte](docs/screenshots/de/card-compact-show8.png) |
| ![Der Tab eines Projekts, Unteraufgaben eingerückt](docs/screenshots/de/page-project-show8.png) | ![Die Karte „More“, eine Unteraufgabe mit ›](docs/screenshots/de/card-more-show8.png) |

Mehr in [docs/screenshots/](docs/screenshots/): jede Bildschirmgröße (`show5`, `show8`), die Seite auf dem Tab
eines Projekts (`page-project`) und jede Karte (`compact`, `more`, `line`), auf Deutsch (`de`) und Englisch (`en`).

## Was es zeigt

**Die Seite.** Zuerst Heute: was überfällig ist (seit wann, „seit Fr.“), dann was heute fällig ist
(bis wann, „bis 19:00“), bei jeder Aufgabe aus Heute der Name ihres Projekts darunter. Steht
**Lists** auf *Today and Inbox* oder *Today and projects*, folgen die Inbox oder die genannten
Projekte, jeweils in ihrer eigenen Reihenfolge, jede Unteraufgabe unter ihrer Hauptaufgabe eingerückt,
eine Stufe je Ebene (höchstens drei); Chips in der Namensleiste schalten zwischen Alles, Heute und der
Inbox oder den ersten beiden Projekten um. Eine Aufgabe, die schon unter Heute steht, wiederholt ihr
Projekt nicht, es sagt stattdessen „2 weitere in Heute“, außer **Show a Today task in its project
too** ist an. Eine Unteraufgabe, über der ihre Hauptaufgabe nicht steht (in Heute, oder in einem
Projekt, dessen Liste die Hauptaufgabe Heute überlässt), ist nicht eingerückt und nennt ihre
Hauptaufgabe unter ihrem Titel („› Keller aufräumen“).

**Erledigt.** Ein Tippen auf **Erledigt** streicht die Aufgabe sofort durch und gibt ihr den Knopf
**Rückgängig**. Nach 5 Sekunden ohne Rückgängig markiert das Add-on sie auf dem Server als erledigt
und fragt neu; eine wiederkehrende Aufgabe springt dort auf ihren nächsten Termin. Rückgängig in
diesen 5 Sekunden schickt nichts. Lehnt der Server ab (ein Lese-Token, Server nicht erreichbar),
kommt die Aufgabe zurück, und oben auf der Seite steht, warum.

**Unteraufgaben.** Eine Aufgabe mit offenen Unteraufgaben fragt erst nach („3 offene Unteraufgaben
miterledigen?“, **Alle** oder **Abbrechen**). **Alle** erledigt sie auf jeder Ebene mit, nach
denselben 5 Sekunden mit **Rückgängig**. Eine wiederkehrende Aufgabe fragt nicht: Sie springt weiter,
und über ihre Unteraufgaben entscheidet der Server. Ist im Konto **Unteraufgaben mit
erledigen** ausgeschaltet, erledigt der Knopf nur die eine Aufgabe und fragt nicht. Wie
in den Apps von OpenTodo steht eine offene Unteraufgabe unter einer erledigten Aufgabe in keiner
Liste.

**Die Karte** über der Uhr, wie **Card over the clock** es sagt:

- *Off*: keine.
- *Line*: eine Zeile bei der Uhr, „3 heute · Müll rausbringen“.
- *Compact*: Heute und wie viele offen sind, dazu die nächsten zwei Aufgaben und wann sie fällig sind.
- *More*: der Kopf zählt Heute und jedes der **Card projects** (oder der Listen der Seite, wenn das
  leer ist), „6 offen · Garten 2“; darunter die erste Aufgabe von Heute, dann die Aufgaben dieser
  Projekte, jeweils mit ihrem Projekt vorn („Garten: Hecke schneiden“), eine Unteraufgabe direkt unter
ihrer Hauptaufgabe stattdessen mit „›“ („› Kisten beschriften“). Das Gerät zeigt so viele
  Zeilen, wie die Höhe der Karte fasst: etwa drei auf einem Echo Show 8, eine auf einem Echo Show 5,
  wo die Zahlen im Kopf trotzdem sagen, was wartet.

Gibt es nichts zu zeigen, verschwindet die Karte. Eine weggewischte Karte bleibt weg, bis sich ändert,
was sie sagt. Ein Tippen auf die Karte öffnet die Seite.

Verschlüsselte Aufgaben (ein Konto mit Ende-zu-Ende-Verschlüsselung) erscheinen als „Verschlüsselte
Aufgabe“: der Server kann sie nicht lesen, das Add-on auch nicht.

## Einstellungen

Auf der Einrichtungsseite des Geräts, in der Karte des Add-ons unter **Add-ons** (die Einrichtungsseite
benennt die Felder auf Englisch):

| Einstellung | |
| --- | --- |
| OpenTodo address | Die Adresse des Servers, etwa `http://192.168.1.20:8093` oder `https://todo.example.com`. Ohne Schema wird `http://` ergänzt, ein `/api/v1` am Ende entfernt. |
| API token | Ein API-Token von OpenTodo: in OpenTodo unter **Settings → Integrations → API tokens**, **New token**, mit **Full access** (so heißen sie in der englischen Oberfläche). Ein Lese-Token zeigt die Aufgaben, aber **Erledigt** kann sie nicht markieren. |
| Lists | *Today*, *Today and Inbox* oder *Today and projects*. |
| Projects (comma-separated) | Die Projekte für *Today and projects*, nach Name (Groß- und Kleinschreibung egal) oder Id, in dieser Reihenfolge. Archivierte Projekte erscheinen nicht. |
| Show a Today task in its project too | Aus, wenn nicht gesetzt: eine Aufgabe aus Heute steht nur unter Heute. |
| Card over the clock | *Off*, *Line*, *Compact* oder *More*. |
| Card projects (comma-separated) | Für *More*: die Projekte, deren Aufgaben auf die von Heute folgen; leer nimmt die Listen der Seite. |

**Nimm `https://`, wo es geht.** Bei einer `http://`-Adresse oder einer ohne Schema geht das
API-Token im Klartext übers Netz, und wer auf dem Weg mitliest, kann es benutzen. Ein „Erledigt“,
das noch auf seine 5 Sekunden wartet, wenn sich Adresse oder Token ändern, geht an den Server, von
dem die Aufgabe kam, mit dem alten Token.

**Test** nennt die Version des Servers und als wen das Token anmeldet, warnt vor einem Lese-Token und
nennt die gefundenen und nicht gefundenen Projekte.

## Was es auf dem Gerät tut

- Es fragt den OpenTodo-Server sofort, wenn die Seite geöffnet wird, und nach einer Änderung der
  Einstellungen, danach alle 2 Minuten, solange die Karte an ist oder die Seite gezeigt wird (bei
  ausgeschalteter Karte und geschlossener Seite fragt es nicht); nach einem Fehler wartet es jedes Mal länger (2, 4, 8, höchstens 10
  Minuten). Jede Runde liest die Aufgaben und die Projekte (`GET /api/v1/tasks`,
  `GET /api/v1/projects`, `GET /api/v1/me`); Erledigt liest Aufgaben und Konto neu und schickt für
  jede Aufgabe, die es erledigt, ein `PATCH /api/v1/tasks/<id>` mit `completed_at`. Sonst geht
  nichts irgendwohin.
- Es schreibt nichts in den Speicher des Geräts: alles bleibt im Arbeitsspeicher. Es schreibt nur dann
  nach stderr, wenn sich etwas ändert (verbunden, ein Fehler, der Server antwortet wieder), nie bei
  jeder Runde.
- Uhrzeiten und „heute“ gelten in der Zeitzone des Geräts, die TECHO5 Add-ons ab Stufe 4 seiner
  Add-on-API nennt; auf einem älteren Release in UTC.
- Auf einem Gerät mit deutscher Bildschirmsprache spricht es Deutsch, sonst Englisch.

## Eintrag im Katalog

Für den [Add-on-Katalog von TECHO5](https://github.com/HuskerMinion/techo5-addons): der Eintrag der
Version verlangt `["api1", "screen1", "card1"]` (`card1` wegen der Karte *Line*, die zur Laufzeit als
Zeilenkarte gesetzt wird), mit den Fähigkeiten `["settings", "screen"]`, ohne Ports, nicht als root,
`memory_mb` 20. Das Manifest prüft `go tool mkcatalog -manifest addon.json`. Der Name im Katalog ist
*OpenTodo*; als Icon, das nur der Katalog setzt, ist `mdi:checkbox-marked-circle-outline`
vorgeschlagen (ohne Icon zeichnet das Gerät die Anfangsbuchstaben des Namens).

## Bauen

```sh
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o techo5-opentodo-arm .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o techo5-opentodo-arm64 .
```

Die Tests lassen das Add-on gegen den eigenen API-Server von TECHO5 (`echod/pkg/addonapi/serve`) und
ein nachgebautes OpenTodo (`internal/fakeot`) laufen. Ein Release baut die CI aus einem Tag `v*`, mit
`SHA256SUMS` und einer Attestierung der Herkunft.

### Ohne Gerät ausprobieren

`cmd/fakeopentodo` liefert Beispielaufgaben; der nachgebaute Daemon von TECHO5 führt das Add-on aus wie
ein Gerät (nur unter Linux, aus einem Checkout von TECHO5):

```sh
go build -o techo5-opentodo . && go run ./cmd/fakeopentodo -addr 127.0.0.1:18093 -token demo &
echo '{"server": "http://127.0.0.1:18093", "token": "demo", "lists": "Today and projects", "projects": "Haushalt, Garten", "card": "Compact"}' > /tmp/values.json
cd ~/src/techo5/echod && go run ./cmd/techo5-addon-fake -manifest ~/src/techo5-opentodo/addon.json \
  -settings /tmp/values.json -png /tmp/page.png -- ~/src/techo5-opentodo/techo5-opentodo
```

`tile` öffnet die Seite, `scene page` zeigt die IDs der Knöpfe, `touch <id>` mit
einer `d_…`-ID tippt auf Erledigt bei ihrer Aufgabe. `tools/screenshots.sh
~/src/techo5` zeichnet die Bilder in `docs/screenshots/`. `TECHO5_OPENTODO_LANGUAGE=de` (oder `en`)
zeigt die Seite in dieser Sprache, gleich welche das Gerät hat.

## Lizenz

MIT, siehe [LICENSE](LICENSE); worauf es aufbaut, steht in [NOTICE](NOTICE).
