# Screenshots

Drawn by TECHO5's fake daemon with the device's own layout code, fonts and theme, against the sample
tasks of `cmd/fakeopentodo`: `tools/screenshots.sh ~/src/techo5` (Linux only, as the fake daemon is).

- `LANG/page-SIZE.png`: the page, All view, with Today and three projects.
- `LANG/page-project-SIZE.png`: the page, first project's view (Haushalt), its subtasks indented.
- `LANG/card-FORM-SIZE.png`: the card over the clock, `FORM` one of `compact`, `more`, `line`.

`LANG` is `de` or `en`, `SIZE` is `show5` (960 by 480) or `show8` (1280 by 800).

The name bar and the card's label show the listing's name (*OpenTodo*) and the icon suggested for it
(`mdi:checkbox-marked-circle-outline`), as a device draws them for an add-on installed from the
catalog. The fake daemon knows neither: these were drawn with both put in by hand. Installed without
the catalog, a device shows the add-on's id and its initials instead.

