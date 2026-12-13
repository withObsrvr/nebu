package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/withObsrvr/nebu/pkg/runtime"
)

type sourceDelivery struct {
	Schema      string `json:"_schema"`
	Kind        string `json:"kind"`
	RunID       string `json:"run_id"`
	ComponentID string `json:"component_id"`
	Stream      string `json:"stream"`
	From        uint32 `json:"from"`
	Through     uint32 `json:"through"`
	path        string
	next        uint64
	gap         bool
}

func readSourceDelivery() (*sourceDelivery, error) {
	path := os.Getenv("FLOWCTL_DELIVERY_RECEIPT")
	if path == "" {
		return nil, nil
	}
	from, fromErr := strconv.ParseUint(os.Getenv("FLOWCTL_DELIVERY_FROM"), 10, 32)
	through, throughErr := strconv.ParseUint(os.Getenv("FLOWCTL_DELIVERY_THROUGH"), 10, 32)
	d := &sourceDelivery{
		Schema: "flowctl.delivery.v1", Kind: "source_complete",
		RunID:       os.Getenv("FLOWCTL_DELIVERY_RUN_ID"),
		ComponentID: os.Getenv("FLOWCTL_COMPONENT_ID"),
		Stream:      os.Getenv("FLOWCTL_DELIVERY_STREAM"),
		From:        uint32(from), Through: uint32(through), path: path, next: from,
	}
	if fromErr != nil || throughErr != nil || from == 0 || through < from ||
		d.RunID == "" || d.ComponentID == "" || d.Stream == "" {
		return nil, fmt.Errorf("incomplete or invalid Flowctl delivery environment")
	}
	return d, nil
}

func (d *sourceDelivery) coverageHook() runtime.Hooks {
	return runtime.Hooks{AfterLedger: func(_ context.Context, ledger xdr.LedgerCloseMeta, _ runtime.LedgerStats) {
		if uint64(ledger.LedgerSequence()) != d.next || d.next > uint64(d.Through) {
			d.gap = true
			return
		}
		d.next++
	}}
}

func (d *sourceDelivery) publish() error {
	if d.gap || d.next != uint64(d.Through)+1 {
		return fmt.Errorf("delivery did not cover every ledger in %d..%d", d.From, d.Through)
	}
	f, err := os.CreateTemp(filepath.Dir(d.path), ".delivery-*")
	if err != nil {
		return fmt.Errorf("create delivery receipt: %w", err)
	}
	defer os.Remove(f.Name())
	writeErr := json.NewEncoder(f).Encode(d)
	closeErr := f.Close()
	if writeErr != nil {
		return fmt.Errorf("write delivery receipt: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close delivery receipt: %w", closeErr)
	}
	return os.Rename(f.Name(), d.path)
}
