# Stellar CLI and Nebu showcases

D0 provides a runnable shared harness for the three showcases defined in
NEBU-DEMO-001. Its smoke test uses a captured Testnet ledger response from
G2. Run it without credentials or internet access after installing tools.
The transport check does not claim a contract payment, reconciliation, or
application index result.

## Install the exact tools

The tested platform is Linux x86_64 with Bash, Go 1.26.12, Python 3.10 or
newer, and `just`. Build Nebu from a clean checkout of merged G2. The
showcase doctor verifies that the Go binaries name that commit in their
build metadata and that the Stellar CLI binary matches the pinned digest.

```bash
export NEBU_SHOWCASE_BIN_DIR="$(mktemp -d)"
work=$(mktemp -d)
git clone https://github.com/withObsrvr/nebu.git "$work/nebu-g2"
git -C "$work/nebu-g2" switch --detach 68b0f64316fc6bfc0d6718790ca8e5c55896ccf8
(
  cd "$work/nebu-g2"
  GOBIN="$NEBU_SHOWCASE_BIN_DIR" go install ./cmd/nebu \
    ./cmd/stellar-ledger-adapter ./cmd/stellar-event-adapter \
    ./examples/processors/ledger-change-stats/cmd/ledger-change-stats
)
asset=stellar-cli-30.1.0-x86_64-unknown-linux-gnu.tar.gz
curl -fSL --max-time 120 \
  "https://github.com/stellar/stellar-cli/releases/download/v30.1.0/$asset" \
  -o "$work/$asset"
(
  cd "$work"
  printf '%s  %s\n' 3b63e324c205273d06bced9a629b8b797b39bd160c75badfc261cebf0fcba67b "$asset" \
    | sha256sum -c -
  tar -xzf "$asset" -C "$NEBU_SHOWCASE_BIN_DIR" stellar
)
```

On NixOS, run the official Linux binary with its compatible loader and
libraries. If native execution requires a library search path, pass that
path explicitly through `NEBU_SHOWCASE_STELLAR_LIBRARY_PATH`. The
harness supplies a temporary home and Stellar config, disables dotenv
parent lookup, and passes only the explicit loopback endpoint and public
Testnet passphrase.

## Run the D0 transport smoke

From the showcase source checkout:

```bash
just showcase-doctor
just showcase-smoke ./d0-result
just showcase-test
```

The output directory must be new. The runner stages results privately and
keeps failed evidence under a labeled staging directory. It saves
`source-manifest.json`, the actual CLI `ledger.json`, the adapter's
`ledgers.xdr`, the processor's `ledger-stats.ndjson`, per-stage stderr,
and `verification.json`. The report distinguishes execution, validation,
and coverage. Its scope is the recorded Testnet range 6458381–6458382.

In the verification run, Linux provided a fresh user and network namespace
with loopback enabled and no external routes:

```bash
unshare -Urn bash -euc 'ip link set lo up; just showcase-test'
```

The reference smoke produced `PASS: 2 captured Testnet ledgers, 2 verified
reference rows`. The independent byte oracle decodes the captured RPC
metadata and checks its digest before comparing every byte with the adapter
output. The CLI's unused JSON projection placeholders are null. The
verifier accounts for those two fields while requiring equality of all
RPC-supplied fields.

See the [D0 baseline](BASELINE.md), [tool and source pins](versions.lock.json),
and [recorded evidence](fixtures/d0-evidence/verification.json).
