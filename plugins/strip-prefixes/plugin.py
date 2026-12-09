#!/usr/bin/env python3
"""Example Phos plugin: strip camera prefixes from file names.

Phos sends a JSON request on stdin and reads proposed actions from stdout.
The plugin never renames anything itself: Phos shows a preview, applies the
changes after you approve them, and can undo them.

stdin:  {"params": {...}, "library": {...}, "album": "...",
         "files": [{"id": 1, "name": "IMG_1.jpg", "path": "/media/...", "rel": "...",
                    "album": "...", "kind": "photo", "size": 123, "mtime": 0, ...}]}
stdout: {"actions": [{"kind": "rename", "id": 1, "name": "1.jpg"},
                     {"kind": "trash", "id": 2, "reason": "why"}]}
"""
import json
import sys


def main():
    req = json.load(sys.stdin)
    raw = req.get("params", {}).get("prefixes") or ""
    # keep a trailing space for prefixes like "WhatsApp Image "
    prefixes = [p.lstrip() if p.endswith(" ") else p.strip() for p in raw.split(",") if p.strip()]
    actions = []
    for f in req.get("files", []):
        name = f["name"]
        for p in sorted(prefixes, key=len, reverse=True):
            if p and name.lower().startswith(p.lower()) and len(name) > len(p):
                new = name[len(p):].lstrip(" _-")
                if new and not new.startswith("."):
                    actions.append({"kind": "rename", "id": f["id"], "name": new})
                break
    json.dump({"actions": actions}, sys.stdout)


if __name__ == "__main__":
    main()
