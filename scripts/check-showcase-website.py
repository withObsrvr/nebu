#!/usr/bin/env python3
"""Check the rendered example links and execute the exact visible commands."""

import argparse
from html.parser import HTMLParser
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from urllib.parse import unquote, urlsplit

from importlib.util import spec_from_file_location, module_from_spec

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
GENERATOR = ROOT / "scripts/render-showcase-examples.py"
spec = spec_from_file_location("showcase_pages", GENERATOR)
pages = module_from_spec(spec)
sys.dont_write_bytecode = True
spec.loader.exec_module(pages)


class Page(HTMLParser):
    def __init__(self, path):
        super().__init__(convert_charrefs=True)
        self.links = []
        self.commands = []
        self.current = None
        self.feed(path.read_text())

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag in {"a", "link", "script"}:
            target = attrs.get("href", attrs.get("src"))
            if target:
                self.links.append(target)
        if tag == "pre" and "data-showcase-run" in attrs:
            self.current = (attrs["data-showcase-run"], [])

    def handle_data(self, text):
        if self.current:
            self.current[1].append(text)

    def handle_endtag(self, tag):
        if tag == "pre" and self.current:
            name, parts = self.current
            self.commands.append((name, "".join(parts)))
            self.current = None


def check_link(where, link):
    uri = urlsplit(link)
    if uri.netloc == "github.com":
        for form in ("blob", "tree"):
            prefix = f"/withObsrvr/nebu/{form}/{pages.REV}/"
            if uri.path.startswith(prefix):
                target = ROOT / unquote(uri.path.removeprefix(prefix))
                if not target.exists():
                    raise ValueError(f"missing referenced source: {link}")
                return
    if uri.scheme or not uri.path:
        return
    target = where.parent / unquote(uri.path)
    if target.is_dir():
        target /= "index.html"
    if not target.is_file():
        raise ValueError(f"broken link in {where.relative_to(ROOT)}: {link}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--links-only", action="store_true")
    args = parser.parse_args()
    subprocess.run(["python3", GENERATOR, "--check"], cwd=ROOT, check=True)
    root = DOCS / "examples"
    paths = [root / "index.html", *((root / slug / "index.html") for slug in pages.DEMOS)]
    for path in paths:
        page = Page(path)
        for link in page.links:
            check_link(path, link)
        if args.links_only or path == paths[0]:
            continue
        script = []
        for role, command in page.commands:
            if role == "negative":
                script.append('if (\n' + command + '\n); then echo "negative assertion unexpectedly passed" >&2; exit 1; fi')
            else:
                script.append(command)
        with tempfile.TemporaryDirectory(prefix="nebu-site-smoke-") as work:
            child = subprocess.run(
                ["bash", "-euo", "pipefail", "-c", "\n".join(script)],
                cwd=ROOT, env={**os.environ, "TMPDIR": work},
                check=True, text=True, capture_output=True, timeout=60,
            )
        key = path.parent.name
        assert pages.display_result(key, pages.DEMOS[key]) in child.stdout, key
        if key == "contract-verification":
            assert "principal: expected 12500001, observed 12500000" in child.stderr
        print(f"PASS: {key} rendered commands")
    print("PASS: rendered Examples pages and source links")


if __name__ == "__main__":
    main()
