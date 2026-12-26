#!/usr/bin/env python3
"""Render reviewable example pages into the existing static Nebu docs site."""

import argparse
from html import escape
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DOCS = ROOT / "docs"
SHOWCASE = ROOT / "examples/showcase"
REV = "8491233b80ba7feb3a939395bf4109f7d5a6334b"
GITHUB = "https://github.com/withObsrvr/nebu"
SOURCE = f"{GITHUB}/tree/{REV}/examples/showcase"
FILES = f"{GITHUB}/blob/{REV}/examples/showcase"

DEMOS = {
    "contract-verification": {
        "title": "Verify a smart contract payment",
        "intro": "Check that an applied Soroban call paid the merchant and fee recipient the exact test XLM amounts it promised.",
        "why": "Stellar CLI builds, invokes, and inspects the contract. Nebu extracts independently checkable token movements and contract events from the same captured ledger.",
        "artifact": "A payment report with the applied transaction, separate network fee, and counter delta.",
        "path": "payment",
        "result_file": "contract-verification.json",
        "explain": "The verifier binds the applied receipt to the transaction envelope hash. It compares Nebu's exact movements and paid event with the decoded native result, recipient balances, and counter.",
        "scope": "The assertions cover one captured Testnet ledger, scoped accounts, and the supported movement types. A direct Stellar CLI query may be enough when you only need to inspect a single return value.",
        "fresh": True,
        "tools": "Pinned registry token-transfer and contract-events. Rust and the Wasm target are required for a fresh run only.",
        "timing": "0.405 s for the recorded fixture run after setup",
        "ledger": "6459024",
    },
    "treasury-reconciliation": {
        "title": "Reconcile treasury payments",
        "intro": "Compare synthetic payment records with applied transfers of a Testnet demonstration asset and explain each difference.",
        "why": "Stellar CLI retrieves the bounded ledger window. Nebu normalizes applied movements, and DuckDB joins them to expected payments by transaction identity.",
        "artifact": "A reconciliation CSV, exact totals, and a local DuckDB database.",
        "path": "treasury",
        "result_file": "reconciliation.json",
        "explain": "The SQL scopes the exact issuer and sender before joining on the recorded transaction. A same-code transfer from another issuer is excluded. Amounts stay exact and JSON exports use integer strings.",
        "scope": "DEMOUSD is a test-issued demonstration token with no backing. The internal records are synthetic. Missing means unobserved within the captured scope, and the expected scenario includes deliberate differences.",
        "fresh": True,
        "tools": "Pinned registry token-transfer and DuckDB v1.4.3.",
        "timing": "0.528 s for the recorded fixture run after setup",
        "ledger": "6459081–6459085",
    },
    "application-index": {
        "title": "Build a local application index",
        "intro": "Turn a Soroban application's events into a local DuckDB database and a verified Parquet export.",
        "why": "Stellar CLI retrieves both full ledgers and a recorded event page. Nebu extracts and checks the two representations, then DuckDB makes the bounded data queryable.",
        "artifact": "An application database, a Parquet file, and exact query results.",
        "path": "app-index",
        "result_file": "query-results.json",
        "explain": "The full-ledger path preserves repeated event occurrences and checks them against native applied receipts. The event-page path stores source IDs separately and agrees on the shared transaction, contract, topic and value bytes.",
        "scope": "The RPC page has unknown coverage. For longer history use direct archive acquisition, Flowctl for durable ingestion, or Lake for certified historical datasets.",
        "fresh": True,
        "tools": "Pinned registry contract-events and token-transfer, DuckDB v1.4.3. Rust is required for fresh writes.",
        "timing": "0.618 s for the recorded fixture run after setup",
        "ledger": "6459024–6459026",
    },
}


def block(label, text, *, run=""):
    flag = f' data-showcase-run="{run}"' if run else ""
    return (
        '<div data-code class="code-block"><div class="code-block__head">'
        f'<span class="code-block__label">{escape(label)}</span>'
        '<button type="button" data-copy class="copy-btn">Copy</button></div>'
        f'<pre class="code-block__pre"{flag}>{escape(text)}</pre></div>'
    )


def chrome(title, prefix, content):
    return f"""<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark light">
<title>{escape(title)} · Nebu Examples</title>
<link rel="stylesheet" href="{prefix}assets/nebu.css">
</head>
<body id="top">
<div class="layout">
<nav class="sidebar" aria-label="Documentation">
<a href="{prefix}index.html" class="brand"><span class="brand__name">nebu</span></a>
<nav aria-label="Product" class="sidebar__primary">
<a class="sidebar__link" href="{prefix}index.html">Docs</a>
<a class="sidebar__link is-current" href="{prefix}examples/" aria-current="true">Examples</a>
<a class="sidebar__link" href="{prefix}processors.html">Processors</a>
<a class="sidebar__link" href="{prefix}schemas.html">Schemas</a>
</nav>
<a class="sidebar__link" href="{prefix}quickstart.html">Quickstart</a>
<div class="stack gap-2"><div class="sidebar__title">Examples</div>
{''.join(f'<a class="sidebar__link" href="{prefix}examples/{slug}/">{escape(d["title"])}</a>' for slug,d in DEMOS.items())}
</div>
<a class="sidebar__link" href="{GITHUB}">GitHub ↗</a>
</nav>
<main class="content">
{content}
</main>
</div>
<script src="{prefix}assets/nebu.js"></script>
</body>
</html>
"""


def display_result(slug, demo):
    data = json.loads((SHOWCASE / slug / "expected" / demo["result_file"]).read_bytes())
    if slug == "contract-verification":
        return (f"PASS: {data['observed']['principal']} principal + {data['observed']['fee']} "
                f"service fee (atomic test XLM), counter +{data['counter']['after'] - data['counter']['before']}")
    if slug == "treasury-reconciliation":
        from collections import Counter
        counts = Counter(row["status"] for row in data)
        return "PASS: " + ", ".join(f"{n} {kind}" for kind, n in sorted(counts.items()))
    payments = sum(row["payments"] for row in data)
    return f"PASS: {payments} applied events, {payments} RPC observations, verified DuckDB and Parquet"


def landing():
    hero = DEMOS["contract-verification"]
    cards = "".join(
        f'<a class="card" href="{slug}/"><strong class="card__title">{escape(d["title"])}</strong>'
        f'<p>{escape(d["artifact"])}</p><span class="card__cta">Run the example →</span></a>'
        for slug, d in DEMOS.items() if slug != "contract-verification"
    )
    body = f"""
<section class="stack gap-20">
<h1>From Stellar transactions to verified data.</h1>
<p class="lede">Operate contracts with Stellar CLI, process ledger data with Nebu, and verify the result with ordinary tools.</p>
</section>
<section class="stack gap-16">
<h2>{escape(hero["title"])}</h2>
<p class="measure">{escape(hero["intro"])}</p>
{block("Recorded fixture output", display_result("contract-verification", hero))}
<a class="btn" href="contract-verification/">Run the contract showcase →</a>
</section>
<section class="stack gap-16">
<h2>More examples</h2>
<div class="grid-features">{cards}</div>
<p class="measure">All three examples use pinned executables and recorded Testnet captures. Fixture replay requires loopback only.</p>
</section>
"""
    return chrome("Stellar CLI interoperability", "../", body.strip())


def tutorial(slug, demo):
    target = demo["path"]
    snippet = f'''result="$(mktemp -d)/{target}"
./examples/showcase/{slug}/run.sh --mode fixture --out "$result"'''
    if slug == "contract-verification":
        extra = '''negative="$(mktemp -d)/wrong-principal"
./examples/showcase/contract-verification/run.sh --mode fixture \\
  --expect-principal 12500001 --out "$negative"'''
    elif slug == "treasury-reconciliation":
        extra = '''"$NEBU_SHOWCASE_BIN_DIR/duckdb" -readonly "$result/treasury.duckdb" \\
  "SELECT status,count(*) FROM reconciliation GROUP BY status ORDER BY status;"'''
    else:
        extra = '''"$NEBU_SHOWCASE_BIN_DIR/duckdb" -readonly "$result/app.duckdb" \\
  "SELECT reference,count(*) FROM contract_events GROUP BY reference ORDER BY reference;"
"$NEBU_SHOWCASE_BIN_DIR/duckdb" -c \\
  "SELECT ledger,reference FROM read_parquet('$result/events.parquet') ORDER BY ledger;"'''
    negative_note = (
        '<p class="small muted">The negative run exits 1 with principal: expected 12500001, observed 12500000.</p>'
        if slug == "contract-verification" else ""
    )
    fresh = (
        '<p class="measure">Fresh Testnet runs use disposable test identities and an explicit approval flag. '
        f'<a href="{FILES}/{slug}/README.md">See the tested capture workflow and required limits</a>.</p>'
    )
    fixture = json.loads((SHOWCASE / slug / "fixtures/scenario.json").read_bytes())
    scope = fixture["source"]
    raw = "\n".join([
        'adapter_out="$(mktemp -d)/ledgers.xdr"',
        '"$NEBU_SHOWCASE_BIN_DIR/stellar-ledger-adapter" ' + chr(92),
        '  --input-format stellar-cli-ledger-json-v1 --network testnet ' + chr(92),
        f"  --chain-epoch {scope['chain_epoch']} " + chr(92),
        f"  --expect-start {scope['start']} --expect-end {scope['end']} " + chr(92),
        '  < "$result/ledger.json" > "$adapter_out"',
        'cmp "$adapter_out" "$result/ledgers.xdr"',
    ])
    body = f"""
<section class="stack gap-16">
<a href="../">All examples</a>
<h1>{escape(demo["title"])}</h1>
<p class="lede">{escape(demo["intro"])}</p>
<p class="measure">{escape(demo["artifact"])}</p>
</section>
<section class="stack gap-12"><h2 id="why">Why Stellar CLI and Nebu?</h2>
<p class="measure">{escape(demo["why"])}</p></section>
<section class="stack gap-12"><h2 id="setup">Prerequisites</h2>
<p class="measure">Linux x86_64, Stellar CLI v30.1.0, and the source build of merged Nebu G2. {escape(demo["tools"])}
 <a href="{FILES}/README.md">Install pinned tools</a> and <a href="{FILES}/versions.lock.json">check their versions</a>.</p>
<p class="small muted">{escape(demo["timing"])}. Fixture replay uses no wallet keys or external network.</p></section>
<section class="stack gap-12"><h2 id="run">Run the example</h2>
<p class="measure">From the <a href="{SOURCE}/{slug}">tested source checkout</a>, set your binary directory as shown in setup, then run:</p>
{block("Bash · fixture", snippet, run="fixture")}
{block("Recorded fixture output", display_result(slug, demo))}
{fresh}
</section>
<section class="stack gap-12"><h2 id="flow">How the pipeline works</h2>
<p class="measure"><strong>Captured response → Stellar CLI → Nebu adapter → processor → local artifact</strong></p>
<p class="measure">{escape(demo["explain"])}</p>
<p class="measure">The runner invokes Stellar CLI against the captured RPC response and keeps the CLI stdout as <code class="ic">ledger.json</code>. Replay that same output through the adapter to check the saved byte stream:</p>
{block("Bash · inspect the raw stage", raw, run="inspect")}
<p class="measure">Source scope: Testnet ledgers {escape(demo["ledger"])}, captured December 26, 2026.
 <a href="{SOURCE}/{slug}/fixtures">Captured fixtures</a> · <a href="{FILES}/{slug}/run.sh">Runner</a></p>
</section>
<section class="stack gap-12"><h2 id="inspect">Verify and explore results</h2>
<p class="measure">Inspect <code class="ic">"$result/verification.json"</code> for checks and coverage.
 <a href="{FILES}/{slug}/expected/{demo['result_file']}">Download the recorded result</a>.</p>
{block("Deliberate failing assertion" if slug == "contract-verification" else "Explore the local artifacts", extra, run="negative" if slug == "contract-verification" else "inspect")}
{negative_note}
</section>
<section class="stack gap-12"><h2 id="scope">Scope and next steps</h2>
<p class="measure">{escape(demo["scope"])}</p>
<p class="measure">For the raw framing and supported capture formats, see the
 <a href="{GITHUB}/blob/{REV}/docs/STELLAR_CLI_INTEROP.md">Stellar CLI interoperability guide</a>.</p>
</section>
"""
    return chrome(demo["title"], "../../", body.strip())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="verify checked-in HTML matches its inputs")
    args = parser.parse_args()
    pages = {DOCS / "examples/index.html": landing()}
    for slug, demo in DEMOS.items():
        pages[DOCS / "examples" / slug / "index.html"] = tutorial(slug, demo)
    for path, data in pages.items():
        if args.check:
            if not path.exists() or path.read_text() != data:
                parser.exit(1, f"Showcase page out of date: {path.relative_to(ROOT)}\n")
        else:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(data)


if __name__ == "__main__":
    main()
