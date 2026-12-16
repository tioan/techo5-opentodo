#!/usr/bin/env python3
"""Check every listed version of this add-on against its release.

The TECHO5 add-on catalog pins each download by SHA-256 and size and says a
listed version never changes. This fetches the catalog and, for each listed
version of this add-on, compares the entry with the files the release serves
now: binaries and addon.json (hash and size), and addon.json's id, version,
root, ports, memory and extra files with the entry's.

    python3 tools/check-catalog.py [catalog.json URL]
"""
import hashlib
import json
import sys
import urllib.request

ID = "techo5-opentodo"
CATALOG = "https://raw.githubusercontent.com/HuskerMinion/techo5-addons/main/catalog.json"


def fetch(url):
    with urllib.request.urlopen(url, timeout=60) as r:
        return r.read()


def main():
    catalog = json.loads(fetch(sys.argv[1] if len(sys.argv) > 1 else CATALOG))
    entry = next((a for a in catalog["addons"] if a["id"] == ID), None)
    if entry is None:
        print(f"{ID} is not listed: nothing to check")
        return 0
    bad = []
    for v in entry["versions"]:
        ver = v["version"]
        pins = {f"binary {arch}": b for arch, b in v.get("binaries", {}).items()}
        if "manifest" in v:
            pins["addon.json"] = v["manifest"]
        data = {}
        for name, pin in pins.items():
            if not pin["url"].startswith("https://github.com/tioan/"):
                continue  # extra files of other projects are checked by the catalog itself
            body = fetch(pin["url"])
            data[name] = body
            if len(body) != pin["size"] or hashlib.sha256(body).hexdigest() != pin["sha256"]:
                bad.append(f"{ver} {name}: the release no longer matches its pin")
        if "addon.json" in data:
            m = json.loads(data["addon.json"])
            for key, want in (("id", ID), ("version", ver), ("root", v.get("root", False)),
                              ("ports", v.get("ports", [])), ("memory_mb", v.get("memory_mb"))):
                if m.get(key, [] if key == "ports" else None) != want:
                    bad.append(f"{ver} addon.json {key}: {m.get(key)!r}, the entry says {want!r}")
            files = sorted(m.get("files", []))
            pinned = sorted({f["name"] for fs in v.get("files", {}).values() for f in fs})
            if files != pinned:
                bad.append(f"{ver} addon.json files {files}, the entry pins {pinned}")
        print(f"{ver}: checked {', '.join(pins)}")
    for line in bad:
        print("::error::" + line)
    return 1 if bad else 0


sys.exit(main())
