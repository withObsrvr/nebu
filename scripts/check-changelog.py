#!/usr/bin/env python3
"""A change to a published interface must say so in the changelog.

`CONTRIBUTING.md` has asked for this all along — "User-visible changes get a
CHANGELOG.md entry under ## Unreleased" — and `docs/engineering-profile.md`
records the gap as VER-3, with nothing enforcing it. An ablation of nine
isolated agent runs changed the default of a published `nebu fetch` flag; seven
of them changed no changelog and none mentioned the 90-day deprecation window.
That is the failure mode this closes, and it is a check rather than another
paragraph because the paragraph already existed.

Test-only and documentation-only edits to those paths do not count: the
interface did not move.

Usage: check-changelog.py [base-ref]      (default: origin/main)
"""

import re
import subprocess
import sys

# Paths whose contents are promised to callers: docs/STABILITY.md names them.
CONTRACT = (
    "cmd/nebu/",
    "pkg/processor/",
    "pkg/source/",
    "pkg/runtime/",
    "registry.yaml",
    ".api/",
)


def git(*args):
    out = subprocess.run(("git",) + args, capture_output=True, text=True)
    if out.returncode != 0:
        return None
    return out.stdout.strip()


def main():
    base = sys.argv[1] if len(sys.argv) > 1 else "origin/main"
    if git("rev-parse", "--verify", base) is None:
        print(
            "ERROR: cannot resolve base ref %r, so this check would pass by\n"
            "doing nothing. Fetch it first (in CI: fetch-depth 0, or\n"
            "`git fetch origin main`), or name a ref that exists." % base,
            file=sys.stderr,
        )
        return 2

    merge_base = git("merge-base", base, "HEAD") or base
    changed = (git("diff", "--name-only", merge_base, "HEAD") or "").split("\n")
    changed = [c for c in changed if c]
    if not changed:
        print("no changes against %s; nothing to check" % base)
        return 0

    def is_interface(path):
        if not path.startswith(CONTRACT):
            return False
        return not (path.endswith("_test.go") or path.endswith(".md"))

    touched = sorted(p for p in changed if is_interface(p))
    if not touched:
        print("no published interface touched (%d files changed)" % len(changed))
        return 0

    if "CHANGELOG.md" in changed:
        print("interface change carries a changelog entry (%d path%s touched)"
              % (len(touched), "" if len(touched) == 1 else "s"))
        return 0

    print("ERROR: these changes touch a published interface:", file=sys.stderr)
    for path in touched:
        print("  " + path, file=sys.stderr)
    print(
        "\nCHANGELOG.md is unchanged. Add an entry under `## Unreleased` in the\n"
        "right group — Added, Changed, Deprecated, Removed, Fixed, Security.\n"
        "If the change removes or repurposes something callers already use,\n"
        "CONTRIBUTING.md's deprecation rule applies: the old behaviour keeps\n"
        "working for at least 90 days and two minor releases.\n"
        "A refactor with no user-visible effect still needs no entry — say that\n"
        "in the PR instead of editing this check.",
        file=sys.stderr,
    )
    return 1


if __name__ == "__main__":
    sys.exit(main())
