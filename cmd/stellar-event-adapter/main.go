package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/withObsrvr/nebu/internal/capabilityindex"
	"github.com/withObsrvr/nebu/internal/stellarinterop"
)

func main() {
	if handled, err := capabilityindex.DescribeAdapter(os.Args[1:], "nebu.stellar-event-adapter", os.Stdout); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Keep normal SIGINT/SIGTERM handling so a pipe blocked in a read or
	// write cannot prevent process cancellation.
	signal.Ignore(syscall.SIGPIPE)
	format := flag.String("input-format", "", "required input format")
	net := flag.String("network", "", "source network (required)")
	epoch := flag.String("chain-epoch", "", "source epoch (required)")
	record := flag.Int("max-record-bytes", stellarinterop.DefaultEventBytes, "maximum bytes per NDJSON record")
	flag.Parse()
	if flag.NArg() != 0 || *format != stellarinterop.EventInput {
		fmt.Fprintf(os.Stderr, "require --input-format %s, explicit network and chain epoch\n", stellarinterop.EventInput)
		os.Exit(1)
	}
	if err := stellarinterop.AdaptEvents(context.Background(), os.Stdin, os.Stdout, stellarinterop.EventOptions{
		Network: *net, Epoch: *epoch, MaxRecordBytes: *record,
	}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
