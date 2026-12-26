# Stellar raw ledger transport

`stellar.lcm.concatenated-xdr.v1` names the byte stream that `nebu fetch`
already writes and Stellar ledger origins already accept on stdin or from a
file. The logical record is `stellar.ledger_close_meta.v1`, transported as
`binary_xdr`. This name does not introduce a new encoder or wire format.

## Framing and scope

- The stream is the concatenation of zero or more individually encoded
  Stellar XDR `LedgerCloseMeta` values, in source order. Each value begins
  with its XDR union discriminant. There is no length prefix, record marker,
  separator, stream header, outer count, checksum, gzip wrapper, or trailer.
- A reader consumes precisely one complete XDR value and resumes at the next
  byte. EOF at a record boundary ends the stream. EOF during that value is a
  truncated record and fails the run. The decoder's supported union arms and
  bounds depend on the pinned Stellar SDK. An unknown arm or invalid XDR is
  a decode error. A prefix may already have reached a downstream process.
- Origin output and diagnostics travel on different file descriptors. When
  writing a raw stream to a file, keep stderr separate. Use shell `pipefail`
  to distinguish a valid prefix from whole-pipeline success.
- Sequence and other metadata inside a record do not prove network identity,
  reset epoch, authenticity or requested coverage. The transport carries no
  out-of-band provenance or receipt. The documented identity, range and
  evidence contracts apply independently.
- G1's opted-in origin accepts `--max-record-bytes` for XDR stdin or file
  input. This is a per-record decoder byte allowance, including XDR padding.
  Zero retains the legacy decoder. The option is refused in direct RPC
  mode. It is a byte budget and not a process-wide memory guarantee.
- RPC event JSON, base64 strings, bare ledger headers, Flow protobuf
  envelopes and Stellar record-marked XDR cannot be used directly as this
  transport. Any conversion must have a separately verified contract and
  preserve original LCM bytes when claiming raw parity.

The existing producer byte-parity test, shared decoder boundary tests and
reference pipeline checks exercise this contract. External Stellar CLI
captures and independent archive/RPC parity are a separate G2 release gate.
