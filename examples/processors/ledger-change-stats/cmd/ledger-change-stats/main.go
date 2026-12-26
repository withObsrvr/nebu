package main

import (
	ledger_change_stats "github.com/withObsrvr/nebu/examples/processors/ledger-change-stats"
	changestatspb "github.com/withObsrvr/nebu/examples/processors/ledger-change-stats/proto"
	"github.com/withObsrvr/nebu/pkg/processor/cli"
)

var version = "0.1.0"

func main() {
	config := cli.OriginConfig{
		Name:        "ledger-change-stats",
		Description: "Emit per-ledger created/updated/deleted change counts and change reasons",
		Version:     version,
		SchemaID:    "nebu.ledger_change_stats.v1",
	}

	cli.RunProtoOriginWithCapabilities(config, func(networkPass string) cli.ProtoOriginProcessor[*changestatspb.LedgerChangeStats] {
		return ledger_change_stats.NewOrigin(networkPass)
	}, cli.OriginCapabilities{
		Owner:       "withObsrvr",
		Tags:        []string{"stellar.ledger_change.count"},
		State:       "stateless_per_ledger",
		MayEmitZero: true,
		Limitations: []string{
			"Counts represent SDK ledger-entry changes, not balances or applied token movements.",
			"Best-effort runs can omit a ledger that cannot be read completely.",
			"Imported XDR does not establish a chain epoch or source completeness.",
		},
		Fields: map[string]string{
			"ledgerSequence":          "Stellar ledger sequence in the input",
			"ledgerEntriesCreated":    "Number of created entries",
			"ledgerEntriesUpdated":    "Number of updated entries",
			"ledgerEntriesDeleted":    "Number of deleted entries",
			"feeRelatedChanges":       "Number of SDK changes attributed to fees",
			"txRelatedChanges":        "Number of SDK changes attributed to transactions",
			"operationRelatedChanges": "Number of SDK changes attributed to operations",
		},
	})
}
