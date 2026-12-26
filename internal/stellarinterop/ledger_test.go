package stellarinterop

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stellar/go-stellar-sdk/xdr"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(name, ".gz") {
		reader, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		data, err = io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return data
}

func ledgerOpts(start, end uint32) LedgerOptions {
	return LedgerOptions{"mainnet", "archive-fixture", start, end, DefaultRecordBytes, DefaultInputBytes}
}

func TestCapturedLedgerParity(t *testing.T) {
	archive := fixture(t, "archive.xdr.gz")
	for _, tc := range []struct {
		name string
		end  uint32
	}{
		{"ledger-one.json.gz", 60200000},
		{"ledger-many.json.gz", 60200002},
		{"ledger-formatted.json.gz", 60200002},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			receipt, err := AdaptLedgers(t.Context(), bytes.NewReader(fixture(t, tc.name)), &out, ledgerOpts(60200000, tc.end))
			if err != nil || receipt.Status != "complete" || receipt.NetworkCheckedLedgers != receipt.Records {
				t.Fatalf("receipt=%+v error=%v", receipt, err)
			}
			reader := bytes.NewReader(archive)
			for sequence := uint32(60200000); sequence <= tc.end; sequence++ {
				var meta xdr.LedgerCloseMeta
				if _, err := xdr.Unmarshal(reader, &meta); err != nil || meta.LedgerSequence() != sequence {
					t.Fatalf("independent boundary for %d: %v", sequence, err)
				}
			}
			if !bytes.Equal(out.Bytes(), archive[:len(archive)-reader.Len()]) {
				t.Fatal("adapter output differs from original archive bytes")
			}
		})
	}
}

func TestLedgerFailures(t *testing.T) {
	capture := fixture(t, "ledger-many.json.gz")
	var page struct {
		Ledgers []ledgerRecord `json:"ledgers"`
	}
	if err := json.Unmarshal(capture, &page); err != nil {
		t.Fatal(err)
	}
	r := page.Ledgers
	makePage := func(records ...ledgerRecord) []byte {
		data, err := json.Marshal(map[string]any{"ledgers": records})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	bad64, trailing, badHeader, badHash := r[0], r[0], r[0], r[0]
	bad64.Metadata += "\n"
	raw, err := base64.StdEncoding.DecodeString(trailing.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	trailing.Metadata = base64.StdEncoding.EncodeToString(append(raw, 0))
	badHeader.Header = r[1].Header
	badHash.Hash = strings.Repeat("0", 64)

	for _, tc := range []struct {
		name    string
		input   []byte
		errText string
		records uint64
	}{
		{"empty", fixture(t, "ledger-empty.stdout"), "incomplete", 0},
		{"upstream error stdout", fixture(t, "ledger-error.stdout"), "EOF", 0},
		{"error object", []byte(`{"error":{"message":"failed"}}`), "RPC error", 0},
		{"empty page field", []byte(`{"ledgers":null}`), "expected", 0},
		{"invalid base64", makePage(bad64), "base64", 0},
		{"trailing XDR", makePage(trailing), "trailing bytes", 0},
		{"mismatched header", makePage(badHeader), "mismatch", 0},
		{"mismatched hash", makePage(badHash), "mismatch", 0},
		{"truncated JSON", capture[:len(capture)-80], "EOF", 2},
		{"extra JSON", append(bytes.Clone(capture), '{', '}'), "trailing data", 3},
		{"incomplete", makePage(r[0]), "incomplete", 1},
		{"duplicate", makePage(r[0], r[0]), "unexpected ledger", 1},
		{"gap", makePage(r[0], r[2]), "unexpected ledger", 1},
		{"out of order", makePage(r[1], r[0]), "unexpected ledger", 0},
		{"epoch mismatch", []byte(`{"chainEpoch":"other","ledgers":[]}`), "chainEpoch mismatch", 0},
		{"network mismatch", []byte(`{"networkId":"other","ledgers":[]}`), "networkId mismatch", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			receipt, err := AdaptLedgers(t.Context(), bytes.NewReader(tc.input), io.Discard, ledgerOpts(60200000, 60200002))
			if err == nil || !strings.Contains(err.Error(), tc.errText) || receipt.Status != "partial" || receipt.Records != tc.records {
				t.Fatalf("receipt=%+v error=%v", receipt, err)
			}
		})
	}
}

type failedOutput struct{}

func (failedOutput) Write(data []byte) (int, error) { return 8, io.ErrClosedPipe }

func TestLedgerLimitsAndOutput(t *testing.T) {
	capture := fixture(t, "ledger-one.json.gz")
	opts := ledgerOpts(60200000, 60200000)
	receipt, err := AdaptLedgers(t.Context(), bytes.NewReader(capture), failedOutput{}, opts)
	if !errors.Is(err, io.ErrClosedPipe) || receipt.Bytes != 8 || receipt.Records != 0 {
		t.Fatalf("receipt=%+v error=%v", receipt, err)
	}
	for _, change := range []func(*LedgerOptions){
		func(o *LedgerOptions) { o.Network = "testnet" },
		func(o *LedgerOptions) { o.Epoch = "" },
		func(o *LedgerOptions) { o.MaxRecordBytes = 4 },
		func(o *LedgerOptions) { o.MaxInputBytes = 200 },
	} {
		changed := opts
		change(&changed)
		receipt, err = AdaptLedgers(t.Context(), bytes.NewReader(capture), io.Discard, changed)
		if err == nil || receipt.Bytes != 0 {
			t.Fatalf("opts=%+v receipt=%+v error=%v", changed, receipt, err)
		}
	}
}

func TestTracedTestnetParity(t *testing.T) {
	archive := fixture(t, "testnet-rpc.xdr.gz")
	var out bytes.Buffer
	opts := LedgerOptions{
		Network: "testnet",
		Epoch:   "testnet-anchor-6458381-68894fefbc187c24301cb6ba0a8dc0f26172775c05873f879ff2b1d11dff5231",
		Start:   6458381, End: 6458382, MaxRecordBytes: DefaultRecordBytes, MaxInputBytes: DefaultInputBytes,
	}
	receipt, err := AdaptLedgers(t.Context(), bytes.NewReader(fixture(t, "testnet-cli.json.gz")), &out, opts)
	if err != nil || receipt.NetworkCheckedLedgers != 2 || !bytes.Equal(out.Bytes(), archive) {
		t.Fatalf("live capture failed parity: %+v %v", receipt, err)
	}
}

func TestLCMUnionArmsAndLinkage(t *testing.T) {
	first, second := uint32(100), uint32(101)
	for _, version := range []int32{0, 1, 2} {
		t.Run(fmt.Sprintf("LCM v%d", version), func(t *testing.T) {
			r1, hash := syntheticLedger(t, first, version, xdr.Hash{})
			r2, _ := syntheticLedger(t, second, version, hash)
			capture := func(records ...ledgerRecord) *bytes.Reader {
				raw, err := json.Marshal(map[string]any{"ledgers": records})
				if err != nil {
					t.Fatal(err)
				}
				return bytes.NewReader(raw)
			}
			opts := ledgerOpts(first, second)
			receipt, err := AdaptLedgers(t.Context(), capture(r1, r2), io.Discard, opts)
			if err != nil || receipt.Records != 2 || receipt.NetworkCheckedLedgers != 0 {
				t.Fatalf("valid empty synthetic ledgers: %+v %v", receipt, err)
			}
			broken, _ := syntheticLedger(t, second, version, xdr.Hash{})
			receipt, err = AdaptLedgers(t.Context(), capture(r1, broken), io.Discard, opts)
			if err == nil || !strings.Contains(err.Error(), "previous ledger hash mismatch") || receipt.Records != 1 {
				t.Fatalf("broken link: %+v %v", receipt, err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			receipt, err = AdaptLedgers(ctx, capture(r1, r2), io.Discard, opts)
			if !errors.Is(err, context.Canceled) || receipt.Bytes != 0 {
				t.Fatalf("cancellation: %+v %v", receipt, err)
			}
		})
	}
}

func syntheticLedger(t *testing.T, sequence uint32, version int32, previous xdr.Hash) (ledgerRecord, xdr.Hash) {
	t.Helper()
	header := xdr.LedgerHeaderHistoryEntry{Header: xdr.LedgerHeader{
		LedgerSeq: xdr.Uint32(sequence), PreviousLedgerHash: previous,
		ScpValue: xdr.StellarValue{CloseTime: 12345},
	}}
	body, err := header.Header.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	header.Hash = sha256.Sum256(body)
	txSet := xdr.GeneralizedTransactionSet{V: 1, V1TxSet: &xdr.TransactionSetV1{}}
	meta := xdr.LedgerCloseMeta{V: version}
	switch version {
	case 0:
		meta.V0 = &xdr.LedgerCloseMetaV0{LedgerHeader: header}
	case 1:
		meta.V1 = &xdr.LedgerCloseMetaV1{LedgerHeader: header, TxSet: txSet}
	case 2:
		meta.V2 = &xdr.LedgerCloseMetaV2{LedgerHeader: header, TxSet: txSet}
	default:
		t.Fatalf("unsupported synthetic version %d", version)
	}
	metadata, err := meta.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	history, err := header.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	return ledgerRecord{
		Sequence: sequence, Hash: fmt.Sprintf("%x", header.Hash), CloseTime: "12345",
		Metadata: base64.StdEncoding.EncodeToString(metadata), Header: base64.StdEncoding.EncodeToString(history),
	}, header.Hash
}
