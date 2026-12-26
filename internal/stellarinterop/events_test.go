package stellarinterop

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestCapturedEvents(t *testing.T) {
	data := fixture(t, "events-varied.stdout")
	var out bytes.Buffer
	if err := AdaptEvents(t.Context(), bytes.NewReader(data), &out, EventOptions{"mainnet", "fixture", DefaultEventBytes}); err != nil {
		t.Fatal(err)
	}
	actual := bytes.Split(bytes.TrimSpace(out.Bytes()), []byte{'\n'})
	expected := bytes.Split(bytes.TrimSpace(data), []byte{'\n'})
	if len(actual) != 3 || len(expected) != 3 {
		t.Fatalf("got %d output records", len(actual))
	}
	for i, line := range actual {
		var record EventRecord
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(record.Event, expected[i]) || record.Coverage != "unknown" ||
			record.ValueEncoding != "base64_scval_xdr" || record.Identity.EpochBasis != "provided" {
			t.Fatalf("event %d: %+v", i, record)
		}
	}
}

func TestEventMissingFieldsAndRejection(t *testing.T) {
	opts := EventOptions{"testnet", "fixture", DefaultEventBytes}
	in := `{"type":"system","contractId":null,"unmapped":9223372036854775809}`
	var out bytes.Buffer
	if err := AdaptEvents(t.Context(), strings.NewReader(in), &out, opts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), in) || !strings.Contains(out.String(), `"value_encoding":"absent"`) {
		t.Fatalf("source evidence changed: %s", &out)
	}

	for _, test := range []struct{ name, input string }{
		{"human raw", string(fixture(t, "events-raw.stdout.gz"))},
		{"malformed base64", `{"type":"contract","id":"a","ledger":1,"value":"garbage!"}`},
		{"decoded projection", `{"type":"contract","id":"a","ledger":1,"value":{"u64":9223372036854775809}}`},
		{"duplicate id", `{"type":"contract","id":"a","ledger":1,"id":"b"}`},
		{"truncated", in[:len(in)-1]},
		{"oversized", in + strings.Repeat(" ", DefaultEventBytes)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := AdaptEvents(t.Context(), strings.NewReader(test.input), io.Discard, opts); err == nil {
				t.Fatal("accepted unsupported event input")
			}
		})
	}
}

func TestTracedTestnetEvents(t *testing.T) {
	var response struct {
		Result struct {
			Events []json.RawMessage `json:"events"`
			Cursor string            `json:"cursor"`
		} `json:"result"`
	}
	if err := json.Unmarshal(fixture(t, "event-rpc-response.json"), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Result.Events) != 8 || response.Result.Cursor == "" {
		t.Fatal("expected the bounded RPC page and its continuation cursor")
	}
	var output bytes.Buffer
	input := fixture(t, "event-cli.stdout")
	opts := EventOptions{"testnet", "testnet-anchor-6458381-68894fefbc187c24301cb6ba0a8dc0f26172775c05873f879ff2b1d11dff5231", DefaultEventBytes}
	if err := AdaptEvents(t.Context(), bytes.NewReader(input), &output, opts); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	for _, expected := range response.Result.Events {
		var event EventRecord
		if err := decoder.Decode(&event); err != nil {
			t.Fatal(err)
		}
		// The CLI and RPC preserve the same field order in this capture.
		// Compact both records to compare exact values without JSON spacing.
		var normalized bytes.Buffer
		if err := json.Compact(&normalized, expected); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(normalized.Bytes(), event.Event) || event.Coverage != "unknown" ||
			event.ValueEncoding != "base64_scval_xdr" || bytes.Contains(event.Event, []byte(`"inSuccessfulContractCall"`)) {
			t.Fatalf("unexpected source evidence: %s", event.Event)
		}
	}
	if decoder.More() {
		t.Fatal("emitted additional event records")
	}
}
