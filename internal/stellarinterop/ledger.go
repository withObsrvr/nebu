// Package stellarinterop adapts explicitly versioned Stellar CLI captures.
package stellarinterop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/stellar/go-stellar-sdk/network"
	"github.com/stellar/go-stellar-sdk/xdr"
	xdr3 "github.com/stellar/go-xdr/xdr3"
)

const (
	LedgerInput        = "stellar-cli-ledger-json-v1"
	LedgerFraming      = "stellar.lcm.concatenated-xdr.v1"
	DefaultRecordBytes = 16 << 20
	DefaultInputBytes  = 64 << 20
)

type Identity struct {
	Network    string `json:"network"`
	NetworkID  string `json:"network_id"`
	Epoch      string `json:"chain_epoch"`
	EpochBasis string `json:"epoch_basis"`
}

func Scope(networkName, epoch string) (Identity, string, error) {
	passphrase := map[string]string{
		"mainnet":   network.PublicNetworkPassphrase,
		"testnet":   network.TestNetworkPassphrase,
		"futurenet": "Test SDF Future Network ; October 2022",
	}[networkName]
	if passphrase == "" || strings.TrimSpace(epoch) == "" {
		return Identity{}, "", fmt.Errorf("explicit network (mainnet, testnet or futurenet) and chain epoch are required")
	}
	id := network.ID(passphrase)
	return Identity{networkName, hex.EncodeToString(id[:]), epoch, "provided"}, passphrase, nil
}

type LedgerOptions struct {
	Network, Epoch                string
	Start, End                    uint32
	MaxRecordBytes, MaxInputBytes int
}

type LedgerReceipt struct {
	Identity
	Framing               string  `json:"framing"`
	ExpectedStart         uint32  `json:"expected_start"`
	ExpectedEnd           uint32  `json:"expected_end"`
	First                 uint32  `json:"first,omitempty"`
	Last                  uint32  `json:"last,omitempty"`
	Records               uint64  `json:"records"`
	NetworkCheckedLedgers uint64  `json:"network_checked_ledgers"`
	SourceCursor          *string `json:"source_cursor,omitempty"`
	SourceOldest          *uint32 `json:"source_oldest,omitempty"`
	SourceLatest          *uint32 `json:"source_latest,omitempty"`
	RawSHA256             string  `json:"raw_sha256"`
	Bytes                 int64   `json:"bytes_written"`
	Status                string  `json:"status"`
}

type ledgerRecord struct {
	Sequence  uint32 `json:"sequence"`
	Hash      string `json:"hash"`
	CloseTime string `json:"ledgerCloseTime"`
	Header    string `json:"headerXdr"`
	Metadata  string `json:"metadataXdr"`
}

// AdaptLedgers validates each record before forwarding its original bytes.
// A later error may leave a prefix on out. Completion certifies only the
// supplied inclusive range inside this capture and the validations performed.
func AdaptLedgers(ctx context.Context, in io.Reader, out io.Writer, opts LedgerOptions) (receipt LedgerReceipt, err error) {
	identity, passphrase, err := Scope(opts.Network, opts.Epoch)
	receipt = LedgerReceipt{Identity: identity, Framing: LedgerFraming, ExpectedStart: opts.Start, ExpectedEnd: opts.End, Status: "partial"}
	digest := sha256.New()
	defer func() {
		receipt.RawSHA256 = hex.EncodeToString(digest.Sum(nil))
		if err == nil {
			receipt.Status = "complete"
		}
	}()
	if err != nil {
		return receipt, err
	}
	if opts.Start == 0 || opts.Start > opts.End || opts.MaxRecordBytes < 1 || opts.MaxRecordBytes > DefaultRecordBytes ||
		opts.MaxInputBytes < 1 || opts.MaxInputBytes > DefaultInputBytes {
		return receipt, fmt.Errorf("invalid inclusive range or byte limits")
	}

	budget := &io.LimitedReader{R: cancelReader{ctx, in}, N: int64(opts.MaxInputBytes) + 1}
	parser := json.NewDecoder(budget)
	if err := expectToken(parser, json.Delim('{')); err != nil {
		return receipt, fmt.Errorf("ledger response: %w", err)
	}
	seen := make(map[string]bool)
	var previous xdr.Hash
	for parser.More() {
		key, err := parser.Token()
		if err != nil {
			return receipt, err
		}
		field := key.(string)
		if seen[field] {
			return receipt, fmt.Errorf("duplicate response field %q", field)
		}
		seen[field] = true
		switch field {
		case "ledgers":
			if err := expectToken(parser, json.Delim('[')); err != nil {
				return receipt, err
			}
			for parser.More() {
				if err := ctx.Err(); err != nil {
					return receipt, err
				}
				var record ledgerRecord
				if err := parser.Decode(&record); err != nil {
					return receipt, fmt.Errorf("ledger record: %w", err)
				}
				if parser.InputOffset() > int64(opts.MaxInputBytes) {
					return receipt, fmt.Errorf("capture exceeds input byte limit")
				}
				expected := uint64(opts.Start) + receipt.Records
				if expected > uint64(opts.End) || uint64(record.Sequence) != expected {
					return receipt, fmt.Errorf("unexpected ledger %d at position %d in expected range %d–%d", record.Sequence, receipt.Records+1, opts.Start, opts.End)
				}
				raw, header, checked, err := record.validate(opts.MaxRecordBytes, passphrase)
				if err != nil {
					return receipt, fmt.Errorf("ledger %d: %w", record.Sequence, err)
				}
				if receipt.Records > 0 && header.Header.PreviousLedgerHash != previous {
					return receipt, fmt.Errorf("ledger %d: previous ledger hash mismatch", record.Sequence)
				}
				if err := ctx.Err(); err != nil {
					return receipt, err
				}
				n, err := out.Write(raw)
				// hash.Hash.Write always returns len(p), nil.
				_, _ = digest.Write(raw[:n])
				receipt.Bytes += int64(n)
				if err != nil {
					return receipt, fmt.Errorf("write raw ledger: %w", err)
				}
				if n != len(raw) {
					return receipt, io.ErrShortWrite
				}
				if receipt.Records == 0 {
					receipt.First = record.Sequence
				}
				receipt.Last = record.Sequence
				receipt.Records++
				if checked {
					receipt.NetworkCheckedLedgers++
				}
				previous = header.Hash
			}
			if err := expectToken(parser, json.Delim(']')); err != nil {
				return receipt, err
			}
		case "cursor":
			if err := parser.Decode(&receipt.SourceCursor); err != nil {
				return receipt, err
			}
		case "oldestLedger":
			if err := parser.Decode(&receipt.SourceOldest); err != nil {
				return receipt, err
			}
		case "latestLedger":
			if err := parser.Decode(&receipt.SourceLatest); err != nil {
				return receipt, err
			}
		case "networkId", "chainEpoch":
			var claim string
			if err := parser.Decode(&claim); err != nil {
				return receipt, err
			}
			if field == "networkId" && claim != identity.NetworkID || field == "chainEpoch" && claim != identity.Epoch {
				return receipt, fmt.Errorf("source %s mismatch", field)
			}
		case "error":
			return receipt, fmt.Errorf("input contains an RPC error")
		default:
			var ignored json.RawMessage
			if err := parser.Decode(&ignored); err != nil {
				return receipt, err
			}
		}
	}
	if err := expectToken(parser, json.Delim('}')); err != nil {
		return receipt, err
	}
	_, tailErr := parser.Token()
	if budget.N == 0 {
		return receipt, fmt.Errorf("capture exceeds input byte limit")
	}
	if tailErr != io.EOF {
		return receipt, fmt.Errorf("invalid trailing data after ledger response")
	}
	if receipt.Last != opts.End {
		return receipt, fmt.Errorf("incomplete capture: got %d of %d requested ledgers", receipt.Records, uint64(opts.End)-uint64(opts.Start)+1)
	}
	if receipt.SourceOldest != nil && *receipt.SourceOldest > receipt.First ||
		receipt.SourceLatest != nil && *receipt.SourceLatest < receipt.Last {
		return receipt, fmt.Errorf("provided ledger bounds contradict the captured range")
	}
	return receipt, ctx.Err()
}

type cancelReader struct {
	ctx context.Context
	in  io.Reader
}

func (r cancelReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.in.Read(p)
}

func expectToken(parser *json.Decoder, want json.Delim) error {
	got, err := parser.Token()
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("expected %q", want)
	}
	return nil
}

func decodeXDR(encoded string, limit int, dest any) ([]byte, error) {
	if encoded == "" || len(encoded) > base64.StdEncoding.EncodedLen(limit) || strings.ContainsAny(encoded, "\r\n") {
		return nil, fmt.Errorf("missing or oversized XDR or invalid base64")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("invalid base64: %w", err)
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("decoded XDR exceeds %d bytes", limit)
	}
	n, err := xdr.UnmarshalWithOptions(bytes.NewReader(raw), dest, xdr.DecodeOptions{
		MaxDepth: xdr3.DecodeDefaultMaxDepth, MaxInputLen: len(raw), MaxMemoryBytes: 8 * int64(limit),
	})
	if err != nil {
		return nil, err
	}
	if n != len(raw) {
		return nil, fmt.Errorf("trailing bytes in XDR record")
	}
	return raw, nil
}

func (r ledgerRecord) validate(limit int, passphrase string) ([]byte, xdr.LedgerHeaderHistoryEntry, bool, error) {
	var meta xdr.LedgerCloseMeta
	var header xdr.LedgerHeaderHistoryEntry
	raw, err := decodeXDR(r.Metadata, limit, &meta)
	if err != nil {
		return nil, header, false, fmt.Errorf("metadataXdr: %w", err)
	}
	headerBytes, err := decodeXDR(r.Header, min(limit, 4096), &header)
	if err != nil {
		return nil, header, false, fmt.Errorf("headerXdr: %w", err)
	}
	metaHeader := meta.LedgerHeaderHistoryEntry()
	encodedMetaHeader, err := metaHeader.MarshalBinary()
	if err != nil {
		return nil, header, false, err
	}
	body, err := header.Header.MarshalBinary()
	if err != nil {
		return nil, header, false, err
	}
	headerHash := sha256.Sum256(body)
	closeTime, err := strconv.ParseUint(r.CloseTime, 10, 64)
	if err != nil || !bytes.Equal(headerBytes, encodedMetaHeader) || header.Hash != headerHash ||
		!strings.EqualFold(r.Hash, hex.EncodeToString(header.Hash[:])) ||
		r.Sequence != uint32(header.Header.LedgerSeq) || closeTime != uint64(header.Header.ScpValue.CloseTime) {
		return nil, header, false, fmt.Errorf("header hash, sequence or close time mismatch")
	}

	envelopes := meta.TransactionEnvelopes()
	if len(envelopes) != meta.CountTransactions() {
		return nil, header, false, fmt.Errorf("transaction envelope and result counts differ")
	}
	hashes := make(map[xdr.Hash]int, len(envelopes))
	for i := range envelopes {
		hashes[meta.TransactionHash(i)]++
	}
	for _, envelope := range envelopes {
		hash, err := network.HashTransactionInEnvelope(envelope, passphrase)
		if err != nil {
			return nil, header, false, fmt.Errorf("transaction hash: %w", err)
		}
		if hashes[hash] == 0 {
			return nil, header, false, fmt.Errorf("transaction hashes do not match the supplied network")
		}
		hashes[hash]--
	}
	return raw, header, len(envelopes) > 0, nil
}
