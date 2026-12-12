package main

import (
	raw_contract_events "github.com/withObsrvr/nebu/examples/processors/raw-contract-events"
	"github.com/withObsrvr/nebu/pkg/processor/cli"
)

func main() {
	cli.RunGenericOriginCLI[raw_contract_events.Event](cli.OriginConfig{
		Name:        "raw-contract-events",
		Description: "Extract contract events and emit topic/data ScVal XDR for downstream decoding",
		Version:     "0.1.0",
		SchemaID:    "example.raw_contract_event.v1",
	}, func(networkPassphrase string) cli.GenericOriginProcessor[raw_contract_events.Event] {
		return raw_contract_events.NewOrigin(networkPassphrase)
	})
}
