// Package record defines the shared wire contract for the ledger-change examples.
package record

import (
	"encoding/json"
	"fmt"
	"strconv"

	changestatspb "github.com/withObsrvr/nebu/examples/processors/ledger-change-stats/proto"
	nebuErrors "github.com/withObsrvr/nebu/pkg/errors"
	"github.com/withObsrvr/nebu/pkg/processor/cli"
)

const SchemaID = "nebu.ledger_change_stats.v1"

func Fields() map[string]string {
	return map[string]string{
		"ledgerSequence":          "Stellar ledger sequence in the input",
		"ledgerEntriesCreated":    "Number of created entries",
		"ledgerEntriesUpdated":    "Number of updated entries",
		"ledgerEntriesDeleted":    "Number of deleted entries",
		"feeRelatedChanges":       "Number of SDK changes attributed to fees",
		"txRelatedChanges":        "Number of SDK changes attributed to transactions",
		"operationRelatedChanges": "Number of SDK changes attributed to operations",
	}
}

func Capabilities(tag string, limitations ...string) cli.NDJSONCapabilities {
	return cli.NDJSONCapabilities{
		Owner:       "withObsrvr",
		Tags:        []string{tag},
		Schema:      cli.ProtoOriginOutputSchema(SchemaID, &changestatspb.LedgerChangeStats{}, Fields()),
		Fields:      Fields(),
		Limitations: limitations, Evidence: []string{"ledger-change.reference-pipeline.v1"},
	}
}

// Sequence checks the complete required v1 record before either example
// emits it or persists it. JSON numbers in these fields are exact uint32s.
func Sequence(event map[string]interface{}) (uint32, error) {
	if event["_schema"] != SchemaID {
		return 0, nebuErrors.WithDiagnostic(fmt.Errorf("expected %s", SchemaID), nebuErrors.InputSchemaMismatch)
	}
	for _, name := range []string{"_nebu_version", "network"} {
		if _, ok := event[name].(string); !ok {
			return 0, nebuErrors.WithDiagnostic(fmt.Errorf("%s must be a string", name), nebuErrors.InvalidRecord)
		}
	}
	var sequence uint32
	for _, name := range []string{
		"ledgerSequence", "ledgerEntriesCreated", "ledgerEntriesUpdated", "ledgerEntriesDeleted",
		"feeRelatedChanges", "txRelatedChanges", "operationRelatedChanges",
	} {
		value, ok := event[name].(json.Number)
		n, err := strconv.ParseUint(string(value), 10, 32)
		if !ok || err != nil {
			return 0, nebuErrors.WithDiagnostic(fmt.Errorf("%s must be an unsigned 32-bit integer", name), nebuErrors.InvalidRecord)
		}
		if name == "ledgerSequence" {
			sequence = uint32(n)
		}
	}
	return sequence, nil
}
