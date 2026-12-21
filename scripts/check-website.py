#!/usr/bin/env python3
"""Validate the static KubePulse website for GitHub Pages."""

from __future__ import annotations

import re
import sys
from html.parser import HTMLParser
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SITE = ROOT / "website"
REQUIRED_PAGES = (
    "index.html",
    "getting-started.html",
    "benchmarks.html",
    "documentation.html",
    "releases.html",
    "404.html",
)
REQUIRED_COMMANDS = (
    "kubepulse top --demo",
    "kubepulse recommend --demo",
    "kubepulse optimize --demo --dry-run",
)
FORBIDDEN = (
    "google-analytics",
    "googletagmanager",
    "gtag(",
    "plausible.io",
)


class PageParser(HTMLParser):
    def __init__(self) -> None:
        super().__init__()
        self.links: list[str] = []
        self.images: list[str] = []
        self.title = ""
        self._in_title = False
        self.has_description = False
        self.has_viewport = False

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        data = dict(attrs)
        if tag == "title":
            self._in_title = True
        if tag == "meta" and data.get("name") == "description" and data.get("content"):
            self.has_description = True
        if tag == "meta" and data.get("name") == "viewport":
            self.has_viewport = True
        if tag in {"a", "link"} and data.get("href"):
            self.links.append(data["href"])
        if tag in {"img", "script"} and data.get("src"):
            if tag == "img":
                self.images.append(data["src"])
            else:
                self.links.append(data["src"])
        if tag == "source" and data.get("srcset"):
            self.images.append(data["srcset"].split()[0])

    def handle_endtag(self, tag: str) -> None:
        if tag == "title":
            self._in_title = False

    def handle_data(self, data: str) -> None:
        if self._in_title:
            self.title += data


def is_external(url: str) -> bool:
    return url.startswith(("http://", "https://", "mailto:", "data:"))


def resolve_local(page: Path, url: str) -> Path | None:
    if is_external(url) or url.startswith("#"):
        return None
    clean = url.split("#", 1)[0].split("?", 1)[0]
    if not clean:
        return None
    if clean.startswith("/"):
        raise ValueError(f"absolute path is not Pages-safe: {url}")
    return (page.parent / clean).resolve()


def main() -> int:
    errors: list[str] = []
    if not SITE.is_dir():
        print("website/ is missing")
        return 1

    for name in REQUIRED_PAGES:
        if not (SITE / name).exists():
            errors.append(f"missing page {name}")

    for required in (
        "css/site.css",
        "js/site.js",
        "assets/logo-mark.png",
        "assets/logo-on-dark.png",
        "assets/favicon.ico",
    ):
        if not (SITE / required).exists():
            errors.append(f"missing {required}")

    js = (SITE / "js" / "site.js").read_text(encoding="utf-8")
    for command in REQUIRED_COMMANDS:
        if command not in js:
            errors.append(f"playground missing command {command}")
    if "synthetic" not in js.lower() and "synthetic" not in (SITE / "index.html").read_text(encoding="utf-8").lower():
        errors.append("playground must state that data is synthetic")

    for page in sorted(SITE.glob("*.html")):
        text = page.read_text(encoding="utf-8")
        lower = text.lower()
        for token in FORBIDDEN:
            if token in lower:
                errors.append(f"{page.name}: tracking token {token}")
        if 'href="/' in text or 'src="/' in text:
            errors.append(f"{page.name}: root-absolute asset path is not compatible with /kubepulse/")
        parser = PageParser()
        parser.feed(text)
        if not parser.title.strip():
            errors.append(f"{page.name}: missing title")
        if page.name != "404.html":
            if not parser.has_description:
                errors.append(f"{page.name}: missing meta description")
            if not parser.has_viewport:
                errors.append(f"{page.name}: missing viewport")
            if "og:image" not in text:
                errors.append(f"{page.name}: missing Open Graph image")
        for url in parser.links + parser.images:
            try:
                target = resolve_local(page, url)
            except ValueError as exc:
                errors.append(f"{page.name}: {exc}")
                continue
            if target is None:
                continue
            try:
                target.relative_to(SITE.resolve())
            except ValueError:
                errors.append(f"{page.name}: path escapes website/: {url}")
                continue
            if not target.exists():
                errors.append(f"{page.name}: missing {url}")

    css = (SITE / "css" / "site.css").read_text(encoding="utf-8")
    if re.search(r"url\(/", css):
        errors.append("css uses a root-absolute url()")

    if errors:
        print("website check failed:")
        for error in errors:
            print(f"  {error}")
        return 1
    print("website check ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
