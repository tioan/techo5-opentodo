#!/bin/sh
# Draws docs/screenshots/ with TECHO5's fake daemon, which draws a page and a card with the device's
# own layout code, fonts and theme, against the sample tasks of cmd/fakeopentodo. The fake daemon is
# built from a TECHO5 checkout and runs on Linux only:
#
#   tools/screenshots.sh ~/src/techo5
#
# For each language (de, en) and screen (show5, show8) it writes page-SIZE.png, page-project-SIZE.png
# and card-FORM-SIZE.png (compact, more, line) under docs/screenshots/LANG/.
set -eu

techo5=${1:?usage: tools/screenshots.sh TECHO5_CHECKOUT}
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
ot=
cleanup() {
	[ -z "$ot" ] || kill "$ot" 2>/dev/null || true
	rm -rf "$work"
}
trap cleanup EXIT INT TERM

cd "$root"
go build -o "$work/techo5-opentodo" .
go build -o "$work/fakeopentodo" ./cmd/fakeopentodo
(cd "$techo5/echod" && go build -o "$work/techo5-addon-fake" ./cmd/techo5-addon-fake)

# The fake daemon's device keeps its clock in America/Chicago: the sample dates are counted there too.
"$work/fakeopentodo" -addr 127.0.0.1:18093 -token demo -tz America/Chicago >"$work/fakeopentodo.log" 2>&1 &
ot=$!
sleep 1

for lang in de en; do
	out="docs/screenshots/$lang"
	mkdir -p "$out"
	for size in show5 show8; do
		for card in Compact More Line; do
			form=$(echo "$card" | tr '[:upper:]' '[:lower:]')
			cat >"$work/values.json" <<EOF
{"server": "http://127.0.0.1:18093", "token": "demo", "lists": "Today and projects",
 "projects": "Haushalt, Einkauf, Garten", "card": "$card", "card_projects": "Lab"}
EOF
			rm -f "$work"/shot*.png
			# tile brings the page up, as a tap on the add-on's tile does; with Compact, the page is kept
			# and its first project's chip tapped, for the project's view with its subtasks; quit ends
			# it all.
			(sleep 3; echo tile; sleep 3
				if [ "$form" = compact ]; then
					cp "$work/shot.png" "$out/page-$size.png"
					echo touch v_p0; sleep 3
					cp "$work/shot.png" "$out/page-project-$size.png"
				fi
				echo quit) |
				TECHO5_OPENTODO_LANGUAGE=$lang "$work/techo5-addon-fake" -manifest addon.json \
					-settings "$work/values.json" -png "$work/shot.png" -size "$size" -- "$work/techo5-opentodo" \
					>"$work/fake.log" 2>&1 || { cat "$work/fake.log"; exit 1; }
			cp "$work/shot-card.png" "$out/card-$form-$size.png"
		done
	done
done
ls -l docs/screenshots/*/
