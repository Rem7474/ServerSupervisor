#!/usr/bin/env python3
"""Checks the size of the root CLAUDE.md, and the links of the guidance files.

Run from the repository root: python3 .github/scripts/check-claude-docs.py
"""
import re
import sys
from pathlib import Path

MAX_ROOT_BYTES = 14_000
LINK = re.compile(r"\]\(([^)\s]+)\)")


def main() -> int:
    root = Path("CLAUDE.md")
    domains = sorted(Path("docs/architecture").glob("*.md"))
    modules = [Path(name, "CLAUDE.md") for name in ("server", "agent", "frontend")]
    files = [root, *modules, Path("docs/releasing.md"), *domains]
    errors = []

    size = root.stat().st_size
    if size > MAX_ROOT_BYTES:
        errors.append(f"{root}: {size} bytes, limit {MAX_ROOT_BYTES}. Move the detail to docs/architecture/.")

    linked = set()
    for file in files:
        for target in LINK.findall(file.read_text(encoding="utf-8")):
            path = target.split("#", 1)[0]
            if not path or re.match(r"[a-z]+:", path):
                continue
            resolved = (file.parent / path).resolve()
            if not resolved.exists():
                errors.append(f"{file}: broken link {target}")
            if file == root:
                linked.add(resolved)

    for domain in domains:
        if domain.resolve() not in linked:
            errors.append(f"{domain}: not listed in {root}")

    for error in errors:
        print(f"::error::{error}")
    if not errors:
        print(f"OK: {root} is {size} bytes, links of {len(files)} files checked")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
