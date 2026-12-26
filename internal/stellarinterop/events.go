package stellarinterop

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/stellar/go-stellar-sdk/xdr"
)

const (
	EventInput        = "stellar-cli-events-json-v1"
	EventSchema       = "nebu.rpc_contract_event.v1"
	DefaultEventBytes = 1 << 20
)

type EventOptions struct {
	Network, Epoch string
	MaxRecordBytes int
}

type EventRecord struct {
	Schema        string          `json:"_schema"`
	Identity      Identity        `json:"identity"`
	SourceFormat  string          `json:"source_format"`
	ValueEncoding string          `json:"value_encoding"`
	Coverage      string          `json:"coverage"`
	Event         json.RawMessage `json:"event"`
}

// AdaptEvents preserves the source object, including unknown fields and
// exact JSON number tokens. The pinned input contract carries raw ScVal XDR
// when topic or value is present. Missing fields are left missing.
func AdaptEvents(ctx context.Context, in io.Reader, out io.Writer, opts EventOptions) error {
	identity, _, err := Scope(opts.Network, opts.Epoch)
	if err != nil {
		return err
	}
	if opts.MaxRecordBytes < 1 || opts.MaxRecordBytes > DefaultEventBytes {
		return fmt.Errorf("invalid event byte limit")
	}
	scan := bufio.NewScanner(cancelReader{ctx, in})
	scan.Buffer(make([]byte, min(4096, opts.MaxRecordBytes+2)), opts.MaxRecordBytes+2)
	for line := 1; scan.Scan(); line++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw := scan.Bytes()
		if len(raw) > opts.MaxRecordBytes {
			return fmt.Errorf("event line %d exceeds the record byte limit", line)
		}
		encoding, err := eventEncoding(raw, opts.MaxRecordBytes)
		if err != nil {
			return fmt.Errorf("event line %d: %w", line, err)
		}
		encoded, err := json.Marshal(EventRecord{
			Schema: EventSchema, Identity: identity, SourceFormat: EventInput,
			ValueEncoding: encoding, Coverage: "unknown", Event: raw,
		})
		if err != nil {
			return fmt.Errorf("encode event: %w", err)
		}
		encoded = append(encoded, '\n')
		n, err := out.Write(encoded)
		if err != nil {
			return fmt.Errorf("write event: %w", err)
		}
		if n != len(encoded) {
			return io.ErrShortWrite
		}
	}
	if err := scan.Err(); err != nil {
		return fmt.Errorf("read event stream: %w", err)
	}
	return ctx.Err()
}

func eventEncoding(raw []byte, limit int) (string, error) {
	parser := json.NewDecoder(bytes.NewReader(raw))
	if err := expectToken(parser, json.Delim('{')); err != nil {
		return "", err
	}
	fields := make(map[string]json.RawMessage)
	for parser.More() {
		key, err := parser.Token()
		if err != nil {
			return "", err
		}
		field := key.(string)
		if _, seen := fields[field]; seen {
			return "", fmt.Errorf("duplicate event field %q", field)
		}
		var value json.RawMessage
		if err := parser.Decode(&value); err != nil {
			return "", err
		}
		fields[field] = value
	}
	if err := expectToken(parser, json.Delim('}')); err != nil {
		return "", err
	}
	if _, err := parser.Token(); err != io.EOF {
		return "", fmt.Errorf("trailing data after event object")
	}
	if !hasEventEvidence(fields) {
		return "", fmt.Errorf("object has no Stellar RPC event fields")
	}
	if ledger := fields["ledger"]; ledger != nil && string(ledger) != "null" {
		var seq uint32
		if err := json.Unmarshal(ledger, &seq); err != nil || seq == 0 {
			return "", fmt.Errorf("event ledger must be a positive integer")
		}
	}
	for _, name := range []string{"type", "id"} {
		if raw := fields[name]; raw != nil {
			var value *string
			if err := json.Unmarshal(raw, &value); err != nil {
				return "", fmt.Errorf("event %s must be a string or null", name)
			}
		}
	}
	var values []string
	if rawTopic, present := fields["topic"]; present && string(rawTopic) != "null" {
		if err := json.Unmarshal(rawTopic, &values); err != nil || values == nil {
			return "", fmt.Errorf("topic must contain base64 ScVal strings")
		}
	}
	if rawValue, present := fields["value"]; present && string(rawValue) != "null" {
		var value string
		if err := json.Unmarshal(rawValue, &value); err != nil {
			return "", fmt.Errorf("value must be a base64 ScVal string")
		}
		values = append(values, value)
	}
	for _, value := range values {
		var scVal xdr.ScVal
		if _, err := decodeXDR(value, limit, &scVal); err != nil {
			return "", fmt.Errorf("invalid ScVal: %w", err)
		}
	}
	if len(values) == 0 {
		return "absent", nil
	}
	return "base64_scval_xdr", nil
}

func hasEventEvidence(fields map[string]json.RawMessage) bool {
	for _, name := range []string{"type", "id", "ledger", "ledgerClosedAt", "contractId", "txHash", "topic", "value", "inSuccessfulContractCall"} {
		if raw := fields[name]; raw != nil && string(raw) != "null" {
			return true
		}
	}
	return false
}
