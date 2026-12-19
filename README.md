# techo5-opentodo

*[Deutsch](README.de.md)*

A [TECHO5](https://github.com/HuskerMinion/techo5) add-on that shows your
[OpenTodo](https://github.com/OpenTodoApp/OpenTodo) tasks on an Echo Show: a page under the
**Add-ons** tab with Today, and the Inbox or the projects you choose, where a tap marks a task done;
and a card over the clock with what is due today.

It asks your OpenTodo server directly, with an API token of its own, and writes nothing to the
device's storage.

| Page | Card |
| --- | --- |
| ![The page on an Echo Show 8](docs/screenshots/en/page-show8.png) | ![The compact card](docs/screenshots/en/card-compact-show8.png) |
| ![A project's tab, its subtasks indented](docs/screenshots/en/page-project-show8.png) | ![The More card, a subtask marked with ›](docs/screenshots/en/card-more-show8.png) |

More in [docs/screenshots/](docs/screenshots/): each screen size (`show5`, `show8`), the page on a project's tab
(`page-project`) and each card (`compact`, `more`, `line`), in English (`en`) and German (`de`).

## What it shows

**The page.** Today first: what is overdue (since when, "since Fri"), then what is due today (by
what time, "by 7:00 PM"), each Today task with its project's name under it. With **Lists** set to
*Today and Inbox* or *Today and projects*, the Inbox or each project named follows, in its own order,
each subtask indented under its parent, a step for each level (three at most); chips in the name bar
switch between All, Today, and the Inbox or the first two projects. A task Today already shows is
not repeated in its project's list, which says "2 more in Today" instead, unless **Show a Today task
in its project too** is on. A subtask shown without its parent above it (in Today, or in a project
whose list leaves its parent to Today) is not indented and names its parent under its title
("› Clear out the cellar").

**Done.** A tap on a task's **Done** strikes it at once and gives it an **Undo** button. After 5
seconds without Undo the add-on marks it done on the server and asks again; a recurring task then
moves to its next date there. Undo within those 5 seconds sends nothing. If the server refuses (a
read-only token, the server not reachable), the task comes back and the top of the page says why.

**Subtasks.** A task with open subtasks asks first ("Complete 3 open subtasks too?", **All** or
**Cancel**). **All** completes them at every depth along with it, after the same 5 seconds of
**Undo**. A recurring task does not ask: it moves on, and the server decides about its subtasks. When
your account has **Complete subtasks with parent** turned off, Done completes the one task only and
does not ask. As in OpenTodo's apps, an open subtask under a completed task is in no list here.

**The card** over the clock, as **Card over the clock** says:

- *Off*: none.
- *Line*: one line by the clock, "3 today · Take out the bins".
- *Compact*: Today and how many are open, with the next two tasks and when they are due.
- *More*: the header counts Today and each of **Card projects** (or of the page's lists when that
  is empty), "6 open · Garden 2"; under it the first Today task, then those projects' tasks, each
  with its project first ("Garden: Cut the hedge"), a subtask right under its parent with "›" instead
("› Label the boxes"). The device shows as many lines as the card's
  height holds: about three on an Echo Show 8, one on an Echo Show 5, where the header's counts
  still say what waits.

With nothing to show, the card goes away. A card swiped away stays away until what it says changes.
A tap on the card opens the page.

Encrypted tasks (an end-to-end encrypted account) show as "Encrypted task": the server cannot read
them, and neither can the add-on.

## Settings

On the device's setup page, on the add-on's card under **Add-ons**:

| Setting | |
| --- | --- |
| OpenTodo address | The server's address, as `http://192.168.1.20:8093` or `https://todo.example.com`. `http://` is added when no scheme is given; a trailing `/api/v1` is taken off. |
| API token | An OpenTodo API token: in OpenTodo, **Settings → Integrations → API tokens**, **New token**, with **Full access**. A read token shows the tasks, but **Done** cannot mark them. |
| Lists | *Today*, *Today and Inbox* or *Today and projects*. |
| Projects (comma-separated) | The projects shown with *Today and projects*, by name (any case) or id, in this order. Archived projects are not shown. |
| Show a Today task in its project too | Off by default: a Today task shows only under Today. |
| Card over the clock | *Off*, *Line*, *Compact* or *More*. |
| Card projects (comma-separated) | For *More*: the projects whose tasks follow Today's; empty takes the page's lists. |

**Use `https://` where you can.** With an `http://` address, or one without a scheme, the API token
travels in clear text, and anyone on the network path can read it and use it. A Done still waiting
for its 5 seconds when the address or token changes goes to the server it was shown from, with the
old token.

**Test** says the server's version and whom the token signs in as, warns of a read-only token, and
names the projects found and not found.

## What it does on the device

- It asks the OpenTodo server at once when the page is opened and after the settings change, and
  then every 2 minutes while the card is on or the page is shown (with the card off and the page
  closed it does not ask); after a failure it waits longer each time (2, 4, 8, at most 10 minutes). Each
  round reads the tasks and the projects (`GET /api/v1/tasks`, `GET /api/v1/projects`,
  `GET /api/v1/me`); Done reads the tasks and the account again and sends one
  `PATCH /api/v1/tasks/<id>` with `completed_at` for each task it completes. Nothing else goes anywhere.
- It writes nothing to the device's storage: everything is in memory. It logs to stderr only when
  something changes (connected, a failure, the server answering again), never each round.
- Times and "today" are in the device's own time zone, which TECHO5 tells add-ons from stage 4 of
  its add-on API; on a release before that, UTC.
- It speaks German on a device whose screen language is German, English otherwise.

## Catalog entry

For the [TECHO5 add-on catalog](https://github.com/HuskerMinion/techo5-addons): the version's entry
requires `["api1", "screen1", "card1"]` (`card1` because of the *Line* card, which is set at run time
as a line card), with the capabilities `["settings", "screen"]`, no ports, not root, `memory_mb` 20.
Check the manifest with `go tool mkcatalog -manifest addon.json`. The listing's name is *OpenTodo*;
its icon, which only the catalog sets, is suggested as `mdi:checkbox-marked-circle-outline` (without
one the device draws the name's initials).

## Building

```sh
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "-s -w" -o techo5-opentodo-arm .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o techo5-opentodo-arm64 .
```

The tests run the add-on against TECHO5's own add-on API server (`echod/pkg/addonapi/serve`) and a
fake OpenTodo (`internal/fakeot`). A release is built by CI from a `v*` tag, with `SHA256SUMS` and a
build provenance attestation.

### Trying it without a device

`cmd/fakeopentodo` serves sample tasks; TECHO5's fake daemon runs the add-on as a device would
(Linux only, from a TECHO5 checkout):

```sh
go build -o techo5-opentodo . && go run ./cmd/fakeopentodo -addr 127.0.0.1:18093 -token demo &
echo '{"server": "http://127.0.0.1:18093", "token": "demo", "lists": "Today and projects", "projects": "Haushalt, Garten", "card": "Compact"}' > /tmp/values.json
cd ~/src/techo5/echod && go run ./cmd/techo5-addon-fake -manifest ~/src/techo5-opentodo/addon.json \
  -settings /tmp/values.json -png /tmp/page.png -- ~/src/techo5-opentodo/techo5-opentodo
```

Type `tile` to open the page, `scene page` shows the buttons' ids, and `touch <id>` with one of
the `d_…` ids is Done on its task. `tools/screenshots.sh
~/src/techo5` draws the pictures in `docs/screenshots/`. `TECHO5_OPENTODO_LANGUAGE=de` (or `en`)
shows the page in that language whatever the device's is.

## License

MIT, see [LICENSE](LICENSE); what it builds on is in [NOTICE](NOTICE).
