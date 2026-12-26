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
	signal.Ignore(syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	stopRead := context.AfterFunc(ctx, func() {
		if err := os.Stdin.Close(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	})
	defer stopRead()
	format := flag.String("input-format", "", "required input format")
	net := flag.String("network", "", "source network (required)")
	epoch := flag.String("chain-epoch", "", "source epoch (required)")
	record := flag.Int("max-record-bytes", stellarinterop.DefaultEventBytes, "maximum bytes per NDJSON record")
	flag.Parse()
	if flag.NArg() != 0 || *format != stellarinterop.EventInput {
		fmt.Fprintf(os.Stderr, "require --input-format %s, explicit network and chain epoch\n", stellarinterop.EventInput)
		os.Exit(1)
	}
	if err := stellarinterop.AdaptEvents(ctx, os.Stdin, os.Stdout, stellarinterop.EventOptions{
		Network: *net, Epoch: *epoch, MaxRecordBytes: *record,
	}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
