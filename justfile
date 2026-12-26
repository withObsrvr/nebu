# nebu task runner.
#
# Two commands from a fresh clone: `direnv allow` (or `nix develop`),
# then `just test`. Run `just` with no arguments to list every recipe.

# Process substitution in `api-check` is a bash extension; dash would
# fail on it. -u catches unset variables, -c runs the recipe body as a
# single script.
set shell := ["bash", "-uc"]

version := `git describe --tags --always --dirty 2>/dev/null || echo dev`

# Pinned version of the processor registry that `build-processors` installs.
#
# This was `@latest`, which is not a version. Two developers, or CI on two
# days, could get different binaries from the same command — against both P-6
# ("the same inputs produce the same build") and BUILD-2 ("dependencies MUST
# be pinned"), and P-4 is blunt about it: "'Latest' is never a contract".
#
# It was not theoretical. Go resolves `@latest` against the pseudo-version
# list in the local module cache, so a machine with a warm cache kept
# installing pre-Protocol-30 processors after the registry had been upgraded
# — silently, with no error, producing binaries that cannot decode a Protocol
# 30 ledger.
#
# The registry publishes no per-module semver tags, so a pseudo-version is
# what there is to pin. Bump this when the registry moves; `just
# build-processors` then tells you exactly which registry build you have.
registry_version := "v0.0.0-20261214163202-8fafc3deeaff"
ldflags := "-X github.com/withObsrvr/nebu/pkg/version.Version=" + version

# List all recipes (default when `just` is run with no arguments).
default:
    @just --list

# Everything the CI merge gate enforces, cheap checks first so failures
# surface fast. Run this before pushing.

# Run every check the CI merge gate enforces.
ci: fmt-check vet build test-short api-check toolchain-check stream-owner-check discard-check secret-scan
    @echo "✓ CI checks passed"

alias all := everything

# Full test suite, then build.
everything: test build

# Includes the network-dependent pkg/source/rpc tests; use `just
# test-short` to skip those.

# Full test suite with the race detector.
test:
    go test -race -v ./...

# This is what CI runs, so a green gate never depends on a reachable
# Stellar RPC endpoint.

# Test suite without the network-dependent RPC tests.
test-short:
    go test -race -short ./...

# Run pipelines end to end against installed processor binaries.
test-integration: build-processors
    ./tests/integration/test_pipelines.sh

# Build the nebu CLI, then compile every package.
build: build-cli
    go build -v ./...

# Build just the nebu CLI into bin/nebu.
build-cli:
    mkdir -p bin
    go build -ldflags "{{ ldflags }}" -o bin/nebu ./cmd/nebu

# Install nebu into $GOBIN (or ~/go/bin).
install: build-cli
    go install ./cmd/nebu

# gofmt the tree.
fmt:
    go fmt ./...

# `gofmt -l` prints offenders but exits 0, so the status has to come
# from its output.

# Fail if any file is not gofmt-clean.
fmt-check:
    #!/usr/bin/env bash
    set -euo pipefail
    unformatted="$(gofmt -l . | grep -v '^.direnv/' || true)"
    if [ -n "$unformatted" ]; then
        echo "ERROR: these files are not gofmt-clean:"
        echo "$unformatted"
        echo ""
        echo "Fix with: just fmt"
        exit 1
    fi
    echo "✓ All files are gofmt-clean"

# Run go vet.
vet:
    go vet ./...

# go.mod's `toolchain` line is the single source of truth for the compiler:
# CI resolves Go from it, and the dev shell's Go is a bootstrap that switches
# to it. But in workspace mode `go.work`'s own toolchain line wins, so a
# go.work left behind pins developers to the older compiler while CI, which
# installs from go.mod and never downgrades, stays green.
#
# That is not hypothetical: go.mod was moved to go1.26.11 for GO-2026-6859
# and go.work still said go1.26.10, so every local `just ci` ran on the
# vulnerable toolchain and `govulncheck ./...` reported one reachable
# vulnerability while the merge gate passed.

# Turning a ledger range into a stream is one decision and pkg/source owns it.
# cmd/nebu/fetch.go keeps a second copy, which already cost a real bug: the
# over-fetch fix landed in pkg/source/rpc and never reached `nebu fetch`.
# Collapsing them moves a stable surface, so the copies that exist are frozen
# by count and a third one fails here.

# Fail when a new package builds its own ledger stream.
stream-owner-check:
    python3 scripts/check-ledger-stream-owners.py

# Takes the base ref to compare against; CI passes the pull request's base.
# Fail if a change to a published interface carries no changelog entry.
changelog-check base="origin/main":
    python3 scripts/check-changelog.py {{base}}

# Fail if an error is discarded without a comment saying why.
discard-check:
    python3 scripts/check-discarded-errors.py

# Fail if a credential is committed anywhere in the tree.
# gitleaks comes from the dev shell; CI installs it as a step.
secret-scan:
    #!/usr/bin/env bash
    set -euo pipefail
    if ! command -v gitleaks > /dev/null; then
        echo "WARNING: gitleaks not found; skipping the secret scan."
        echo "It is provided by the dev shell — run 'direnv allow' or 'nix develop'."
        exit 0
    fi
    gitleaks dir . --no-banner --redact

# Fail if go.work and go.mod disagree on the Go toolchain.
toolchain-check:
    #!/usr/bin/env bash
    set -euo pipefail
    mod="$(awk '/^toolchain /{print $2}' go.mod)"
    if [ -z "$mod" ]; then
        echo "ERROR: go.mod has no toolchain line to pin the compiler."
        exit 1
    fi
    if [ ! -f go.work ]; then
        echo "✓ Toolchain pinned by go.mod ($mod); no go.work to diverge"
        exit 0
    fi
    work="$(awk '/^toolchain /{print $2}' go.work)"
    if [ "$work" != "$mod" ]; then
        echo "ERROR: go.work pins $work but go.mod pins $mod."
        echo "In workspace mode go.work wins, so developers would build with"
        echo "$work while CI builds with $mod. Make them match:"
        echo "  go work edit -toolchain $mod"
        exit 1
    fi
    echo "✓ go.work and go.mod agree on the toolchain ($mod)"

# Not part of `just ci`: the existing findings are untriaged, so wiring
# it into the merge gate would block every PR. Provided by the dev shell.

# Run golangci-lint.
lint:
    #!/usr/bin/env bash
    set -euo pipefail
    if ! command -v golangci-lint > /dev/null; then
        echo "ERROR: golangci-lint not found."
        echo "It is provided by the dev shell — run 'direnv allow' or 'nix develop'."
        exit 1
    fi
    golangci-lint run ./...

# Remove bin/ and Go build artifacts.
clean:
    go clean
    rm -rf bin/

# Regenerate protobuf code.
gen-protos:
    @echo "Generating protobuf code..."
    ./scripts/gen-protos.sh

# Verify the CLI examples in the docs still work.
docs-smoke:
    ./scripts/docs-smoke.sh

# Regenerate the agent skill docs from their sources.
sync-skill-docs:
    ./scripts/sync-skill-docs.sh

# Run the minimal origin example.
run-example:
    go run examples/simple_origin/main.go

# Installs published processors from nebu-processor-registry and builds
# the two in-repo educational processors.

# Build every processor binary into bin/.
build-processors:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Installing published processors from nebu-processor-registry..."
    mkdir -p bin
    processors=(token-transfer contract-events contract-invocation usdc-filter \
                amount-filter time-window dedup json-file-sink nats-sink postgres-sink)
    # The registry is a multi-module repository. Prime each nested module's
    # version metadata before go install so the proxy doesn't resolve only the
    # parent module at a pseudo-version and report that it lacks the package.
    for p in "${processors[@]}"; do
        GOWORK=off go list -m \
            "github.com/withObsrvr/nebu-processor-registry/processors/$p@{{ registry_version }}" >/dev/null
    done
    for p in "${processors[@]}"; do
        GOWORK=off GOBIN="$(pwd)/bin" go install \
            "github.com/withObsrvr/nebu-processor-registry/processors/$p/cmd/$p@{{ registry_version }}"
    done
    echo "  registry: {{ registry_version }}"
    echo "Building in-repo educational processors..."
    go build -ldflags "{{ ldflags }}" -o bin/transaction-stats ./examples/processors/transaction-stats/cmd/transaction-stats
    go build -ldflags "{{ ldflags }}" -o bin/ledger-change-stats ./examples/processors/ledger-change-stats/cmd/ledger-change-stats
    go build -ldflags "{{ ldflags }}" -o bin/checkpoint-entries ./examples/processors/checkpoint-entries/cmd/checkpoint-entries
    echo "✓ All processor binaries built in ./bin/"

# Run after an intentional change to pkg/processor or pkg/source, then
# commit the .api/ diff alongside the code change.

# Regenerate the stable-API snapshots in .api/.
api-snapshot:
    mkdir -p .api
    go doc -all ./pkg/processor > .api/processor.txt
    go doc -all ./pkg/source > .api/source.txt
    go doc -all ./pkg/source/rpc > .api/source-rpc.txt
    go doc -all ./pkg/source/storage > .api/source-storage.txt
    go doc -all ./pkg/runtime > .api/runtime.txt
    @echo "✓ API snapshots regenerated in .api/"

# On drift: confirm the change is acceptable per docs/STABILITY.md, run
# `just api-snapshot`, and commit the .api/ diff so reviewers see the
# contract surface move.

# Verify the stable Go API matches the committed snapshots.
api-check:
    #!/usr/bin/env bash
    set -euo pipefail
    mkdir -p .api
    if ! diff -u .api/processor.txt <(go doc -all ./pkg/processor); then
        echo ""
        echo "ERROR: pkg/processor public API has drifted from the committed snapshot."
        echo "If this change is intentional and acceptable per docs/STABILITY.md,"
        echo "regenerate the snapshot with: just api-snapshot"
        exit 1
    fi
    if ! diff -u .api/source.txt <(go doc -all ./pkg/source); then
        echo ""
        echo "ERROR: pkg/source public API has drifted from the committed snapshot."
        echo "If this change is intentional and acceptable per docs/STABILITY.md,"
        echo "regenerate the snapshot with: just api-snapshot"
        exit 1
    fi
    # The concrete sources are stable in their constructors and the interfaces
    # they satisfy -- the only documented way to obtain a LedgerSource, and
    # what every shipped library example imports. Their internal defaults and
    # tuning are deliberately NOT frozen: `go doc` does not show a function
    # body, so a change like the request-buffer sizing that stopped a
    # one-ledger read from downloading ten moves nothing here. See the
    # "concrete ledger sources" row in docs/STABILITY.md.
    for pkg in rpc storage; do
        if ! diff -u ".api/source-$pkg.txt" <(go doc -all "./pkg/source/$pkg"); then
            echo ""
            echo "ERROR: pkg/source/$pkg public API has drifted from the committed snapshot."
            echo "Constructors and the interfaces these types satisfy are stable."
            echo "If this change is intentional and acceptable per docs/STABILITY.md,"
            echo "regenerate the snapshot with: just api-snapshot"
            exit 1
        fi
    done
    # pkg/runtime is committed at its entry points: NewRuntime, the signatures
    # of RunOrigin/SetPolicy/Use, and the existing fields of the hook structs.
    #
    # This is a drift detector, not a break detector: `go doc -all` lists every
    # exported method, so *adding* one trips this too even though it breaks no
    # caller. That is the intended cost. Runtime is a struct rather than an
    # interface and the hook structs are built with keyed fields, so the growth
    # STABILITY.md predicts is additive and permitted by policy -- it just has
    # to be acknowledged by regenerating the snapshot, the same bargain
    # pkg/processor and pkg/source already make.
    if ! diff -u .api/runtime.txt <(go doc -all ./pkg/runtime); then
        echo ""
        echo "ERROR: pkg/runtime public API has drifted from the committed snapshot."
        echo "Changing NewRuntime, RunOrigin, SetPolicy, Use, or an existing hook"
        echo "struct field is a breaking change: see the deprecation process in"
        echo "docs/STABILITY.md. ADDING a method, field or hook is permitted --"
        echo "it shows up here only so it is acknowledged."
        echo "Either way, if the change is intended: just api-snapshot"
        exit 1
    fi
    echo "✓ Stable API surfaces match committed snapshots"

# Check the pinned developer showcase dependencies without network access.
showcase-doctor:
    ./examples/showcase/common/doctor.sh

# Run the pinned CLI and Nebu against the captured G2 Testnet response.
showcase-smoke out:
    python3 examples/showcase/common/showcase.py smoke --out {{ quote(out) }}

# Verify the D0 showcase path and fixture failure handling offline.
showcase-test:
    python3 -m unittest discover -s examples/showcase/tests

# Verify an applied contract payment using the captured fixture by default.
showcase-contract mode="fixture" out="showcase-contract-result":
    ./examples/showcase/contract-verification/run.sh --mode {{ quote(mode) }} --out {{ quote(out) }}

# Reconcile the real captured demo asset movements against synthetic records.
showcase-treasury mode="fixture" out="showcase-treasury-result":
    ./examples/showcase/treasury-reconciliation/run.sh --mode {{ quote(mode) }} --out {{ quote(out) }}

# Build the local application-event database and Parquet from captured Testnet data.
showcase-index mode="fixture" out="showcase-index-result":
    ./examples/showcase/application-index/run.sh --mode {{ quote(mode) }} --out {{ quote(out) }}

# Replay all three showcases into separate new directories.
showcase-all mode="fixture" out="showcase-results":
    test {{ quote(mode) }} = fixture
    mkdir -- {{ quote(out) }}
    just showcase-contract fixture {{ quote(out + "/contract") }}
    just showcase-treasury fixture {{ quote(out + "/treasury") }}
    just showcase-index fixture {{ quote(out + "/index") }}

# Check the published example snippets by executing the rendered commands.
showcase-site-smoke:
    python3 scripts/check-showcase-website.py
