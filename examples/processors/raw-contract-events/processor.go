// Package raw_contract_events emits contract events with ScVal values left as
// base64 XDR so downstream tools can choose how to decode and interpret them.
package raw_contract_events

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/stellar/go-stellar-sdk/ingest"
	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/withObsrvr/nebu/pkg/processor"
)

type Event struct {
	Schema           string   `json:"_schema"`
	EventID          string   `json:"event_id"`
	Ledger           uint32   `json:"ledger"`
	Transaction      string   `json:"transaction"`
	TransactionIndex uint32   `json:"transaction_index"`
	EventScope       string   `json:"event_scope"`
	OperationIndex   *uint32  `json:"operation_index,omitempty"`
	EventIndex       uint32   `json:"event_index"`
	Stage            string   `json:"stage,omitempty"`
	Successful       bool     `json:"successful"`
	Contract         string   `json:"contract,omitempty"`
	EventType        string   `json:"event_type"`
	TopicsXDR        []string `json:"topics_xdr"`
	DataXDR          string   `json:"data_xdr"`
}

type Origin struct {
	passphrase string
	out        chan *Event
}

func NewOrigin(passphrase string) *Origin {
	return &Origin{passphrase: passphrase, out: make(chan *Event)}
}

func (o *Origin) Name() string         { return "raw-contract-events" }
func (o *Origin) Type() processor.Type { return processor.TypeOrigin }
func (o *Origin) Out() <-chan *Event   { return o.out }
func (o *Origin) Close()               { close(o.out) }

func (o *Origin) ProcessLedger(ctx context.Context, ledger xdr.LedgerCloseMeta) {
	seq := ledger.LedgerSequence()
	reader, err := ingest.NewLedgerTransactionReaderFromLedgerCloseMeta(o.passphrase, ledger)
	if err != nil {
		processor.ReportWarning(ctx, o.Name(), fmt.Errorf("ledger %d: create tx reader: %w", seq, err))
		return
	}
	defer reader.Close()

	for {
		if ctx.Err() != nil {
			return
		}
		tx, readErr := reader.Read()
		if readErr == io.EOF {
			return
		}
		if readErr != nil {
			processor.ReportWarning(ctx, o.Name(), fmt.Errorf("ledger %d: read tx: %w", seq, readErr))
			return
		}
		events, eventsErr := tx.GetTransactionEvents()
		if eventsErr != nil {
			processor.ReportWarning(ctx, o.Name(), fmt.Errorf("ledger %d tx %d: read events: %w", seq, tx.Index, eventsErr))
			continue
		}
		for eventIndex, transactionEvent := range events.TransactionEvents {
			if !o.emit(ctx, seq, tx, transactionEvent.Event, "transaction", nil, uint32(eventIndex), transactionEvent.Stage.String()) {
				return
			}
		}
		for opIndex, opEvents := range events.OperationEvents {
			// SEP-35 operation indexes are one-based, matching Stellar's
			// token-transfer processor and the public event convention.
			operationIndex := sep35OperationIndex(opIndex)
			for eventIndex, event := range opEvents {
				if !o.emit(ctx, seq, tx, event, "operation", &operationIndex, uint32(eventIndex), "") {
					return
				}
			}
		}
	}
}

func sep35OperationIndex(zeroBasedPosition int) uint32 {
	return uint32(zeroBasedPosition + 1)
}

// emit serializes only the event's ScVals, retaining enough context to show
// whether CAP-67 placed it at transaction or operation scope.
func (o *Origin) emit(ctx context.Context, ledger uint32, tx ingest.LedgerTransaction, event xdr.ContractEvent, scope string, operationIndex *uint32, eventIndex uint32, stage string) bool {
	if event.Type != xdr.ContractEventTypeContract || event.Body.V != 0 {
		return true
	}
	raw, err := encodeEvent(event)
	if err != nil {
		processor.ReportWarning(ctx, o.Name(), fmt.Errorf("ledger %d tx %d event %d: encode ScVal: %w", ledger, tx.Index, eventIndex, err))
		return true
	}
	contract := ""
	if event.ContractId != nil {
		contract, _ = strkey.Encode(strkey.VersionByteContract, event.ContractId[:])
	}
	out := &Event{
		Schema:  "example.raw_contract_event.v1",
		EventID: eventIdentity(o.passphrase, ledger, tx.Hash.HexString(), scope, operationIndex, stage, eventIndex), Ledger: ledger,
		Transaction: tx.Hash.HexString(), TransactionIndex: tx.Index,
		EventScope: scope, OperationIndex: operationIndex, EventIndex: eventIndex,
		Stage: stage, Successful: tx.Result.Successful(),
		Contract: contract, EventType: event.Type.String(),
		TopicsXDR: raw.topics, DataXDR: raw.data,
	}
	select {
	case <-ctx.Done():
		return false
	case o.out <- out:
		return true
	}
}

// eventIdentity identifies one emitted event, including the network, scope,
// and position within that scope. Operation indexes follow SEP-35 (one-based);
// event indexes are zero-based positions in the corresponding event slice.
func eventIdentity(passphrase string, ledger uint32, txHash, scope string, operationIndex *uint32, stage string, eventIndex uint32) string {
	networkID := sha256.Sum256([]byte(passphrase))
	position := fmt.Sprintf("%s:%s:%d", scope, stage, eventIndex)
	if scope == "operation" && operationIndex != nil {
		position = fmt.Sprintf("operation:%d:%d", *operationIndex, eventIndex)
	}
	return fmt.Sprintf("%s:%d:%s:%s", hex.EncodeToString(networkID[:]), ledger, txHash, position)
}

type encodedEvent struct {
	topics []string
	data   string
}

func encodeEvent(event xdr.ContractEvent) (encodedEvent, error) {
	body, ok := event.Body.GetV0()
	if !ok {
		return encodedEvent{}, fmt.Errorf("unsupported ContractEventBody version %d", event.Body.V)
	}
	encoded := encodedEvent{topics: make([]string, 0, len(body.Topics))}
	for _, topic := range body.Topics {
		b, err := topic.MarshalBinary()
		if err != nil {
			return encodedEvent{}, err
		}
		encoded.topics = append(encoded.topics, base64.StdEncoding.EncodeToString(b))
	}
	b, err := body.Data.MarshalBinary()
	if err != nil {
		return encodedEvent{}, err
	}
	encoded.data = base64.StdEncoding.EncodeToString(b)
	return encoded, nil
}
