#!/usr/bin/env python3
"""Validate relative Markdown links in README and docs."""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
LINK = re.compile(r"\[[^\]]*\]\(([^)]+)\)")
SKIP_PREFIXES = ("http://", "https://", "mailto:")


def markdown_files() -> list[Path]:
    files = [ROOT / "README.md", ROOT / "CONTRIBUTING.md"]
    files.extend(sorted((ROOT / "docs").rglob("*.md")))
    files.extend(sorted((ROOT / "examples").rglob("*.md")))
    files.extend(sorted((ROOT / "assets").glob("*.md")))
    files.append(ROOT / "bpf" / "README.md")
    return [path for path in files if path.exists()]


def main() -> int:
    errors: list[str] = []
    for path in markdown_files():
        text = path.read_text(encoding="utf-8")
        for match in LINK.finditer(text):
            target = match.group(1).strip()
            if not target or target.startswith(SKIP_PREFIXES) or target.startswith("#"):
                continue
            file_part = target.split("#", 1)[0]
            if not file_part:
                continue
            resolved = (path.parent / file_part).resolve()
            if not resolved.exists():
                errors.append(f"{path.relative_to(ROOT)}: missing {target}")
    if errors:
        print("documentation link check failed:")
        for error in errors:
            print(f"  {error}")
        return 1
    print("documentation links ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
