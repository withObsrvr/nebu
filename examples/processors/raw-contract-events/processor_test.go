package raw_contract_events

import "testing"

func TestEventIdentity(t *testing.T) {
	tests := []struct {
		name       string
		passphrase string
		scope      string
		opIndex    *uint32
		stage      string
		eventIndex uint32
	}{
		{name: "operation position", passphrase: "pubnet", scope: "operation", opIndex: uint32ptr(1), eventIndex: 0},
		{name: "operation event position", passphrase: "pubnet", scope: "operation", opIndex: uint32ptr(1), eventIndex: 1},
		{name: "different operation", passphrase: "pubnet", scope: "operation", opIndex: uint32ptr(2), eventIndex: 0},
		{name: "transaction stage", passphrase: "pubnet", scope: "transaction", stage: "before_all_txs", eventIndex: 0},
		{name: "different network", passphrase: "testnet", scope: "operation", opIndex: uint32ptr(1), eventIndex: 0},
	}

	seen := make(map[string]bool)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := eventIdentity(tt.passphrase, 65869009, "tx-hash", tt.scope, tt.opIndex, tt.stage, tt.eventIndex)
			if id == "" {
				t.Fatal("event identity is empty")
			}
			if seen[id] {
				t.Fatalf("event identity collision: %s", id)
			}
			seen[id] = true
		})
	}
}

func TestSEP35OperationIndexIsOneBased(t *testing.T) {
	for position, want := range []uint32{1, 2, 3} {
		if got := sep35OperationIndex(position); got != want {
			t.Errorf("sep35OperationIndex(%d) = %d, want %d", position, got, want)
		}
	}
}

func uint32ptr(v uint32) *uint32 { return &v }
