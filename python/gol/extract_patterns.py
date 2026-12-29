#!/usr/bin/env python3
"""Regenerate gol/patterns.json from gol/index.html (dev helper, run once)."""

from __future__ import annotations

import json
import re
from pathlib import Path

_REPO = Path(__file__).resolve().parents[2]
HTML = _REPO / "gol" / "index.html"
OUT = Path(__file__).resolve().parent / "gol" / "patterns.json"


def main() -> None:
    text = HTML.read_text(encoding="utf-8")

    labels: dict[str, str] = {}
    categories: dict[str, str] = {}
    select_match = re.search(r'<select id="pattern">([\s\S]*?)</select>', text)
    if select_match:
        select_body = select_match.group(1)
        current_category: str | None = None
        for token in re.finditer(
            r'<optgroup\s+label="([^"]+)">|</optgroup>|<option\s+value="([^"]+)">([^<]+)</option>',
            select_body,
        ):
            if token.group(1) is not None:
                current_category = token.group(1)
            elif token.group(0) == "</optgroup>":
                current_category = None
            else:
                key, label = token.group(2), token.group(3)
                if key != "none":
                    labels[key] = label
                    if current_category:
                        categories[key] = current_category

    p_match = re.search(r"const P = (\{[\s\S]*?\n  \});", text)
    if not p_match:
        raise SystemExit("Could not find pattern object P in index.html")

    raw = p_match.group(1)
    # JS object -> JSON: quote keys
    raw = re.sub(r"(\w+):", r'"\1":', raw)
    coords_map: dict[str, list[list[int]]] = json.loads(raw)

    patterns = {}
    for key, cells in coords_map.items():
        entry: dict[str, object] = {
            "label": labels.get(key, key),
        }
        if key in categories:
            entry["category"] = categories[key]
        entry["cells"] = cells
        patterns[key] = entry

    OUT.parent.mkdir(parents=True, exist_ok=True)
    payload = (json.dumps(patterns, indent=2) + "\n").replace("\n", "\r\n")
    OUT.write_bytes(payload.encode("utf-8"))
    print(f"Wrote {len(patterns)} patterns to {OUT}")


if __name__ == "__main__":
    main()
