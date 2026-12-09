#!/usr/bin/env bash
# Decode the raw ScVal XDR stream. This starts stellar-xdr once per ScVal,
# matching its current single-base64 input mode.
set -euo pipefail

command -v jq >/dev/null || { echo "decode.sh: jq is required" >&2; exit 127; }
command -v stellar-xdr >/dev/null || { echo "decode.sh: stellar-xdr is required" >&2; exit 127; }

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT

while IFS= read -r event || [[ -n "$event" ]]; do

  : >"$tmpdir/topics.jsonl"
  while IFS= read -r topic; do
    decoded=$(stellar-xdr decode --type ScVal --input single-base64 --output json <<<"$topic")
    jq -cn --argjson value "$decoded" '$value' >>"$tmpdir/topics.jsonl"
  done < <(jq -r '.topics_xdr[]' <<<"$event")

  topics=$(jq -s '.' "$tmpdir/topics.jsonl")
  data_b64=$(jq -r '.data_xdr' <<<"$event")
  data=$(stellar-xdr decode --type ScVal --input single-base64 --output json <<<"$data_b64")

  jq -cn --argjson event "$event" --argjson topics "$topics" --argjson data "$data" '
    ($topics[0] // {}) as $first_topic |
    ($first_topic | keys[0] // "") as $topic_kind |
    {
      ledger: $event.ledger,
      event_id: $event.event_id,
      transaction: $event.transaction,
      transaction_index: $event.transaction_index,
      event_scope: $event.event_scope,
      operation_index: $event.operation_index,
      event_index: $event.event_index,
      stage: $event.stage,
      successful: $event.successful,
      contract: $event.contract,
      event: (if $topic_kind == "symbol" then $first_topic.symbol else null end),
      topics: $topics,
      data: $data
    }
  '
done
