# Verify a smart contract payment

The contract transfers test XLM from a disposable payer to a merchant and
a fee recipient, publishes `paid:v1`, and increments a payment counter.
See the [shared setup](../README.md) and [registry baseline](../BASELINE.md).
Build the two reference registry origins from the pinned registry checkout
`8fafc3deeaff3c049628ad12662ef9f060151e11` using Go 1.26.12.

```bash
for processor in token-transfer contract-events; do
  (cd "$NEBU_REGISTRY_CHECKOUT/processors/$processor" &&
    GOBIN="$NEBU_SHOWCASE_BIN_DIR" GOWORK=off go install "./cmd/$processor")
done
./examples/showcase/contract-verification/run.sh --mode fixture --out ./payment-result
```

Observed on Linux x86_64 after installation:

```text
PASS: 12500000 principal + 100000 service fee (atomic test XLM), counter +1
```

The public Testnet transaction
`9d75bdde69557ad23a516d0c37e491268f9cccead11f40b31adb491919dc0a62`
applied in ledger 6459024. The CLI confirms the transaction envelope hash,
decodes the applied transaction result and metadata, and reveals the
original paid event. The pinned token-transfer and contract-events
origins independently process the same raw XDR. The verifier compares the
transaction, event and exact scoped movements with the planned amounts,
recipient balance deltas and counter. The transaction's network fee was
16,274 atomic test XLM, separately from the 100,000-atomic-unit service fee.
The one-ledger fixture contained 90 movement records and 125 event records
before scope filtering. The checked result contains two transfers and
one paid event.

Deliberately change only the assertion:

```bash
./examples/showcase/contract-verification/run.sh --mode fixture \
  --expect-principal 12500001 --out ./payment-negative
```

The verifier exits 1 and reports
`principal: expected 12500001, observed 12500000`.
Failed evidence remains under a labeled staging path. Fixture coverage
applies to the captured ledger and explicitly checked movement variants.

## Fresh public Testnet run

Install Rust 1.95.0 with `wasm32v1-none` and a working LLVM linker.
Build from the checked-in Cargo.lock with the pinned CLI:

```bash
(
  cd examples/showcase/contract-verification/contract
  "$NEBU_SHOWCASE_BIN_DIR/stellar" contract build --locked --optimize=false \
    --out-dir "$NEBU_SHOWCASE_BIN_DIR/wasm"
)
./examples/showcase/contract-verification/run.sh --mode testnet \
  --allow-testnet-writes --wasm "$NEBU_SHOWCASE_BIN_DIR/wasm/showcase_payment.wasm" \
  --out ./payment-testnet
```

Run only with approval for three disposable Friendbot-funded accounts and
the test contract deployment and invocation. The live generator confirms
the official public Testnet passphrase and Protocol 30, anchors the same
ledger header against Horizon and RPC, and records the applied receipt.
CLI signing configuration lives in a temporary home. This example asserts
the captured payment scenario. It makes no contract security or full
ledger-history certification.
