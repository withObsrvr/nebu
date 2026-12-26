#!/usr/bin/env bash
# Build and checksum the selected commit into an unused staging directory.
set -euo pipefail

if [[ $# != 1 || $1 != /* ]]; then
  echo 'usage: scripts/stage-g2-artifacts.sh /absolute/new/staging-directory' >&2
  exit 2
fi
destination=$1
cd "$(dirname "$0")/.."
if [[ -n $(git status --porcelain) ]]; then
  echo 'stage from a clean checkout so the recorded source matches the binary' >&2
  exit 1
fi
mkdir -- "$destination"
commit=$(git rev-parse HEAD)
go build -trimpath -buildvcs=true -o "$destination/nebu" ./cmd/nebu
for name in stellar-ledger-adapter stellar-event-adapter; do
  go build -trimpath -buildvcs=true -o "$destination/$name" "./cmd/$name"
done
for name in ledger-change-stats ledger-change-filter ledger-change-file; do
  go build -trimpath -buildvcs=true -o "$destination/$name" "./examples/processors/ledger-change-stats/cmd/$name"
done
cp internal/capabilityindex/snapshot.json "$destination/snapshot.json"
go version > "$destination/GO_VERSION"
printf '%s\n' "$commit" > "$destination/SOURCE_COMMIT"
(
  cd "$destination"
  sha256sum nebu stellar-ledger-adapter stellar-event-adapter ledger-change-stats \
    ledger-change-filter ledger-change-file snapshot.json GO_VERSION SOURCE_COMMIT > SHA256SUMS
)
NEBU_INTEROP_BIN_DIR="$destination" tests/integration/stellar_cli_interop.sh
