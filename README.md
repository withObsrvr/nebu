# nebu

**Make Stellar data composable.** nebu turns Stellar ledgers into streams of JSON that any program can read. Standalone processors extract and filter events; Unix pipes connect them to `jq`, DuckDB, Postgres, NATS, or your own code.

Start with a pipe. Add infrastructure when you need it.

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -c 'select(.transfer.assetCode == "USDC"
      and .transfer.assetIssuer == "GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN")'
```

Stellar provides the ledger data. nebu (pronounced "neh-boo") makes it easy to pipe: it packages Stellar's supported indexing primitives (RPC-backed ledger access, the ingest SDK, XDR-native extraction) as standalone processor binaries behind a stable Go contract. Each processor does one job and speaks newline-delimited JSON on stdin and stdout.

nebu is two things in one repo:

1. A small, **stable Go contract** ([`pkg/processor`](./pkg/processor) and [`pkg/source`](./pkg/source)) that anyone can implement to write a Stellar processor — origin, transform, or sink. External processors live in their own Go modules and depend only on this contract; they get a CLI, a JSON-schema-emitting `--describe-json` protocol, and runtime observability hooks for free.
2. A **CLI** for discovering, installing, and composing standalone processors with `jq`, DuckDB, and other Unix tools.

Reference and community processors live in the [nebu processor registry](https://github.com/withObsrvr/nebu-processor-registry). The small processors under [`examples/processors/`](./examples/processors/) are educational examples that are not published by the external registry. Processors are independent executables: build one to extract a new event type, decode a protocol, filter a stream, or write to another service. Ship it as its own binary, register it with a [`description.yml`](./docs/REGISTRY_SPEC.md), and anyone can `nebu install` it. You don't need to change nebu core to extend it.

Named after the Nebuchadnezzar from The Matrix: the vessel that carries data from on-chain truth to your applications.

## Stellar CLI examples

Replay three verified Testnet showcases. The examples check a contract
payment, reconcile an issued test asset, and build a DuckDB and Parquet
application index. See the [Examples review pages](docs/examples/index.html)
and the [pinned setup](examples/showcase/README.md).

## What you can build

nebu doesn't ship an indexer. It gives you the parts.

- **Custom indexers.** Extract the transfers, contract events, and invocations your application needs, and write them where you want: a JSONL file, Postgres, or a NATS subject.
- **Analytics.** Pipe events into DuckDB and query them with SQL. There is no warehouse to stand up first.
- **Alerts and automations.** Follow the chain live and hand matching events to a queue or a script.
- **Protocol-specific tools.** Pair the generic origins with your own decoder to track one protocol, and publish it as a processor without touching nebu core.

## Two ways in

**I want to work with Stellar data →** Install the CLI, pick a processor, and pipe its events into `jq` or DuckDB. No Go required. Jump to [Quick Start](#quick-start) below.

**I want to build a processor →** Implement a small contract, ship it as its own binary, and register it with a `description.yml`. Your repo, your release cadence. The contract is in [`pkg/processor`](./pkg/processor) (just `Processor`, `Origin`, `Transform`, `Sink`, `Emitter[T]`, `Reporter`) and [`pkg/source`](./pkg/source) (`LedgerSource`). Both are committed-stable per [docs/STABILITY.md](./docs/STABILITY.md), enforced by a CI check against committed API snapshots in [`.api/`](./.api/). The full proto-first walkthrough lives in the registry repo: [BUILDING_PROTO_PROCESSORS.md](https://github.com/withObsrvr/nebu-processor-registry/blob/main/BUILDING_PROTO_PROCESSORS.md). For runtime extensibility (metrics, tracing, progress bars, agent gating), see [docs/HOOKS.md](./docs/HOOKS.md).

## Website and release notes

- **Website / quickstart:** [nebu.withobsrvr.com](https://nebu.withobsrvr.com)
- **Current release:** [v0.8.0](https://github.com/withObsrvr/nebu/releases/tag/v0.8.0)
- **Changelog:** [CHANGELOG.md](./CHANGELOG.md)
- **CLI exit codes:** [docs/EXIT_CODES.md](./docs/EXIT_CODES.md)
- **Checkpoint and resume:** [docs/CHECKPOINTS.md](./docs/CHECKPOINTS.md)
- **Machine-readable status:** [docs/STATUS_STREAM.md](./docs/STATUS_STREAM.md)
- **Processor/orchestrator boundary:** [docs/FLOWCTL_INTEGRATION.md](./docs/FLOWCTL_INTEGRATION.md)

**Processors:**
- **Published origins, transforms, and sinks:** [nebu processor registry](https://github.com/withObsrvr/nebu-processor-registry/tree/main/processors)
- **In-repo educational origins:** [`transaction-stats`](./examples/processors/transaction-stats), [`ledger-change-stats`](./examples/processors/ledger-change-stats)

**Coming next:**
- Serializable pipeline descriptors (IndexDescriptor) as the canonical hand-off format between nebu and AI agents
- Presets catalog of well-known ledger ranges, contract IDs, and pipeline templates
- Contract module extraction (`pkg/processor` → `nebu-api`) — deferred until external demand justifies the migration cost

## Quick Start

The canonical quickstart now lives on the website:

- **Query data:** https://nebu.withobsrvr.com/quickstart.html
- **Build processors:** https://nebu.withobsrvr.com/build-processors.html

For GitHub readers, here's the shortest successful local path today:

```bash
go install github.com/withObsrvr/nebu/cmd/nebu@latest
export PATH="$HOME/go/bin:$PATH"

nebu install token-transfer
token-transfer --start-ledger 60200000 --end-ledger 60200001
```

The published Docker image contains the nebu CLI. Published processors are released independently from the processor registry and are not bundled into this image:

```bash
docker run --rm withobsrvr/nebu:latest --version
docker run --rm withobsrvr/nebu:latest \
  fetch 60200000 60200001 > ledgers.xdr
```

Install processors separately with `nebu install <name>`, or build a pipeline image from the external registry as shown in [`examples/deployments/flyio/`](./examples/deployments/flyio/).

For development inside this repo:

```bash
git clone https://github.com/withObsrvr/nebu && cd nebu
just install
export PATH="$HOME/go/bin:$PATH"

nebu install token-transfer
token-transfer --start-ledger 60200000 --end-ledger 60200001
```

**Output:** You'll see newline-delimited JSON events streaming to stdout, like:
```json
{"_schema":"nebu.token_transfer.v1","_nebu_version":"v0.7.11","network":"pubnet","meta":{"ledgerSequence":65430000,"closedAtUnix":"1794436042","closedAt":"2026-11-11T22:27:22.000Z","txHash":"165fee89...","transactionIndex":1,"eventId":"7ac33997544e3175d266bd022439b22cdb16508c01163f26e5cb2a3e1045a979:65430000:165fee89...:1","eventIndex":1,"operationIndex":0,"operationIndexValue":0,"contractAddress":"CAS3J7GY...","inSuccessfulTx":true,"toMuxedInfo":null},"transfer":{"from":"GA3HLUKH...","to":"CC3TDKJD...","assetCode":"USDC","assetIssuer":"GAGVZMOD...","amount":"95667990","assetType":"issued"}}
```

**Next steps - Build pipelines:**

```bash
# Pipe to jq for filtering
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  jq 'select(.transfer.assetCode == "USDC"
      and .transfer.assetIssuer == "GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN")'

# Pipe to DuckDB for SQL analytics
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  duckdb -c "SELECT COUNT(*) as transfers FROM read_json('/dev/stdin') WHERE transfer IS NOT NULL"

# Separate fetching from processing (reusable data)
nebu fetch 60200000 60200100 > ledgers.xdr
cat ledgers.xdr | token-transfer | jq 'select(.transfer != null)'
```

### As a Go Library

Nebu can be embedded as a Go library on top of Stellar's ingest primitives. See these runnable examples:

- [`examples/simple_origin/main.go`](./examples/simple_origin/main.go) — minimal origin + runtime wiring
- [`examples/go-library/transaction-stats/main.go`](./examples/go-library/transaction-stats/main.go) — transaction statistics over an RPC-backed ledger range
- [`examples/go-library/ledger-change-stats/main.go`](./examples/go-library/ledger-change-stats/main.go) — ledger change statistics over an RPC-backed ledger range
- [`examples/go-library/README.md`](./examples/go-library/README.md) — how the Go examples relate to their standalone CLI processor forms

Run them with:

```bash
go run ./examples/simple_origin/main.go
go run ./examples/go-library/transaction-stats/main.go
go run ./examples/go-library/ledger-change-stats/main.go
```

The same ideas are also packaged as example standalone Nebu processors:

- [`examples/processors/transaction-stats`](./examples/processors/transaction-stats)
- [`examples/processors/ledger-change-stats`](./examples/processors/ledger-change-stats)

## Getting Started

Common commands to get you started with nebu:

**Extract token transfers from Stellar:**

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100
```

**Filter events with jq (USDC transfers only):**

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  jq 'select(.transfer.assetCode == "USDC"
      and .transfer.assetIssuer == "GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN")'
```

**Stream continuously from a ledger (like `tail -f`):**

```bash
nebu fetch 60200000 --follow | token-transfer
```

**Send events to multiple destinations (NATS, file, and terminal):**

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  tee >(nats-sink --subject "stellar.transfers" --jetstream) | \
  tee >(json-file-sink --out transfers.jsonl) | \
  jq -r '"Ledger \(.meta.ledgerSequence): \(.transfer.amount)"'
```

**Analyze with SQL using DuckDB:**

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  duckdb -c "
    SELECT
      json_extract_string(transfer, '$.assetCode') as asset,
      json_extract_string(transfer, '$.assetIssuer') as issuer,
      COUNT(*) as count,
      SUM(json_extract_string(transfer, '$.amount')::HUGEINT) as volume
    FROM read_json('/dev/stdin')
    WHERE transfer IS NOT NULL
    GROUP BY asset, issuer
    ORDER BY volume DESC
  "
```

**Fetch raw ledger XDR (separating fetch from processing):**

```bash
nebu fetch 60200000 60200100 > ledgers.xdr
cat ledgers.xdr | token-transfer | jq
```

**Fetch from historical archives (public AWS S3 bucket, no credentials):**

```bash
nebu fetch --mode archive \
  --datastore-type S3 \
  --bucket-path "aws-public-blockchain/v1.1/stellar/ledgers/pubnet" \
  --region us-east-2 \
  62080000 62081000 | gzip > historical.xdr.gz
```

**Use premium RPC endpoints with authentication:**

```bash
export NEBU_RPC_AUTH="Api-Key YOUR_API_KEY"
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  --rpc-url https://rpc-pubnet.nodeswithobsrvr.co
```

**Filter and store USDC transfers (extract, filter, store: three programs and two pipes):**

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | usdc-filter \
  | json-file-sink --out usdc.jsonl
```

**List and install processors:**

```bash
nebu list
nebu install token-transfer
nebu install json-file-sink
```

## Installation

### For Users: `go install` (Recommended)

Install nebu without cloning the repository:

```bash
# Install nebu CLI
go install github.com/withObsrvr/nebu/cmd/nebu@latest

# Add Go bin to PATH (if not already done)
export PATH="$HOME/go/bin:$PATH"

# Verify installation
nebu --version
```

**How it works:**
- `nebu` CLI embeds the processor registry
- `nebu list` works immediately (no repo needed)
- `nebu install <processor>` automatically uses `go install` for processors

### For Developers: Clone and Build

For local development or contributing:

```bash
# Clone the repository
git clone https://github.com/withObsrvr/nebu
cd nebu

# Install nebu CLI
just install

# Or build locally without installing
just build-cli
./bin/nebu --version
```

**How it works:**
- Uses file system `registry.yaml` (can be edited)
- `nebu install <processor>` builds from local source
- Perfect for developing new processors

### PATH Setup

Both methods install binaries to `$GOPATH/bin` (typically `~/go/bin`). Add to PATH:

```bash
# Add to ~/.bashrc, ~/.zshrc, or ~/.profile
export PATH="$HOME/go/bin:$PATH"

# Reload configuration
source ~/.bashrc

# Verify
nebu --version
```

**Without PATH modification:**
```bash
# Use full paths
~/go/bin/nebu fetch 60200000 60200100 | ~/go/bin/token-transfer
```

### As a Go Library

```bash
go get github.com/withObsrvr/nebu
```

## Core Concepts

### Processors

Processors come in three types:

**Origin** - Consumes ledgers from Stellar, emits typed events
```go
type Origin interface {
    ProcessLedger(ctx context.Context, ledger xdr.LedgerCloseMeta)
}
```

**Transform** - Consumes events, emits transformed events

**Sink** - Consumes events, produces side effects (DB writes, etc.)
```go
type Sink interface {
    WriteEvent(ctx context.Context, event proto.Message)
}
```

### Sources

`pkg/source` defines the stable `LedgerSource` interface. Concrete implementations live in unstable subpackages such as `pkg/source/rpc` and `pkg/source/storage`:

```go
src, err := rpc.NewLedgerSource("https://archive-rpc.lightsail.network")
defer src.Close()

// Stream ledgers to a channel
ch := make(chan xdr.LedgerCloseMeta, 128)
src.Stream(ctx, 60200000, 60200100, ch)
```

### Runtime

The runtime wires everything together:

```go
rt := runtime.NewRuntime()
rt.RunOrigin(ctx, source, processor, startLedger, endLedger)
```

## Example Processors

Published processors live in the [nebu processor registry](https://github.com/withObsrvr/nebu-processor-registry/tree/main/processors). This repo retains two educational origins:

- [`transaction-stats`](./examples/processors/transaction-stats) — summarize transactions over a ledger range
- [`ledger-change-stats`](./examples/processors/ledger-change-stats) — summarize ledger-entry changes

**💡 Explore the streams:** See the [jq Cookbook](docs/JQ_COOKBOOK.md) for filtering and shaping NDJSON, the [stellar-xdr Cookbook](docs/STELLAR_XDR_COOKBOOK.md) for decoding raw ledger data, and the [DuckDB Cookbook](docs/DUCKDB_COOKBOOK.md) for SQL analysis.

### Basic Examples
- [`simple_origin`](./examples/simple_origin/) - Count and print ledger info

Run an example:
```bash
go run examples/simple_origin/main.go
```

**💡 Want to see Unix-style pipeline examples?** Check out [PIPELINE.md](docs/PIPELINE.md) for examples using `jq`, `tee`, filtering, and multi-sink fanouts.

See the [Processor Registry](#processor-registry) section to learn how processors are discovered and run.

## Architecture

```
┌───────────────────┐
│   Stellar RPC     │
└────────┬──────────┘
         │ LedgerCloseMeta (XDR)
         ▼
┌────────────────────┐
│      ORIGIN        │  (e.g., token-transfer)
│  (extracts events) │
└────────┬───────────┘
         │ typed events (JSON)
         ▼
┌────────────────────┐
│     TRANSFORM      │  (e.g., usdc-filter, dedup)
│  (filters/modify)  │
└────────┬───────────┘
         │ filtered events
         ▼
┌────────────────────┐
│       SINK         │  (e.g., json-file-sink, duckdb)
│  (stores/outputs)  │
└────────────────────┘

All processors communicate via Unix pipes (stdin/stdout)
```

## Development

```bash
# Run tests
just test

# Run all tests including integration
go test -v ./...

# Format code
just fmt

# Lint (requires golangci-lint)
just lint

# Run example
make run-example
```

To verify a built application against a live Stellar RPC server without starting
an unbounded stream, run the [bounded RPC end-to-end smoke
test](docs/SMOKE_TESTING.md). It fetches three recent ledgers and validates the
resulting schema-versioned JSONL.

## Project Structure

```
nebu/
├── pkg/
│   ├── source/     # RPC & ledger sources
│   ├── processor/  # Processor interfaces
│   ├── runtime/    # Pipeline execution
│   └── registry/   # Processor discovery
├── examples/
│   ├── processors/    # Educational processor implementations
│   │   ├── transaction-stats/
│   │   └── ledger-change-stats/
│   └── simple_origin/ # Basic usage example
├── cmd/
│   └── nebu/       # CLI tool
├── registry.yaml   # Processor registry
└── Makefile
```

## Designed for composition

### Compose with anything

Processors read stdin and write stdout. Put `jq`, DuckDB, `tee`, or your own program anywhere in the pipe. No daemon, no orchestrator, no pipeline file.

```bash
# Query events with SQL: DuckDB reads the stream from stdin
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  duckdb -c "SELECT COUNT(*) FROM read_json('/dev/stdin') WHERE transfer IS NOT NULL"

# Send one stream to several destinations: NATS, a JSONL file, a readable tail
token-transfer --start-ledger 60200000 \
  | tee >(nats-sink --subject "stellar.live" --jetstream) \
  | tee >(json-file-sink --out archive.jsonl) \
  | jq -r '"L\(.meta.ledgerSequence): \(.transfer.amount)"'
```

### Two sources, same processors

Stream recent ledgers from RPC (`--mode rpc`) or read history from a GCS or S3 archive (`--mode archive`). Archive mode skips RPC rate limits, and the events that come out are identical. `nebu fetch` also lets you capture a ledger range once and replay it through as many processors as you like:

```bash
nebu fetch 60200000 60200100 > ledgers.xdr
cat ledgers.xdr | token-transfer | jq 'select(.transfer)'
cat ledgers.xdr | contract-events | grep -i swap
```

### Build and share processors

`pkg/processor` and `pkg/source` are committed-stable and checked in CI against API snapshots. Ship your processor as its own binary and register any Git repo with a `description.yml`.

### Self-describing, for tools and agents

Every processor answers `--describe-json` with its flags, inputs, outputs, and schema IDs. A script or an agent can compose a pipeline without reading source.

### Also

- **Schema versioning.** Every event carries `_schema` and `_nebu_version`. A breaking change bumps the schema version, so a query that filters on `_schema` keeps meaning what it meant.
- **Resumable fetch.** Opt-in checkpoints resume bounded file backfills from the last durable ledger. See [docs/CHECKPOINTS.md](./docs/CHECKPOINTS.md).
- **Explicit status.** OSC 7501 reports interactive state to terminals. Automation consumes the separate, stable `nebu.status.v1` NDJSON stream. See [docs/STATUS_STREAM.md](./docs/STATUS_STREAM.md).

## Design Principles

nebu is optimized for **simplicity and speed** - get from idea to results in minutes, not hours.

1. **Unix Philosophy** - Processors are composable via stdin/stdout pipes; each does one thing well
2. **Minimal Core** - nebu provides the runtime; processors are separate and composable
3. **CLI-Focused** - No service management, no orchestration, no YAML files - just commands and pipes
4. **JSON Wire Format** - Processors communicate via newline-delimited JSON (easy to debug, works with `jq`, DuckDB, etc.)
5. **Registry-Based Discovery** - Processors are registered in `registry.yaml`, not bundled
6. **Community Extensible** - Anyone can build and share processors
7. **Fast Prototyping** - Two-minute setup, instant results, easy debugging

**Note on Protobuf:** Processors use protobuf structs _internally_ (from Stellar SDK) for type safety, but output JSON for CLI compatibility. Future flowctl integration would use native protobuf over gRPC.

### nebu and flowctl

nebu is for building and composing: explore ledgers, write processors, connect programs with pipes. [flowctl](https://github.com/withObsrvr/flowctl) is for running and supervising: it starts a pipeline's components, monitors them, and keeps them running. Start with nebu. Move a pipeline to flowctl when it needs to be operated.

| | nebu | flowctl |
|---|---|---|
| Job | Build and compose | Run and supervise |
| Best for | Prototyping, ad-hoc analysis, single-machine pipes | Pipelines that need to be operated and monitored |
| Topology | A shell pipe, with `tee` for fan-out | DAG pipelines with fan-out and fan-in |
| Processor languages | Go SDK, or any language that implements the processor contract | Go and JavaScript/TypeScript SDKs |
| Runs as | Processes you start | Components under a control plane |

See [docs/ARCHITECTURE_DECISIONS.md](./docs/ARCHITECTURE_DECISIONS.md) for the full rationale, [docs/STABILITY.md](./docs/STABILITY.md) for which package surfaces are committed stable for external processors, and [docs/REGISTRY_SPEC.md](./docs/REGISTRY_SPEC.md) for the formal `registry.yaml` v1 and `description.yml` v1 schemas.

## Schema Versioning

nebu includes schema version information in all JSON output to prevent silent breakage when formats change.

Every JSON event includes:
- `_schema`: Schema version identifier (e.g., `nebu.token_transfer.v1`)
- `_nebu_version`: The nebu CLI version that produced the event (e.g., `0.4.0`)

```json
{
  "_schema": "nebu.token_transfer.v1",
  "_nebu_version": "0.4.0",
  "meta": {
    "ledgerSequence": 60200000,
    "closedAtUnix": "1765158311",
    "txHash": "abc...",
    "transactionIndex": 1,
    "contractAddress": "CA..."
  },
  "transfer": {
    "from": "GA...",
    "to": "GB...",
    "assetCode": "USDC",
    "assetIssuer": "GA...",
    "amount": "1000000"
  }
}
```

### Why Schema Versioning?

When you pipe nebu output to DuckDB, jq, or other tools, those tools rely on the JSON schema. If nebu renames a field (e.g., `from` → `from_address`), your queries break. Schema versioning lets you:

- **Detect format changes**: Filter by `_schema` version in queries
- **Handle migrations**: Process old and new formats separately
- **Track provenance**: Know which nebu version produced your data

### Schema Version Policy

- **Breaking changes** (field renames, removals, type changes) → increment version (v1 → v2)
- **Non-breaking changes** (new fields, new event types) → keep version (stay at v1)

Each published processor documents its schema. For example:
- [Token Transfer Schema Documentation](https://github.com/withObsrvr/nebu-processor-registry/blob/main/processors/token-transfer/SCHEMA.md)

### Using Schema Versions

```bash
# Filter events by schema version in DuckDB
duckdb analytics.db -c "
  SELECT * FROM transfers
  WHERE _schema = 'nebu.token_transfer.v1'
"

# Check nebu version distribution
duckdb analytics.db -c "
  SELECT _nebu_version, COUNT(*) as count
  FROM transfers
  GROUP BY _nebu_version
"

# Filter with jq
cat events.jsonl | jq 'select(._schema == "nebu.token_transfer.v1")'
```

## Using the CLI

nebu provides a CLI for processor discovery, installation, and ledger fetching. **Processors run as standalone binaries** to keep nebu minimal.

### List available processors

```bash
# Show all processors in registry
nebu list

# Output:
# NAME              TYPE    LOCATION  DESCRIPTION
# token-transfer    origin  local     Stream token transfer events from Stellar...
```

### Install and run processors

Processors are **not embedded** in the nebu binary. Install them first:

```bash
# Install a processor
nebu install token-transfer

# This builds and installs the processor to $GOPATH/bin
# Output: Installed: /home/user/go/bin/token-transfer

# Run the processor directly (bounded range)
token-transfer --start-ledger 60200000 --end-ledger 60200100

# Stream continuously from ledger 60200000 (unbounded)
token-transfer --start-ledger 60200000

# Output is newline-delimited JSON
token-transfer --start-ledger 60200000 --end-ledger 60200001 | jq

# Use custom RPC endpoint and network
token-transfer \
  --start-ledger 60200000 \
  --end-ledger 60200100 \
  --rpc-url https://rpc-pubnet.nodeswithobsrvr.co \
  --network mainnet

# Use testnet
token-transfer \
  --start-ledger 100 \
  --end-ledger 200 \
  --network testnet
```

### Fetch ledgers (without processing)

Use `nebu fetch` to download raw ledger XDR that can be piped to processors. In v0.6.11 and later, RPC and archive fetches write the backend's XDR bytes directly without decoding and re-encoding each ledger; the wire format remains compatible with existing processors and saved `.xdr` files.

```bash
# Fetch bounded range
nebu fetch 60200000 60200100 --output ledgers.xdr

# Fetch unbounded (stream continuously from ledger 60200000)
nebu fetch 60200000 0 > ledgers.xdr

# Or pipe directly to a processor
nebu fetch 60200000 60200100 | token-transfer

# This separates ledger fetching from processing,
# allowing you to process the same data multiple times
nebu fetch 60200000 60200100 > ledgers.xdr
cat ledgers.xdr | token-transfer | jq 'select(.transfer != null)'
cat ledgers.xdr | token-transfer | duckdb -c "SELECT COUNT(*) FROM read_json('/dev/stdin') WHERE transfer IS NOT NULL"
```

### Resume a bounded fetch

Checkpoints are opt-in and independent of downstream processors. When an
interrupted fetch writes to a file, rerunning the same command appends from the
last durably completed ledger:

```bash
nebu fetch --mode archive \
  --checkpoint ledgers.checkpoint.json \
  --checkpoint-interval 100 \
  --output ledgers.xdr \
  62080000 62180000
```

The checkpoint and output paths must be different. Nebu synchronizes file
output before advancing the checkpoint; after a hard crash, at most the most
recent checkpoint interval may be replayed. See
[`docs/CHECKPOINTS.md`](./docs/CHECKPOINTS.md) for the complete durability and
resume contract.

### Program and orchestration status

Interactive status uses OSC 7501 on stderr and is enabled automatically only
when stderr is a supported terminal. Configure it with
`--program-status=auto|always|never` or `NEBU_PROGRAM_STATUS`.

Automation should use the separate, stable NDJSON status stream:

```bash
nebu --status-file run.status.ndjson fetch \
  --output ledgers.xdr \
  62080000 62080100

token-transfer --status-file processor.status.ndjson < ledgers.xdr > transfers.jsonl
```

Data remains on stdout, diagnostics and OSC reports remain on stderr, and
`nebu.status.v1` records go only to the configured status file. See
[`docs/STATUS_STREAM.md`](./docs/STATUS_STREAM.md) and
[`docs/PROCESSOR_CONTRACT.md`](./docs/PROCESSOR_CONTRACT.md).

### Asking for recent ledgers

Every example here names an explicit ledger range, which means knowing a
sequence number before you can run anything. `--last N` asks the source
instead:

```bash
# The most recent 100 ledgers, whatever they are right now
nebu fetch --last 100 | token-transfer

# Works on an origin processor directly
token-transfer --last 100

# Recent history, then keep streaming
nebu fetch --last 100 --follow | token-transfer
```

The resolved range goes to stderr, so a script or a UI can see what "the last
100" actually meant:

```
Resolved --last 100 to ledgers 65457987-65458086 (source reports 65458023-65458086)
```

Two things worth knowing:

- **It means something different per source.** On RPC it counts back from the
  network tip; in archive mode it counts back from the newest *exported*
  ledger, which lags the network. Same flag, different hundred — which is why
  the resolved range is always printed.
- **It never returns fewer ledgers than you asked for.** The full range is
  requested, so a source that cannot serve it fails the run rather than
  handing back a short dataset that looks complete. Asking for more ledgers
  than the chain has is an error, not a clamp.

`--last` is mutually exclusive with an explicit range, with `--start-ledger`,
and with `--checkpoint`: a checkpoint resumes a fixed range, and `--last`
resolves a different one every time the chain advances. Resolve the range once
with `--last`, then re-run it explicitly with `--checkpoint` to make it
resumable.

### Dataset completeness

A processor reports a per-ledger problem through its reporter and keeps going —
one malformed field should not kill a run spanning millions of ledgers. That
settles who *reports* a problem. It does not settle whether the output is a
whole dataset, and only the operator knows which answer they need: three bad
ledgers in ten million is noise for an exploratory query and disqualifying for
a reconciliation dataset.

`--on-ledger-error` makes that choice explicit on every origin processor:

```bash
# Default. Continue past unprocessable ledgers and report coverage at the end.
token-transfer --on-ledger-error best-effort --start-ledger 65430000 --end-ledger 65440000

# Stop at the first ledger that cannot be processed completely, and exit 8.
token-transfer --on-ledger-error strict --start-ledger 65430000 --end-ledger 65440000
```

Either mode reports incomplete coverage on stderr, naming how many ledgers
were affected and the first one, so a run with holes never looks like a clean
one:

```
[nebu] incomplete coverage: 10000 ledgers, 2 incomplete (first: 65431847), 3 warnings
```

Exit code **8** means "ran, but the output is incomplete". It is deliberately
distinct from **4**, "source unavailable": 4 is worth retrying, 8 will fail the
same way, and a consumer that cannot tell them apart either retries forever or
quietly accepts a dataset with gaps. Set `NEBU_ON_LEDGER_ERROR` to apply a
policy without touching each command.

### Archive Mode (GCS/S3)

For historical data and data lakehouse building, use archive mode to fetch ledgers directly from cloud storage:

```bash
# Default: public AWS Stellar archive (pubnet, no AWS account required)
nebu fetch --mode archive \
  --datastore-type S3 \
  --bucket-path "aws-public-blockchain/v1.1/stellar/ledgers/pubnet" \
  --region us-east-2 \
  62080000 62081000 > ledgers.xdr

# Private S3 bucket (uses standard AWS credential chain)
nebu fetch --mode archive \
  --datastore-type S3 \
  --bucket-path "my-org-archive/stellar/ledgers/pubnet" \
  --region us-west-2 \
  60200000 60300000 > ledgers.xdr

# GCS bucket (uses Application Default Credentials)
nebu fetch --mode archive \
  --datastore-type GCS \
  --bucket-path "my-gcs-archive/landing/ledgers/pubnet" \
  60200000 60300000 > ledgers.xdr

# Use environment variables for configuration
export NEBU_MODE=archive
export NEBU_DATASTORE_TYPE=S3
export NEBU_BUCKET_PATH="aws-public-blockchain/v1.1/stellar/ledgers/pubnet"
export NEBU_REGION=us-east-2
export NEBU_BUFFER_SIZE=200
export NEBU_NUM_WORKERS=20

# Fetch and compress for data lake
nebu fetch 62000000 62100000 | gzip > historical.xdr.gz

# Pipe to processors (same as RPC mode)
nebu fetch 62080000 62080100 | token-transfer | jq -c 'select(.transfer)'
```

**Archive Mode Benefits:**
- **Full history access**: Read any ledger from Stellar's complete history
- **High performance**: 100-500 ledgers/sec vs 10-20 for RPC (configurable workers and buffering)
- **Cost effective**: Direct bucket access without RPC overhead or rate limits
- **Lakehouse ready**: Perfect for building Bronze layer data lakes

**Archive Configuration Options:**
- `--mode`: `rpc` (default) or `archive`
- `--datastore-type`: `GCS` or `S3`
- `--bucket-path`: Path to bucket containing ledger files
- `--region`: S3 region (required for S3, ignored for GCS)
- `--buffer-size`: Number of ledgers to cache (default: 100)
- `--num-workers`: Parallel fetch workers (default: 10)

**Archive Environment Variables:**
- `NEBU_MODE`
- `NEBU_DATASTORE_TYPE`
- `NEBU_BUCKET_PATH`
- `NEBU_REGION`
- `NEBU_BUFFER_SIZE`
- `NEBU_NUM_WORKERS`

### Configuration & Environment Variables

Configure processors and `nebu fetch` via flags or environment variables:

```bash
# Set defaults via environment (applies to both nebu fetch and processors)
export NEBU_RPC_URL="https://rpc-pubnet.nodeswithobsrvr.co"
export NEBU_NETWORK="mainnet"

# Run processor without specifying flags (uses environment)
token-transfer --start-ledger 60200000 --end-ledger 60200100

# Or use with nebu fetch
nebu fetch 60200000 60200100 | token-transfer
```

**Available environment variables:**
- `NEBU_RPC_URL` - Stellar RPC endpoint (default: `https://archive-rpc.lightsail.network`)
- `NEBU_NETWORK` - Network: `mainnet`, `testnet`, or full passphrase (default: mainnet)
- `NEBU_RPC_AUTH` - RPC authorization header value (e.g., `Api-Key YOUR_KEY`)
- `NEBU_REGISTRY_TOKEN` - GitHub token used to list and install community processors. Falls back to `GITHUB_TOKEN`, then `GH_TOKEN`. Without one, GitHub caps the API at 60 requests per hour per IP; past that `nebu list` prints a warning and shows only the built-in processors, so set this in CI or behind shared NAT.

**RPC Authorization:**

Many premium RPC endpoints require authorization headers. Processors and `nebu fetch` support this via environment variables:

```bash
# Using environment variable (recommended for secrets)
export NEBU_RPC_AUTH="Api-Key YOUR_API_KEY_HERE"

# Works with processors
token-transfer \
  --rpc-url https://rpc-pubnet.nodeswithobsrvr.co \
  --start-ledger 60200000 --end-ledger 60200100

# Works with nebu fetch
nebu fetch 60200000 60200100 \
  --rpc-url https://rpc-pubnet.nodeswithobsrvr.co \
  --output ledgers.xdr

# Or pipe fetch to processor
nebu fetch 60200000 60200100 \
  --rpc-url https://rpc-pubnet.nodeswithobsrvr.co | token-transfer
```

**Quiet mode:**

Suppress informational output for scripting:

```bash
# With processors
token-transfer --quiet --start-ledger 60200000 --end-ledger 60200100 | jq

# With nebu fetch
nebu fetch --quiet 60200000 60200100 | token-transfer --quiet | jq
```

**Terminal program status:**

`nebu` reports `working`, `done`, and `error` states using the Program Status
Protocol (OSC 7501). Status reports go to the diagnostic stream (`stderr`), so
ledger output on `stdout` remains safe to pipe or redirect.

The default `--program-status=auto` emits reports only when `stderr` is a
terminal. Use `--program-status=always` when a compatible terminal or
multiplexer is behind an intermediate pipe, or `--program-status=never` to
disable reports. `NEBU_PROGRAM_STATUS` sets the same default. `--quiet`
suppresses automatic reports; an explicit `--program-status=always` overrides
quiet mode.

For headless orchestration, `--status-file PATH` (or `NEBU_STATUS_FILE`) writes
the stable `nebu.status.v1` NDJSON lifecycle and progress stream separately
from stdout and stderr. This works for `nebu` commands and processor binaries;
see [Machine-readable status](docs/STATUS_STREAM.md).

### Build a Pipeline

Stream events from origin processors into sink processors using Unix pipes:

```bash
# Install processors
nebu install token-transfer
nebu install json-file-sink

# Stream token transfers into a JSON file
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  json-file-sink --out events.jsonl

# Or build the registry processor manually
go install github.com/withObsrvr/nebu-processor-registry/processors/json-file-sink/cmd/json-file-sink@latest
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  json-file-sink --out events.jsonl

# Query the events
cat events.jsonl | jq 'select(.transfer != null) | {from: .transfer.from, to: .transfer.to, amount: .transfer.amount}'
```

For jq, raw XDR, and DuckDB recipes, see the [jq Cookbook](docs/JQ_COOKBOOK.md), [stellar-xdr Cookbook](docs/STELLAR_XDR_COOKBOOK.md), and [DuckDB Cookbook](docs/DUCKDB_COOKBOOK.md).

## DuckDB Integration

DuckDB excels at analyzing nebu event streams via Unix pipes - often **replacing hundreds of lines of custom processor code with a single SQL query**.

**Quick example:**
```bash
# Stream events directly into DuckDB for analysis
token-transfer --start-ledger 60200000 --end-ledger 60200100 | \
  duckdb -c "
    SELECT
      json_extract_string(transfer, '$.assetCode') as asset,
      json_extract_string(transfer, '$.assetIssuer') as issuer,
      COUNT(*) as transfers,
      SUM(json_extract_string(transfer, '$.amount')::HUGEINT) as volume
    FROM read_json('/dev/stdin')
    WHERE transfer IS NOT NULL
    GROUP BY asset, issuer
    ORDER BY volume DESC
  "
```

**Why use DuckDB instead of custom processors?**
- Iterate in seconds (modify query vs recompile Go)
- Built-in aggregations, window functions, joins, exports
- Save reusable queries to `examples/queries/*.sql`
- Zero maintenance - no code to maintain

**See the [DuckDB Cookbook](docs/DUCKDB_COOKBOOK.md) for:**
- Extracting nested JSON from contract events
- Time-series analysis with window functions
- Multi-table analytics
- Export to CSV/Parquet/JSON
- Incremental updates
- Real-world query examples

## Processor Registry

Published processors are discovered from the external [nebu processor registry](https://github.com/withObsrvr/nebu-processor-registry). `registry.yaml` contains only processors implemented in this repository.

### Registry Format

See [REGISTRY_SPEC.md](./docs/REGISTRY_SPEC.md) and the registry's [`description.yml` files](https://github.com/withObsrvr/nebu-processor-registry/tree/main/processors).

### Adding Your Own Processor

1. **Create your processor** following the interfaces in `pkg/processor/`.
2. **Publish it through the external registry** using a `description.yml`.
3. **Install and run it**:
   ```bash
   nebu install my-processor
   my-processor --start-ledger 60200000 --end-ledger 60200100
   ```

### Community Processor Registry

Browse published and community-contributed processors at the [nebu Processor Registry](https://github.com/withObsrvr/nebu-processor-registry).

The external registry is a directory of standalone processors:
- processors are discovered automatically
- `nebu list` shows both in-repo educational and external processors
- `nebu install <name>` works as long as the processor's Go module or prebuilt release installs cleanly
- processors are maintained in the registry or by their authors, not in the nebu core repository

**Fastest way to use community processors:**
```bash
# Install nebu CLI
go install github.com/withObsrvr/nebu/cmd/nebu@latest
export PATH="$HOME/go/bin:$PATH"

# Browse everything available
nebu list

# Install a community processor
nebu install account-filter

# Use it in a pipeline
token-transfer --start-ledger 60200000 --end-ledger 60200001 | \
  account-filter --account GABC... | jq
```

**If you want to browse or build directly from the registry repo:**
```bash
# Clone the registry metadata + processor source repo
git clone https://github.com/withObsrvr/nebu-processor-registry
cd nebu-processor-registry

# Build a processor from the cloned repo
cd processors/account-filter
go install ./cmd/account-filter

# Then use the installed binary
account-filter --help
```

**Important:** cloning the registry repo alone does not install the `nebu` CLI. End users who just want data should usually install `nebu` first, then use `nebu list` / `nebu install`.

**Contributing your processor:**

See the [Contributing Guide](https://github.com/withObsrvr/nebu-processor-registry/blob/main/CONTRIBUTING.md) for submission guidelines.

## Roadmap

**Cycle 1** - Core Runtime ✅
- RPC source
- Processor interfaces
- Basic runtime
- Examples

**Cycle 2** - Token Transfer Processor ✅
- Wrap Stellar's token_transfer.EventsProcessor
- HTTP/JSON streaming service
- Integration tests

**Cycle 3** - CLI and Processor Infrastructure ✅
- `nebu install` command for building processors
- `nebu fetch` command for ledger XDR streaming
- `nebu list` for processor discovery
- Standalone processor binaries (not embedded in nebu)
- Registry-based processor management
- Schema versioning
- RPC authentication support
- Community processor registry

**Current Focus**
- Additional origin processors (Soroban events, AMM, DEX)
- More transform processor examples
- External processor support (install from git repos)
- Performance optimizations

## Contributing

nebu is under active development. Contributions welcome!

### Core nebu contributions
- Source improvements (RPC, ledger handling)
- Runtime enhancements
- CLI features
- Documentation and examples

### Processor contributions

**Building processors?** Submit them to the [Community Processor Registry](https://github.com/withObsrvr/nebu-processor-registry)!

We especially need:
- **Origin processors**: Soroban events, AMM operations, DEX trades, etc.
- **Transform processors**: Filtering, aggregation, enrichment
- **Sink processors**: Postgres, Kafka, TimescaleDB, ClickHouse, etc.

See the [Processor Contribution Guide](https://github.com/withObsrvr/nebu-processor-registry/blob/main/CONTRIBUTING.md) for details.

## License

[Apache License 2.0](LICENSE)

## About OBSRVR

nebu is built by [OBSRVR](https://withobsrvr.com) as part of the Stellar ecosystem infrastructure.

---

**nebu** - /ˈnɛ.buː/ - *noun* - The vessel that carries you between worlds
