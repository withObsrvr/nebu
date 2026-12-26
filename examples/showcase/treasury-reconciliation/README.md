# Reconcile a test treasury

Replay five real Testnet ledgers and match outgoing treasury transfers
against synthetic internal payment records. `DEMOUSD` is a demonstration
asset with an exact issuer identity and seven decimal places. It has no
backing or redemption promise.

Use the [shared setup](../README.md) and pinned registry `token-transfer`
build described in [D1](../contract-verification/README.md). Install the
official DuckDB v1.4.3 Linux amd64 CLI and verify the
[archive and executable hashes](../versions.lock.json).

```bash
./examples/showcase/treasury-reconciliation/run.sh --mode fixture --out ./treasury-result
```

Observed on Linux x86_64:

```text
PASS: 1 amount_mismatch, 2 matched, 1 missing, 1 unexpected
```

The fixture covers Testnet ledgers 6459081–6459085. The pinned Stellar CLI
and adapter preserve the captured XDR, the Nebu origin yields movement
records, and DuckDB joins the expected rows to actual movements by
transaction hash. The scenario contains one expected outgoing payment per
transaction. The reconciliation rejects duplicate occurrences or an
ambiguous second payment for the same hash instead of guessing a match.
The test verifies sender, recipient, amount, success and issuer directly
from the applied native envelopes and excludes the same-code second issuer.
Amounts are integers in the database and strings in the JSON export.

```bash
"$NEBU_SHOWCASE_BIN_DIR/duckdb" -readonly ./treasury-result/treasury.duckdb \
  'SELECT status, count(*) FROM reconciliation GROUP BY status ORDER BY status;'
```

The [actual results](expected/reconciliation.csv) show the missing 240,000,000
atomic payment, the 10,000,000-atomic shortfall and the 70,000,000-atomic
unexpected movement. `--require-clean` returns nonzero on these known
differences. The harness's ordinary pass means those differences agree with
the scenario and independent checks.

## Fresh Testnet

With approval to fund six new disposable accounts and submit the bounded
trustline, issuance and payment scenario:

```bash
./examples/showcase/treasury-reconciliation/run.sh --mode testnet \
  --allow-testnet-writes --out ./treasury-testnet
```

The generator confirms the network and independently anchors the same
header with Horizon and RPC. It records applied receipts, then captures
the inclusive ledger range of the scoped outgoing payments. New runs
rebuild separate local artifacts. The synthetic input is limited to the
controlled scenario, so the demo does not certify treasury balances or
historical coverage outside the captured range.
