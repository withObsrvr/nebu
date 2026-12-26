BEGIN;
CREATE TABLE scope AS SELECT * FROM read_json('scope.json', columns={
    treasury: 'VARCHAR', issuer: 'VARCHAR', asset_code: 'VARCHAR'
});
CREATE TABLE raw_transfers AS SELECT * FROM read_json('transfers.ndjson',
    format='newline_delimited', columns={
        _schema: 'VARCHAR', network: 'VARCHAR',
        transfer: 'STRUCT("from" VARCHAR, "to" VARCHAR, assetCode VARCHAR, assetIssuer VARCHAR, assetType VARCHAR, amount VARCHAR)',
        meta: 'STRUCT(txHash VARCHAR, eventId VARCHAR, operationIndex UINTEGER, inSuccessfulTx BOOLEAN, ledgerSequence UINTEGER)'
    });
CREATE TABLE expected AS SELECT reference, recipient, amount_atomic::HUGEINT AS amount, transaction_hash
FROM read_csv('expected-payments.csv', header=true,
    columns={reference: 'VARCHAR', recipient: 'VARCHAR', amount_atomic: 'VARCHAR', transaction_hash: 'VARCHAR'})
WHERE CASE WHEN regexp_full_match(amount_atomic, '[1-9][0-9]*') THEN true
           ELSE error('expected atomic amount must be a positive integer string') END;
CREATE UNIQUE INDEX expected_reference_idx ON expected(reference);
CREATE UNIQUE INDEX expected_transaction_idx ON expected(transaction_hash);

CREATE TEMP TABLE treasury_scope AS
SELECT transfer, meta FROM raw_transfers, scope
WHERE transfer."from" = treasury AND transfer.assetType = 'issued'
  AND transfer.assetCode = asset_code AND transfer.assetIssuer = issuer;
SELECT CASE WHEN count(*) > 0 THEN error('scoped movement is ambiguous or lacks applied amount evidence') ELSE true END
FROM treasury_scope
WHERE NOT coalesce(meta.inSuccessfulTx IS TRUE AND regexp_full_match(meta.txHash, '[0-9a-f]{64}')
                   AND meta.eventId IS NOT NULL AND regexp_full_match(transfer.amount, '[1-9][0-9]*'), false);
CREATE TABLE observed AS
SELECT transfer."to" AS recipient, transfer.amount::HUGEINT AS amount,
       meta.txHash AS transaction_hash, meta.eventId AS event_id,
       meta.operationIndex AS operation_index, meta.ledgerSequence AS ledger
FROM treasury_scope;
SELECT CASE WHEN count(*) > 0 THEN error('duplicate scoped event identity') ELSE true END
FROM (SELECT event_id FROM observed GROUP BY event_id HAVING count(*) > 1);
CREATE UNIQUE INDEX observed_event_idx ON observed(event_id);
SELECT CASE WHEN count(*) > 0 THEN error('multiple scoped occurrences for a payment transaction') ELSE true END
FROM (SELECT transaction_hash FROM observed GROUP BY transaction_hash HAVING count(*) > 1);

CREATE TABLE reconciliation AS
SELECT e.reference, coalesce(e.recipient,o.recipient) AS recipient,
       e.amount AS expected, o.amount AS observed,
       coalesce(o.amount, 0) - coalesce(e.amount, 0) AS delta,
       CASE
         WHEN e.reference IS NULL THEN 'unexpected'
         WHEN o.transaction_hash IS NULL THEN 'missing'
         WHEN e.recipient <> o.recipient THEN 'recipient_mismatch'
         WHEN e.amount <> o.amount THEN 'amount_mismatch'
         ELSE 'matched'
       END AS status,
       coalesce(e.transaction_hash, o.transaction_hash) AS transaction_hash, o.event_id,
       o.operation_index, o.ledger
FROM expected e FULL OUTER JOIN observed o USING (transaction_hash);
CREATE VIEW exact_results AS
SELECT reference, recipient, expected::VARCHAR AS expected_atomic, observed::VARCHAR AS observed_atomic,
       delta::VARCHAR AS delta_atomic, status, transaction_hash, event_id, operation_index, ledger
FROM reconciliation;
COPY (SELECT * FROM exact_results ORDER BY reference NULLS LAST, transaction_hash, event_id)
TO 'reconciliation.csv' (HEADER, FORMAT CSV);
COPY (SELECT * FROM exact_results ORDER BY reference NULLS LAST, transaction_hash, event_id)
TO 'reconciliation.json' (FORMAT JSON, ARRAY true);
COPY (
    SELECT status,count(*) AS count,sum(coalesce(expected, 0))::VARCHAR AS expected_atomic,
           sum(coalesce(observed, 0))::VARCHAR AS observed_atomic,sum(delta)::VARCHAR AS delta_atomic
    FROM reconciliation GROUP BY status ORDER BY status
) TO 'totals.json' (FORMAT JSON, ARRAY true);
COMMIT;
