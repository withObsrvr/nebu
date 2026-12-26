package main

import (
	"github.com/spf13/cobra"
	"github.com/withObsrvr/nebu/examples/processors/ledger-change-stats/record"
	"github.com/withObsrvr/nebu/pkg/processor/cli"
)

func main() {
	var minLedger uint32
	config := cli.TransformConfig{
		Name: "ledger-change-filter", Description: "Retain ledger change summaries at or above a ledger sequence",
		Version: "0.1.0", SchemaID: record.SchemaID,
	}
	cli.RunTransformWithCapabilities(config, func(event map[string]interface{}) (map[string]interface{}, error) {
		sequence, err := record.Sequence(event)
		if err != nil || sequence < minLedger {
			return nil, err
		}
		return event, nil
	}, func(cmd *cobra.Command) {
		cmd.Flags().Uint32Var(&minLedger, "min-ledger", 0, "Lowest ledger sequence to include")
	}, record.Capabilities("stellar.ledger_change.filter", "Filtering does not establish ledger coverage or network identity."))
}
