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
