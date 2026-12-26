package main

import (
	"encoding/json"
	"os"

	"github.com/spf13/cobra"
	"github.com/withObsrvr/nebu/examples/processors/ledger-change-stats/record"
	nebuErrors "github.com/withObsrvr/nebu/pkg/errors"
	"github.com/withObsrvr/nebu/pkg/processor/cli"
)

func main() {
	var out string
	var file *os.File
	config := cli.SinkConfig{
		Name: "ledger-change-file", Description: "Write validated ledger change summaries to a new JSON Lines file",
		Version: "0.1.0", SchemaID: record.SchemaID,
	}
	capabilities := record.Capabilities("stellar.ledger_change.write_file",
		"Creates the output on the first accepted record. Partial output can remain after a failed run.",
		"Closing the file is a local write boundary. Disk sync and transactional delivery are outside this sink contract.")
	capabilities.DestinationFlag = "--out"
	cli.RunSinkWithCapabilities(config, func(event map[string]interface{}) error {
		if _, err := record.Sequence(event); err != nil {
			return err
		}
		if file == nil {
			opened, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if err != nil {
				return nebuErrors.WithDiagnostic(err, nebuErrors.OutputWriteFailed)
			}
			file = opened
		}
		return nebuErrors.WithDiagnostic(json.NewEncoder(file).Encode(event), nebuErrors.OutputWriteFailed)
	}, func(cmd *cobra.Command) {
		cmd.Flags().StringVar(&out, "out", "", "New JSON Lines file path")
		if err := cmd.MarkFlagRequired("out"); err != nil {
			panic(err) // Registered immediately above.
		}
	}, capabilities, func() error {
		if file != nil {
			return file.Close()
		}
		return nil
	})
}
