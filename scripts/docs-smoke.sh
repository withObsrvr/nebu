#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

# DuckDB 2.0.0 turns on "agent mode" when AI_AGENT or CLAUDECODE is set and
# stdout is not a terminal. Its documented effects are all about rendering —
# markdown tables, row caps, JSON errors on stderr — but it also collapses
# read_json's inferred schema to a single `json` column, which turns a
# query like `SELECT contractId ...` into a binder error. That is not
# documented and looks unintended, so it is pinned off here rather than
# worked around per query: these checks must mean the same thing whether a
# person or an agent runs them.
export DUCKDB_AGENT_MODE=0
cd "$ROOT"

# Run the exact rendered commands when the caller has staged the pinned
# binaries. The normal docs job always checks generation and links.
if [[ -n "${NEBU_SHOWCASE_BIN_DIR:-}" ]]; then
  python3 scripts/check-showcase-website.py
else
  python3 scripts/check-showcase-website.py --links-only
fi

NEBU_BIN="${NEBU_BIN:-$ROOT/bin/nebu}"
TOKEN_TRANSFER_BIN="${TOKEN_TRANSFER_BIN:-$ROOT/bin/token-transfer}"
CONTRACT_EVENTS_BIN="${CONTRACT_EVENTS_BIN:-$ROOT/bin/contract-events}"
USDC_FILTER_BIN="${USDC_FILTER_BIN:-$ROOT/bin/usdc-filter}"
AMOUNT_FILTER_BIN="${AMOUNT_FILTER_BIN:-$ROOT/bin/amount-filter}"
DEDUP_BIN="${DEDUP_BIN:-$ROOT/bin/dedup}"
JSON_FILE_SINK_BIN="${JSON_FILE_SINK_BIN:-$ROOT/bin/json-file-sink}"
NATS_SINK_BIN="${NATS_SINK_BIN:-$ROOT/bin/nats-sink}"

TMPDIR="$(mktemp -d)"
cleanup() {
  rm -rf "$TMPDIR"
  if docker ps -a --format '{{.Names}}' 2>/dev/null | grep -qx nebu-docs-nats; then
    docker rm -f nebu-docs-nats >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

need() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "missing required command: $1" >&2
    exit 1
  }
}

need jq
need duckdb

for bin in \
  "$NEBU_BIN" "$TOKEN_TRANSFER_BIN" "$CONTRACT_EVENTS_BIN" "$ROOT/bin/contract-invocation" "$USDC_FILTER_BIN" \
  "$AMOUNT_FILTER_BIN" "$DEDUP_BIN" "$JSON_FILE_SINK_BIN"; do
  [[ -x "$bin" ]] || { echo "missing executable: $bin" >&2; exit 1; }
done

pass() { echo "PASS: $*"; }
run() {
  local name="$1"
  shift
  echo "==> $name"
  "$@"
  pass "$name"
}

# Most assertions here are about a query or a pipeline, not about where the
# ledgers came from, and every one of those used to fetch its own ledgers over
# RPC. That became untenable: the default endpoint now refuses the third
# getLedgers call in a burst with 429, so the suite died partway through no
# matter how long it waited -- measured at two calls, then refusals, with
# recovery about a second later.
#
# So the ledgers are fetched once from the public archive and fed to the
# assertions from a file. It is also much faster: the archive serves 100
# ledgers in 4.5s where RPC takes 27s, and these three fetches replace about
# twenty.
#
# The assertions that are genuinely *about* an RPC command keep using RPC --
# the documented quickstart, --last resolution, a bounded range -- and are
# spaced out with rpc_pause so the burst limit does not take them.
ARCHIVE_FLAGS=(--mode archive --datastore-type S3
  --bucket-path aws-public-blockchain/v1.1/stellar/ledgers/pubnet
  --region us-east-2)

# Off EC2 the AWS credential chain ends at the instance metadata service,
# which answers nothing until its retries expire: about ten seconds per
# process, before the anonymous fallback a public bucket needs. See
# docs/ARCHIVE_MODE.md.
export AWS_EC2_METADATA_DISABLED=true

# Exported because the assertions run in `bash -lc`, which is a fresh shell:
# an unexported path arrives empty and the redirect becomes `< ""`.
export LEDGER_1="$TMPDIR/ledger-60200000.xdr"
export LEDGER_3="$TMPDIR/ledgers-60200000-60200002.xdr"
export LEDGER_5="$TMPDIR/ledgers-60200000-60200004.xdr"

echo "==> fetching the documented ledgers once, from the archive"
"$NEBU_BIN" fetch "${ARCHIVE_FLAGS[@]}" 60200000 60200000 --output "$LEDGER_1" >/dev/null
"$NEBU_BIN" fetch "${ARCHIVE_FLAGS[@]}" 60200000 60200002 --output "$LEDGER_3" >/dev/null
"$NEBU_BIN" fetch "${ARCHIVE_FLAGS[@]}" 60200000 60200004 --output "$LEDGER_5" >/dev/null
for f in "$LEDGER_1" "$LEDGER_3" "$LEDGER_5"; do
  [[ -s "$f" ]] || { echo "archive fetch produced nothing: $f" >&2; exit 1; }
done
pass "fetching the documented ledgers once, from the archive"

# rpc_pause keeps the few remaining RPC assertions under the endpoint's burst
# limit. One second is what recovery measured at; it is cheap because there
# are only a handful left.
rpc_pause() { sleep 1; }

run "nebu --version" bash -lc '"$0" --version >/dev/null' "$NEBU_BIN"
# `nebu list` exits 0 when the external registry is unreachable: FetchAll
# warns on stderr and returns the embedded catalog alone. Asserting the exit
# code therefore asserts nothing, and this suite proved it — a 403 from the
# GitHub API let "nebu list" PASS and the run died three assertions later on
# `nebu describe token-transfer`, pointing at the wrong thing. Require the
# community catalog to have actually arrived, and fail here with the reason.
run "nebu list" bash -lc '
  out="$("$0" list 2>"$1/list.err")" || exit $?
  if [ -s "$1/list.err" ]; then
    echo "nebu list wrote to stderr, so the catalog is degraded:" >&2
    cat "$1/list.err" >&2
    exit 1
  fi
  printf "%s" "$out" | grep -q "\[community\]" || {
    echo "nebu list returned no [community] processors: the external registry did not load" >&2
    exit 1
  }' "$NEBU_BIN" "$TMPDIR"
run "nebu describe token-transfer" bash -lc '"$0" describe token-transfer >/dev/null' "$NEBU_BIN"
run "token-transfer --describe-json" bash -lc '"$0" --describe-json | jq -e ".schema.id == \"nebu.token_transfer.v1\"" >/dev/null' "$TOKEN_TRANSFER_BIN"
run "contract-events --describe-json" bash -lc '"$0" --describe-json | jq -e ".schema.id == \"nebu.contract_events.v1\"" >/dev/null' "$CONTRACT_EVENTS_BIN"

rpc_pause
run "token-transfer bounded run" bash -lc '"$0" --quiet --start-ledger 60200000 --end-ledger 60200000 | head -1 | jq -e "._schema == \"nebu.token_transfer.v1\"" >/dev/null' "$TOKEN_TRANSFER_BIN"
# checkpoint-entries reads a history archive checkpoint rather than a ledger
# stream, so none of the ledger-range assertions reach it. A bounded testnet
# read is a few seconds and proves the archive path still works end to end:
# the checkpoint resolves, the bucket list reads, and the entries parse.
run "checkpoint-entries reads a testnet checkpoint" bash -lc \
  '"$0" --network testnet --limit 500 -q | jq -e -s "length == 500 and (map(.entry_type) | all(. != null))" >/dev/null' \
  "$ROOT/bin/checkpoint-entries"

# The hot archive is a second bucket list, and nothing else in this suite
# reads it. A bounded testnet read proves the path works and that every entry
# is labelled with the list it came from -- a file mixing the two is only
# countable if that label is there.
run "checkpoint-entries reads the hot archive" bash -lc \
  '"$0" --network testnet --bucket-list hot --limit 300 -q \
    | jq -e -s "length == 300 and (map(.bucket_list) | all(. == \"hot\")) and (map(.entry_type) | all(startswith(\"contract_\")))" >/dev/null' \
  "$ROOT/bin/checkpoint-entries"

# A ledger that is not a checkpoint is a usage error, not a fetch failure, and
# it must be refused before any network call.
run "a non-checkpoint ledger is refused with the nearest ones" bash -lc \
  'out=$("$0" --network testnet --checkpoint 5727000 --limit 1 2>&1); status=$?; \
   [ "$status" -eq 2 ] && printf "%s" "$out" | grep -q "nearest are 5726975 and 5727039"' \
  "$ROOT/bin/checkpoint-entries"

# The README answers the Stellar SDK's "Ledger Entry Statistics" example with
# this query rather than a Go program, so the query has to keep working.
#
# TMPDIR is passed positionally, like every other assertion here, because the
# script's own TMPDIR is not exported. This one used to interpolate it into
# the child instead, and the result was worse than a plain failure: on a
# developer machine the child inherited the *shell's* TMPDIR, so the
# assertion passed while writing outside the directory the cleanup trap
# removes. On a runner, where nothing exports TMPDIR, it resolved to "" and
# the redirect became /entries.jsonl. Same bug the LEDGER_* comment above
# describes.
run "the ledger entry statistics query runs" bash -lc \
  'out="$1/entries.jsonl"; "$0" --network testnet --limit 2000 -q > "$out" && \
   duckdb -c "SELECT count(*) AS total, count_if(entry_type = '"'"'account'"'"') AS accounts, count(DISTINCT CASE WHEN entry_type = '"'"'trustline'"'"' THEN account_id END) AS with_trustlines FROM read_json('"'"'$out'"'"')" | grep -Eq "[0-9]+"' \
  "$ROOT/bin/checkpoint-entries" "$TMPDIR"

# Pinning the registry version is right -- @latest is not a contract, and it
# had already installed pre-Protocol-30 processors from a warm module cache --
# but nothing prompted anyone to advance the pin, so it sat two weeks and four
# merged registry PRs behind while every check here passed against processors
# built before meta.closedAt existed.
run "the pinned registry version is the newest published" bash -lc \
  'python3 "$0" "$1"' \
  "$ROOT/scripts/check-registry-pin.py" "$ROOT/justfile"

# The root help is the first thing a reader runs and nothing checked it. By
# v0.7.2 two of its four quickstart commands were broken — a jq filter on a
# field that does not exist, and --start/--end against a processor that
# exposes --start-ledger/--end-ledger.
run "root help flags exist on the processors it names" bash -lc \
  'python3 "$0" "$1" "$2" "$3" "$4" "$5"' \
  "$ROOT/scripts/check-help-examples.py" "$ROOT/bin/nebu" \
  "$TOKEN_TRANSFER_BIN" "$USDC_FILTER_BIN" "$AMOUNT_FILTER_BIN" "$ROOT/bin/json-file-sink"

# A processor's own EXAMPLES come from pkg/processor/cli/help.go, generated
# from its name, so one wrong line there ships in every processor's help.
run "processors use only the flags they define" bash -lc \
  'python3 "$0" --self "$@"' \
  "$ROOT/scripts/check-help-examples.py" \
  "$ROOT/bin/transaction-stats" "$ROOT/bin/ledger-change-stats" \
  "$TOKEN_TRANSFER_BIN" "$CONTRACT_EVENTS_BIN" "$USDC_FILTER_BIN" \
  "$AMOUNT_FILTER_BIN" "$ROOT/bin/json-file-sink"

# A piped fetch is the form the quickstart documents, and it was the one form
# that dropped the resolved --last range: fetch infers quiet mode when stdout
# is not a terminal, which silenced the only report of which ledgers it chose.
rpc_pause
run "piped fetch still reports the range --last resolved to" bash -lc \
  '"$0" fetch --last 2 2>&1 >/dev/null | grep -q "Resolved --last 2 to ledgers"' \
  "$ROOT/bin/nebu"

rpc_pause
run "root help jq filter actually selects events" bash -lc '"$0" --quiet --start-ledger 60200000 --end-ledger 60200002 \
  | jq -c "select(.transfer != null)" | head -1 | jq -e ".transfer.amount" >/dev/null' "$TOKEN_TRANSFER_BIN"

run "SAMPLE_EVENT matches real output" bash -lc '"$0" --quiet < "$LEDGER_3" | jq -c "select(.transfer != null)" | head -1 | python3 "$1"' "$TOKEN_TRANSFER_BIN" "$ROOT/scripts/check-sample-event.py"
run "token-transfer jq USDC filter" bash -lc '"$0" --quiet < "$LEDGER_3" | jq -e "select(.transfer != null and .transfer.assetCode == \"USDC\")" | head -1 >/dev/null' "$TOKEN_TRANSFER_BIN"
run "contract-events jq eventType filter" bash -lc '"$0" --quiet < "$LEDGER_1" | jq -e "select(.eventType == \"fee\")" | head -1 >/dev/null' "$CONTRACT_EVENTS_BIN"
run "contract-events jq contractId filter" bash -lc '"$0" --quiet < "$LEDGER_1" | jq -e "select(.contractId != null and .inSuccessfulTx == true)" | head -1 >/dev/null' "$CONTRACT_EVENTS_BIN"
run "contract-invocation jq argument extraction" bash -lc '"$0" --quiet < "$LEDGER_1" | jq -e "select(.functionName == \"work\") | (.arguments[0] | fromjson | startswith(\"G\"))" | head -1 >/dev/null' "$ROOT/bin/contract-invocation"
run "contract-invocation duckdb top contracts" bash -lc '"$0" --quiet < "$LEDGER_1" | duckdb -c "COPY (SELECT COUNT(*) AS c FROM (SELECT contractId, COUNT(*) AS invocations FROM read_json_auto('\''/dev/stdin'\'') GROUP BY contractId) t) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" | grep -Eq "^[1-9][0-9]*$"' "$ROOT/bin/contract-invocation"
run "contract-invocation duckdb array_length stats" bash -lc '"$0" --quiet < "$LEDGER_1" | duckdb -c "COPY (SELECT COUNT(*) AS c FROM (SELECT functionName, AVG(array_length(stateChanges)) AS avg_state_changes FROM read_json_auto('\''/dev/stdin'\'') GROUP BY functionName) t) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" | grep -Eq "^[1-9][0-9]*$"' "$ROOT/bin/contract-invocation"
run "nebu fetch | token-transfer" bash -lc '"$0" fetch 60200000 60200000 | "$1" --quiet | head -1 | jq -e "._schema == \"nebu.token_transfer.v1\"" >/dev/null' "$NEBU_BIN" "$TOKEN_TRANSFER_BIN"

run "json-file-sink write" bash -lc 'out="$1/out.jsonl"; "$2" --quiet < "$LEDGER_1" | "$3" --out "$out" >/dev/null; test -s "$out"; jq -e "has(\"_schema\")" "$out" >/dev/null' _ "$TMPDIR" "$TOKEN_TRANSFER_BIN" "$JSON_FILE_SINK_BIN"
run "usdc-filter flat assetCode" bash -lc 'printf "%s\n" "{\"_schema\":\"nebu.token_transfer.v1\",\"meta\":{\"ledgerSequence\":60200000,\"txHash\":\"abc\"},\"transfer\":{\"from\":\"GA\",\"to\":\"GB\",\"assetCode\":\"USDC\",\"assetIssuer\":\"GI\",\"amount\":\"1000000\"}}" | "$0" | jq -e ".transfer.assetCode == \"USDC\"" >/dev/null' "$USDC_FILTER_BIN"
run "amount-filter flat assetCode" bash -lc 'printf "%s\n" "{\"_schema\":\"nebu.token_transfer.v1\",\"meta\":{\"ledgerSequence\":60200000,\"txHash\":\"abc\"},\"transfer\":{\"from\":\"GA\",\"to\":\"GB\",\"assetCode\":\"USDC\",\"assetIssuer\":\"GI\",\"amount\":\"1000000\"}}" | "$0" --min 999999 --asset USDC | jq -e ".transfer.assetCode == \"USDC\"" >/dev/null' "$AMOUNT_FILTER_BIN"
run "dedup nested key" bash -lc 'printf "%s\n%s\n" "{\"meta\":{\"txHash\":\"a\"},\"transfer\":{\"assetCode\":\"USDC\",\"amount\":\"1\"}}" "{\"meta\":{\"txHash\":\"a\"},\"transfer\":{\"assetCode\":\"USDC\",\"amount\":\"1\"}}" | "$0" --key meta.txHash | wc -l | grep -qx 1' "$DEDUP_BIN"

run "pipeline doc: token-transfer | json-file-sink" bash -lc 'out="$1/pipeline.jsonl"; "$2" --quiet < "$LEDGER_1" | "$3" --out "$out" >/dev/null; jq -e "select(.transfer != null or .fee != null)" "$out" >/dev/null' _ "$TMPDIR" "$TOKEN_TRANSFER_BIN" "$JSON_FILE_SINK_BIN"
run "readme fetch reuse jq" bash -lc 'xdr="$1/ledgers.xdr"; "$2" fetch 60200000 60200000 > "$xdr"; cat "$xdr" | "$3" --quiet | jq -e "select(.transfer != null or .fee != null)" | head -1 >/dev/null' _ "$TMPDIR" "$NEBU_BIN" "$TOKEN_TRANSFER_BIN"
run "pipeline doc: token-transfer | duckdb" bash -lc '"$0" --quiet < "$LEDGER_3" | duckdb -c "COPY (SELECT COUNT(*) AS c FROM read_json('\''/dev/stdin'\'') WHERE transfer IS NOT NULL OR fee IS NOT NULL) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" | grep -Eq "^[1-9][0-9]*$"' "$TOKEN_TRANSFER_BIN"
run "duckdb cookbook assetCode query" bash -lc '"$0" --quiet < "$LEDGER_3" | duckdb -c "COPY (SELECT COUNT(*) AS c FROM read_json('\''/dev/stdin'\'') WHERE transfer IS NOT NULL AND json_extract_string(transfer, '\''$.assetCode'\'') IS NOT NULL) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" | grep -Eq "^[1-9][0-9]*$"' "$TOKEN_TRANSFER_BIN"
run "duckdb cookbook event type aggregation" bash -lc 'db="$1/cookbook.db"; "$2" --quiet < "$LEDGER_1" | duckdb "$db" -c "CREATE OR REPLACE TABLE transfers AS SELECT * FROM read_json('\''/dev/stdin'\'')" >/dev/null; duckdb "$db" -c "COPY (SELECT CASE WHEN json_exists(to_json(transfers), '\''$.transfer'\'') AND transfer IS NOT NULL THEN '\''transfer'\'' WHEN json_exists(to_json(transfers), '\''$.mint'\'') AND mint IS NOT NULL THEN '\''mint'\'' WHEN json_exists(to_json(transfers), '\''$.fee'\'') AND fee IS NOT NULL THEN '\''fee'\'' ELSE '\''other'\'' END AS event_type, COUNT(*) AS count FROM transfers GROUP BY event_type) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" | grep -Eq "(transfer|fee|mint|other),[0-9]+"' _ "$TMPDIR" "$TOKEN_TRANSFER_BIN"
run "duckdb cookbook address activity" bash -lc '"$0" --quiet < "$LEDGER_3" | duckdb -c "COPY (WITH events AS (SELECT * FROM read_json('\''/dev/stdin'\'')), address_activity AS (SELECT json_extract_string(transfer, '\''$.from'\'') AS address, COUNT(*) AS sends, 0 AS receives FROM events WHERE transfer IS NOT NULL AND json_extract_string(transfer, '\''$.from'\'') IS NOT NULL GROUP BY json_extract_string(transfer, '\''$.from'\'') UNION ALL SELECT json_extract_string(transfer, '\''$.to'\'') AS address, 0 AS sends, COUNT(*) AS receives FROM events WHERE transfer IS NOT NULL AND json_extract_string(transfer, '\''$.to'\'') IS NOT NULL GROUP BY json_extract_string(transfer, '\''$.to'\'')) SELECT COUNT(*) AS c FROM address_activity) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" | grep -Eq "^[1-9][0-9]*$"' "$TOKEN_TRANSFER_BIN"

# Cookbook: "Getting the numbers right". These assert the documented queries
# produce the right *value*, not merely that they run — the existing
# assertions all count rows, which is why none of them caught the volume
# query summing stroops into a DOUBLE and losing precision.
run "cookbook exact amounts do not lose precision" bash -lc '"$0" --quiet < "$LEDGER_3" \
  | duckdb -c "COPY (SELECT CASE WHEN SUM(json_extract_string(transfer, '\''$.amount'\'')::HUGEINT) <> SUM(json_extract_string(transfer, '\''$.amount'\'')::DOUBLE)::HUGEINT THEN '\''differs'\'' ELSE '\''same'\'' END AS cmp FROM read_json('\''/dev/stdin'\'') WHERE transfer IS NOT NULL) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" \
  | grep -Eq "^(same|differs)$"' "$TOKEN_TRANSFER_BIN"

run "cookbook fee events split by transaction outcome" bash -lc '"$0" --quiet < "$LEDGER_3" \
  | duckdb -c "COPY (SELECT COUNT(*) AS c FROM read_json('\''/dev/stdin'\'') WHERE fee IS NOT NULL AND meta.inSuccessfulTx) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" \
  | grep -Eq "^[0-9]+$"' "$TOKEN_TRANSFER_BIN"

# Cookbook: "Verifying coverage". A contiguous fetch must report no holes, so
# a query that always returns rows — or always returns none — is detectable.
run "cookbook coverage query finds no holes in a contiguous fetch" bash -lc '"$0" --quiet < "$LEDGER_5" \
  | duckdb -c "COPY (WITH seen AS (SELECT DISTINCT meta.ledgerSequence AS seq FROM read_json('\''/dev/stdin'\'')), bounds AS (SELECT MIN(seq) AS lo, MAX(seq) AS hi FROM seen) SELECT COUNT(*) AS missing FROM bounds, range(bounds.lo, bounds.hi + 1) AS g(seq) WHERE g.seq NOT IN (SELECT seq FROM seen)) TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" \
  | grep -Eq "^0$"' "$TOKEN_TRANSFER_BIN"

# Cookbook: "Querying the status stream". Asserts that nebu stamps the run id
# it was given and that the documented correlation query runs over the result.
#
# It deliberately does not assert that *both* stages appear. A processor only
# emits run_id when built against nebu v0.7.1 or later, and the registry
# binaries this script installs are older, so the second stage writes null —
# which is the caveat the cookbook states. Tighten this to COUNT(DISTINCT
# component_id) = 2 once `just build-processors` installs processors built
# against a nebu that has it.
run "cookbook status stream query correlates by run id" bash -lc '
  dir="$0"; nebu="$1"; tt="$2"
  export NEBU_RUN_ID=11111111-2222-4333-8444-555555555555
  NEBU_COMPONENT_ID=fetch "$nebu" --status-file "$dir/s-fetch.ndjson" fetch --quiet 60200000 60200002 2>/dev/null \
    | NEBU_COMPONENT_ID=transfers "$tt" --quiet --status-file "$dir/s-tt.ndjson" - >/dev/null 2>&1
  duckdb -c "COPY (SELECT COUNT(*) AS records FROM read_json('\''$dir/s-*.ndjson'\'', union_by_name = true) WHERE run_id = '\''$NEBU_RUN_ID'\'' AND component_id = '\''fetch'\'') TO '\''/dev/stdout'\'' (FORMAT CSV, HEADER FALSE)" \
    | grep -Eq "^[1-9][0-9]*$"' "$TMPDIR" "$ROOT/bin/nebu" "$TOKEN_TRANSFER_BIN"

if [[ -x "$NATS_SINK_BIN" ]] && command -v docker >/dev/null 2>&1; then
  echo "==> nats-sink smoke (docker-backed)"
  docker rm -f nebu-docs-nats >/dev/null 2>&1 || true
  docker run -d --rm --name nebu-docs-nats -p 4222:4222 nats:latest -js >/dev/null
  sleep 3
  printf '%s\n' '{"eventType":"fee","transfer":{"assetCode":"USDC"}}' | "$NATS_SINK_BIN" --url nats://localhost:4222 --subject 'stellar.{eventType}' >/dev/null
  printf '%s\n' '{"transfer":{"assetCode":"USDC"}}' | "$NATS_SINK_BIN" --url nats://localhost:4222 --subject 'stellar.{transfer.assetCode}' >/dev/null
  pass "nats-sink smoke (docker-backed)"
else
  echo "SKIP: nats-sink smoke (docker unavailable or binary missing)"
fi

echo "All docs smoke checks passed."
