#!/usr/bin/env python3
"""Generate design/tokens.css from design/tokens.json.

Usage: python3 design/build_tokens.py
The JSON file is the source of truth; do not edit tokens.css by hand.
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent
SRC = ROOT / "tokens.json"
OUT = ROOT / "tokens.css"

ALIAS = re.compile(r"^\{([^}]+)\}$")


def walk(node, path, inherited_type, flat, types):
    """Flatten a DTCG tree into path -> value/type maps."""
    if isinstance(node, dict):
        if "$value" in node:
            key = tuple(path)
            flat[key] = node["$value"]
            types[key] = node.get("$type", inherited_type)
            return
        group_type = node.get("$type", inherited_type)
        for key, child in node.items():
            if key.startswith("$"):
                continue
            walk(child, path + [key], group_type, flat, types)


def resolve(path, flat, seen=()):
    """Follow {alias} references; returns the literal value."""
    if path in seen:
        raise ValueError(f"alias cycle at {'.'.join(path)}")
    value = flat[path]
    if isinstance(value, str):
        m = ALIAS.match(value)
        if m:
            target = m.group(1).split(".")
            if tuple(target) not in flat:
                raise ValueError(f"unknown alias {{{'.'.join(target)}}}")
            return resolve(tuple(target), flat, seen + (path,))
    return value


def css_name(path):
    return "--" + "-".join(path)


def alias_name(value):
    m = ALIAS.match(value) if isinstance(value, str) else None
    return "var(" + css_name(m.group(1).split(".")) + ")" if m else None


def fmt(value):
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (int, float)):
        return str(value)
    if isinstance(value, list):
        return "cubic-bezier(" + ", ".join(str(v) for v in value) + ")"
    return str(value)


def main():
    data = json.loads(SRC.read_text())
    flat, types = {}, {}
    walk(data, [], None, flat, types)

    lines = [
        "/*",
        " * Generated from design/tokens.json — do not edit.",
        " * Regenerate: python3 design/build_tokens.py",
        " */",
        ":root {",
    ]

    current_group = None
    for path in sorted(flat, key=lambda p: (p[0], p)):
        if path[0] != current_group:
            current_group = path[0]
            lines.append("")
            lines.append(f"  /* {current_group} */")
        typ = types.get(path)
        value = flat[path]

        if typ == "typography" and isinstance(value, dict):
            base = "-".join(path)
            family = value.get("fontFamily", "")
            family_ref = alias_name(family)
            lines.append(f"  --{base}-family: {family_ref or family};")
            lines.append(f"  --{base}-size: {fmt(value['fontSize'])};")
            lines.append(f"  --{base}-weight: {fmt(value['fontWeight'])};")
            lines.append(f"  --{base}-line: {fmt(value['lineHeight'])};")
            lines.append(f"  --{base}-tracking: {fmt(value.get('letterSpacing', 0))};")
            continue

        ref = alias_name(value) if typ == "color" else None
        lines.append(f"  {css_name(path)}: {ref or fmt(resolve(path, flat))};")

    lines.append("}")
    OUT.write_text("\n".join(lines) + "\n")
    print(f"wrote {OUT.relative_to(ROOT.parent)} ({len(flat)} tokens)")


if __name__ == "__main__":
    sys.exit(main())
