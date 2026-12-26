# Stellar CLI v30.1.0 fixtures

The official Linux x86-64 release asset SHA-256 is
`3b63e324c205273d06bced9a629b8b797b39bd160c75badfc261cebf0fcba67b`.
The executable SHA-256 is
`80ee0fe5a35231b96c0399917bca8b63f4cc0276f2e10b8adabbb7c06ac49afe`.
See [version.txt](version.txt) for the displayed version and commits.
Capture commands ran with an isolated config, credential-free environment
and dotenv parent resolution disabled.

- The `ledger-*.json.gz` captures contain exact Stellar CLI stdout
  compressed for storage. The fixture RPC served original LCM slices
  from the three-ledger G1 public archive fixture. `archive.xdr.gz`
  contains the original uncompressed data after decompression and is the
  independent byte oracle. `captures.json` and `rpc-requests.json` record
  the commands, parameters, exit statuses and digests.
- The empty capture contains an empty array and the CLI exited zero. The
  RPC error capture has empty stdout, nonempty stderr and CLI exit 1.
- The event captures use synthetic loopback RPC input. `events-varied.stdout`
  includes two distinct source IDs with the same wide unsigned ScVal and a
  failed contract event with a signed 128-bit ScVal. The source RPC cursor
  and paging tokens were not present in the CLI output.
- `testnet-cli.json.gz` is exact pinned CLI stdout from the bounded traced
  live request. `testnet-rpc.xdr.gz` contains the unchanged LCM bytes
  independently base64-decoded from the RPC response supplied to the CLI.
  `testnet-rpc-request.json` is the actual JSON-RPC request body. See the
  [verification report](../../../docs/NEBU_AN_G2_VERIFICATION.md) for
  the separate direct RPC comparison and Testnet epoch anchor.
- `event-cli.stdout` and `event-rpc-response.json` are the live Testnet
  contract event capture. The saved `event-cli-request.json` and
  `event-rpc-request.json` show the enforced two-ledger, eight-event bound.
