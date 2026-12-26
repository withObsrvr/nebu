BEGIN;
CREATE TABLE contract_events (
    network_id VARCHAR NOT NULL, chain_epoch VARCHAR NOT NULL, ledger UINTEGER NOT NULL,
    tx_hash VARCHAR NOT NULL, contract_id VARCHAR NOT NULL, source_event_id VARCHAR PRIMARY KEY,
    event_type VARCHAR NOT NULL, reference VARCHAR NOT NULL, principal_atomic HUGEINT NOT NULL,
    fee_atomic HUGEINT NOT NULL, applied BOOLEAN NOT NULL, source_capture_sha256 VARCHAR NOT NULL,
    topic_xdr VARCHAR[] NOT NULL, value_xdr VARCHAR NOT NULL, evidence JSON NOT NULL
);
INSERT INTO contract_events BY NAME
SELECT * FROM read_json('events.ndjson', format='newline_delimited', columns={
    network_id: 'VARCHAR', chain_epoch: 'VARCHAR', ledger: 'UINTEGER',
    tx_hash: 'VARCHAR', contract_id: 'VARCHAR', source_event_id: 'VARCHAR', event_type: 'VARCHAR',
    reference: 'VARCHAR', principal_atomic: 'HUGEINT', fee_atomic: 'HUGEINT', applied: 'BOOLEAN',
    source_capture_sha256: 'VARCHAR', topic_xdr: 'VARCHAR[]', value_xdr: 'VARCHAR', evidence: 'JSON'
});
CREATE TABLE rpc_events (
    source_event_id VARCHAR PRIMARY KEY, ledger UINTEGER NOT NULL, tx_hash VARCHAR NOT NULL,
    contract_id VARCHAR NOT NULL, coverage VARCHAR NOT NULL CHECK (coverage = 'unknown'),
    topic_xdr VARCHAR[] NOT NULL, value_xdr VARCHAR NOT NULL, evidence JSON NOT NULL
);
INSERT INTO rpc_events BY NAME
SELECT * FROM read_json('rpc-index.ndjson', format='newline_delimited', columns={
    source_event_id: 'VARCHAR', ledger: 'UINTEGER', tx_hash: 'VARCHAR', contract_id: 'VARCHAR',
    coverage: 'VARCHAR', topic_xdr: 'VARCHAR[]', value_xdr: 'VARCHAR', evidence: 'JSON'
});
COPY (SELECT * FROM contract_events ORDER BY ledger,tx_hash,source_event_id) TO 'events.parquet' (FORMAT PARQUET);
COPY (
    SELECT reference, count(*) AS payments, sum(principal_atomic)::VARCHAR AS principal_atomic,
           sum(fee_atomic)::VARCHAR AS fee_atomic
    FROM contract_events WHERE applied GROUP BY reference ORDER BY reference
) TO 'query-results.json' (FORMAT JSON, ARRAY true);
COMMIT;
