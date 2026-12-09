# Raw contract events with `stellar-xdr`

This prototype keeps the Go processor focused on ledger context and event
extraction. It emits one JSON object per contract event, with each topic and
the data value serialized as base64 XDR. It includes both transaction-level
events (such as unified fee events) and operation-level contract events, with
`event_scope` recording which stream they came from. `decode.sh` sends those
individual values to `stellar-xdr` and produces readable JSONL.

Build and run it on a bounded range:

```bash
go build -o /tmp/raw-contract-events ./examples/processors/raw-contract-events/cmd/raw-contract-events
nebu fetch 65869009 65869009 | /tmp/raw-contract-events | bash examples/processors/raw-contract-events/decode.sh | jq -c .
```

The decoded values remain generic ScVals. For example, `{"i128":"-5211"}`
is an integer value; deciding whether it means an XLM fee, token amount, or
something else requires the contract's event convention. The first symbol
topic is surfaced as `event` for convenience, while all decoded topics and
data remain present.

This is a prototype and currently starts `stellar-xdr` once for each topic and
data value because the CLI does not accept a stream of separately base64
encoded values in one invocation. It is useful for bounded ranges and
exploration; a batch decoder would make large ranges more efficient.

Each record includes an `event_id` scoped by the SHA-256 Stellar network ID,
ledger, transaction hash, event scope, and event position. Operation indexes
are one-based per SEP-35, matching `token-transfer`; `event_index` is a
zero-based position within that operation or transaction-stage event list.
This makes separately emitted events from the same operation distinguishable
for replay and storage. The ID identifies the raw event position; decoded
content does not change its identity.
