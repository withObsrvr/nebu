#!/usr/bin/env python3
"""Every deliberately discarded error must say why.

This was prose in AGENTS.md for months with nothing checking it. errcheck
would answer the general question — was an error checked at all — but it
arrives via golangci-lint, which cannot run in this dev shell: the binary is
built against an older Go than go.mod targets and refuses to start. The half
of the rule specific to this repo is enforceable without it. Not "did you
check the error" but "if you threw it away, did you say why".

A discard with a reason is a decision. A bare `_ = f()` is indistinguishable
from an oversight, which is exactly what the rule exists to prevent.

Generated files are exempt: protoc emits `_ = protoimpl.EnforceVersion(...)`
and nobody is going to annotate it.

Usage: check-discarded-errors.py [root]
"""

import re
import sys
from pathlib import Path

DISCARD = re.compile(r"^\s*_(?:,\s*_)*\s*=\s*[A-Za-z_]")
COMMENT = re.compile(r"^\s*(//|/\*|\*)")
GENERATED = re.compile(r"^// Code generated .* DO NOT EDIT\.$", re.MULTILINE)


def is_generated(text):
    return bool(GENERATED.search(text[:2000]))


def unexplained(path):
    """Discards with no comment immediately above and none trailing."""
    text = path.read_text(encoding="utf-8")
    if is_generated(text):
        return []

    lines = text.split("\n")
    problems = []
    for i, line in enumerate(lines):
        if not DISCARD.match(line):
            continue
        # A trailing comment on the same line counts.
        if "//" in line[line.index("=") :]:
            continue
        # So does any comment line directly above, including a block of them.
        j = i - 1
        explained = False
        while j >= 0 and COMMENT.match(lines[j]):
            explained = True
            break
        if not explained:
            problems.append((i + 1, line.strip()))
    return problems


def main():
    root = Path(sys.argv[1] if len(sys.argv) > 1 else ".")
    problems = []
    for path in sorted(root.rglob("*.go")):
        if ".git" in path.parts or path.name.endswith("_test.go"):
            continue
        for line, text in unexplained(path):
            problems.append(f"  {path}:{line}: {text}")

    if problems:
        print("discarded errors with no reason given:", file=sys.stderr)
        print("\n".join(problems), file=sys.stderr)
        print(
            "\nIf an error is intentionally discarded, assign it to `_` with a "
            "short comment explaining why. A bare discard reads the same as an "
            "oversight, which is what this check exists to tell apart.",
            file=sys.stderr,
        )
        return 1

    checked = sum(1 for _ in root.rglob("*.go"))
    print(f"every discarded error carries a reason ({checked} Go files scanned)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
