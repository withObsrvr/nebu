#!/usr/bin/env python3
"""Generate Nebu's offline capability snapshot from versioned declarations."""
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def digest(value):
    canonical = json.dumps(value, separators=(",", ":"), sort_keys=True, ensure_ascii=False)
    for char, escape in [("<", "\\u003c"), (">", "\\u003e"), ("&", "\\u0026"),
                         ("\u2028", "\\u2028"), ("\u2029", "\\u2029")]:
        canonical = canonical.replace(char, escape)
    return "sha256:" + hashlib.sha256(canonical.encode()).hexdigest()


def object_schema(properties, required):
    return {
        "$schema": "https://json-schema.org/draft/2020-12/schema",
        "type": "object",
        "required": required,
        "properties": properties,
    }


def port(name, schema, transport, framing, definition=None):
    result = {
        "port": name, "schema": schema, "transport": transport, "framing": framing,
        "cardinality": "stream", "schema_digest": digest(definition) if definition else None,
    }
    if definition:
        result["schema_definition"] = definition
    return result


def flag(name, description, value_type="string", required=True):
    return {"name": "--" + name, "value_type": value_type,
            "required": required, "description": description}


def adapter(name, description, capability, source, output, extra_flags, effects):
    return {
        "manifest_version": 2, "id": "nebu." + name, "name": name, "release": "0.1.0",
        "kind": "adapter", "description": description, "owner": "withObsrvr",
        "capabilities": [capability], "inputs": [source], "outputs": [output],
        "flags": [
            {**flag("input-format", "Versioned input contract"), "enum": [source["schema"]]},
            {**flag("network", "Supplied network identity"),
             "enum": ["mainnet", "testnet", "futurenet"]},
            flag("chain-epoch", "Supplied chain epoch"),
            flag("max-record-bytes", "Size limit for records", "int", False),
        ] + extra_flags,
        "execution": {
            "modes": ["stdin"], "determinism": "deterministic",
            "determinism_conditions": ["identical input and flags"], "ordering": "input",
            "state": "stateless", "may_emit_zero": True,
            "max_record_bytes": 16777216 if name == "stellar-ledger-adapter" else 1048576,
            "cancellation": "signal", "retry": "restart from captured input",
        },
        "effects": effects,
        "requirements": {
            "protocol": "Stellar CLI 30.1.0 capture", "sdk": "go-stellar-sdk v0.9.0",
            "runtime": "standalone", "identity": ["network", "chain_epoch"],
        },
        "limitations": ["Only the documented input format is supported", "Epoch is caller-provided"],
        "conformance_refs": ["internal/stellarinterop/testdata"],
    }


def main():
    fixtures = ROOT / "examples/processors/ledger-change-stats/testdata"
    manifests = [json.loads((fixtures / file).read_text()) for file in (
        "describe-v2.json", "filter-describe-v2.json", "file-describe-v2.json"
    )]
    text = {"type": "string"}
    seq = {"type": "integer", "minimum": 1, "maximum": 4294967295}
    ledger_schema = object_schema({"ledgers": {"type": "array", "items": object_schema(
        {"sequence": seq, "hash": text, "ledgerCloseTime": text,
         "headerXdr": text, "metadataXdr": text},
        ["sequence", "hash", "ledgerCloseTime", "headerXdr", "metadataXdr"],
    )}}, ["ledgers"])
    event_schema = object_schema({
        "type": {"type": ["string", "null"]}, "id": {"type": ["string", "null"]},
        "ledger": {"type": ["integer", "null"], "minimum": 1, "maximum": 4294967295}, "topic": {"type": ["array", "null"],
        "items": text}, "value": {"type": ["string", "null"]},
    }, [])
    event_id = "nebu.rpc_contract_event.v1"
    event_format = "stellar-cli-events-json-v1"
    normalized = object_schema({
        "_schema": {"const": event_id},
        "source_format": {"const": event_format},
        "identity": object_schema({
            "network": {"enum": ["mainnet", "testnet", "futurenet"]}, "network_id": text,
            "chain_epoch": text, "epoch_basis": {"const": "provided"},
        }, ["network", "network_id", "chain_epoch", "epoch_basis"]),
        "value_encoding": {"enum": ["base64_scval_xdr", "absent"]},
        "coverage": {"const": "unknown"},
        "event": event_schema,
    }, ["_schema", "identity", "source_format", "value_encoding", "coverage", "event"])
    ndjson = "json.object-per-line.v1"
    manifests += [
        adapter("stellar-ledger-adapter", "Validate Stellar CLI ledgers and forward exact raw ledger XDR",
                "stellar.ledger.capture", port("stdin", "stellar-cli-ledger-json-v1",
                "json", "json.ledger-array.v1", ledger_schema),
                port("stdout", "stellar.ledger_close_meta.v1", "binary_xdr",
                     "stellar.lcm.concatenated-xdr.v1"),
                [flag("expect-start", "First expected ledger", "uint32"),
                 flag("expect-end", "Last expected ledger", "uint32"),
                 flag("max-input-bytes", "Size limit for the JSON capture", "int", False),
                 flag("evidence-file", "Create a receipt at an unused path", required=False)],
                [{"kind": "local_write", "when": "explicit flag", "destination_flag": "--evidence-file"}]),
        adapter("stellar-event-adapter", "Preserve source-scoped RPC event evidence",
                "stellar.rpc.event", port("stdin", event_format, "ndjson", ndjson, event_schema),
                port("stdout", event_id, "ndjson", ndjson, normalized), [], []),
    ]
    output = {
        "snapshot_version": 1, "release": "nebu-an-g2.1", "publisher": "withObsrvr",
        "generated_at": "2026-12-26T00:00:00Z",
        "entries": [{"manifest_digest": digest(m), "trust": "unverified", "revoked": False,
                     "manifest": m} for m in sorted(manifests, key=lambda item: item["id"])],
    }
    (ROOT / "internal/capabilityindex/snapshot.json").write_text(
        json.dumps(output, ensure_ascii=False, indent=2) + "\n"
    )


if __name__ == "__main__":
    main()
