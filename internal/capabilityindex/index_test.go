package capabilityindex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishedDiscovery(t *testing.T) {
	snapshot, digest, err := Load("", "")
	if err != nil || digest != Digest(published) {
		t.Fatalf("digest=%s error=%v", digest, err)
	}
	if len(snapshot.Search("", "")) != 5 || len(snapshot.Search("ledger", "adapter")) != 1 {
		t.Fatal("unexpected discovery results")
	}
	ledger, err := snapshot.Find("stellar-ledger-adapter", "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	consumers := snapshot.Consumers(ledger)
	if len(consumers) != 1 || consumers[0].Descriptor.Name != "ledger-change-stats" {
		t.Fatalf("unexpected ledger consumers: %v", consumers)
	}
	event, err := snapshot.Find("stellar-event-adapter", "")
	if err != nil || len(snapshot.Consumers(event)) != 0 {
		t.Fatalf("event records offered to a ledger origin: %v", err)
	}
	port, err := snapshot.Schema("nebu.rpc_contract_event.v1")
	if err != nil || port.Digest == "" {
		t.Fatalf("schema=%+v error=%v", port, err)
	}
	if _, err := snapshot.Find("token-transfer", ""); err == nil {
		t.Fatal("expected no legacy fallback")
	}
}

func TestSnapshotPinsAndTampering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot.json")
	if err := os.WriteFile(path, published, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, pin := range []string{"", "sha256:invalid"} {
		if _, _, err := Load(path, pin); err == nil {
			t.Fatal("accepted unpinned or mismatched publication")
		}
	}
	if _, _, err := Load(path, Digest(published)); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		modify func(*testing.T, *Snapshot)
		want   string
	}{
		{"manifest", func(t *testing.T, s *Snapshot) {
			s.Entries[0].Digest = "sha256:bad"
		}, "manifest digest mismatch"},
		{"schema", func(t *testing.T, s *Snapshot) {
			var manifest map[string]any
			if err := json.Unmarshal(s.Entries[0].Manifest, &manifest); err != nil {
				t.Fatal(err)
			}
			manifest["inputs"].([]any)[0].(map[string]any)["schema_digest"] = "sha256:bad"
			raw, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			s.Entries[0].Manifest = raw
			s.Entries[0].Digest = Digest(raw)
		}, "schema digest mismatch"},
		{"duplicate release", func(t *testing.T, s *Snapshot) {
			s.Entries = append(s.Entries, s.Entries[0])
		}, "duplicate manifest"},
		{"trust", func(t *testing.T, s *Snapshot) {
			s.Entries[0].Trust = "maintainer_reviewed"
		}, "unsupported manifest trust claim"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var snapshot Snapshot
			if err := json.Unmarshal(published, &snapshot); err != nil {
				t.Fatal(err)
			}
			tc.modify(t, &snapshot)
			data, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = decode(data); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}

func TestRevocationExcludesEntry(t *testing.T) {
	var snapshot Snapshot
	if err := json.Unmarshal(published, &snapshot); err != nil {
		t.Fatal(err)
	}
	snapshot.Entries[0].Revoked = true
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	result, err := decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := result.Find("ledger-change-file", ""); err == nil || len(result.Search("", "")) != 4 {
		t.Fatal("revoked entry is discoverable")
	}
}
