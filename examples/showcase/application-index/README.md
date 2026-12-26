# Build a local application index

Replay three applied `paid:v1` invocations from Testnet ledgers
6459024–6459026. No prior demo run is required. Use the
[shared pinned tools](../README.md), the pinned registry `token-transfer`
and `contract-events` builds from [D1](../contract-verification/README.md),
and [DuckDB v1.4.3](../versions.lock.json).

```bash
./examples/showcase/application-index/run.sh --mode fixture --out ./app-result
```

Observed on Linux x86_64:

```text
PASS: 3 applied events, 3 RPC observations, verified DuckDB and Parquet
```

The primary path captures full ledgers with Stellar CLI and feeds exact XDR
through the Nebu adapter and `contract-events`. The same raw file feeds
`token-transfer`. Three target events were isolated from 265 registry
event records. The paid payload and transaction status are checked against
native applied metadata. `case2` occurred twice in distinct transactions.
The database retains both occurrences.

The secondary path uses a separate recorded RPC page, Stellar CLI
`events`, and the Nebu event adapter. It stores source IDs in `rpc_events`.
The recorded request limits the window and event count. The source page's
cursor is recorded in `rpc-source.json`; the replay service refuses extra
pages. RPC rows remain at unknown coverage. The verifier compares the
shared transaction, ledger, contract, topics and value bytes, preserving
the different source identities. Capability discovery reads G2 metadata
without executing binaries. The registry `contract-events` processor
uses its pinned v1 descriptor.

```bash
"$NEBU_SHOWCASE_BIN_DIR/duckdb" -readonly ./app-result/app.duckdb \
  'SELECT reference,count(*) AS payments FROM contract_events GROUP BY reference ORDER BY reference;'
"$NEBU_SHOWCASE_BIN_DIR/duckdb" -c \
  "SELECT ledger,reference FROM read_parquet('./app-result/events.parquet') ORDER BY ledger;"
```

The [verified SQL output](expected/query-results.json) contains one
`case1` and two `case2` rows grouped by reference. The runner reopens the
database and Parquet, compares logical rows in both directions, and
checks aggregate amounts against independent native event evidence. Each
run builds a new database. No incremental append is supported.

For fresh data, build the [D1 contract](../contract-verification/README.md)
and acquire explicit approval for disposable Testnet funding and the
three applied invocations:

```bash
./examples/showcase/application-index/run.sh --mode testnet \
  --allow-testnet-writes --wasm "$NEBU_SHOWCASE_BIN_DIR/wasm/showcase_payment.wasm" \
  --out ./app-testnet
```
