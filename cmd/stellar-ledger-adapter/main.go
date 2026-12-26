package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"syscall"

	"github.com/withObsrvr/nebu/internal/capabilityindex"
	"github.com/withObsrvr/nebu/internal/stellarinterop"
)

func main() {
	if handled, err := capabilityindex.DescribeAdapter(os.Args[1:], "nebu.stellar-ledger-adapter", os.Stdout); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Keep normal SIGINT/SIGTERM handling so a pipe blocked in a read or
	// write cannot prevent process cancellation.
	signal.Ignore(syscall.SIGPIPE)
	if err := run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	format := flag.String("input-format", "", "required input format")
	net := flag.String("network", "", "source network (required)")
	epoch := flag.String("chain-epoch", "", "source epoch (required)")
	start := flag.Uint64("expect-start", 0, "first expected ledger, inclusive")
	end := flag.Uint64("expect-end", 0, "last expected ledger, inclusive")
	record := flag.Int("max-record-bytes", stellarinterop.DefaultRecordBytes, "maximum decoded LCM size")
	input := flag.Int("max-input-bytes", stellarinterop.DefaultInputBytes, "maximum JSON capture size")
	evidence := flag.String("evidence-file", "", "create JSON receipt at this unused path")
	flag.Parse()
	if flag.NArg() != 0 || *format != stellarinterop.LedgerInput || *start > math.MaxUint32 || *end > math.MaxUint32 {
		return fmt.Errorf("require --input-format %s, explicit identity and inclusive ledger range", stellarinterop.LedgerInput)
	}
	sidecar, err := stellarinterop.OpenReceipt(*evidence)
	if err != nil {
		return err
	}
	receipt, runErr := stellarinterop.AdaptLedgers(ctx, os.Stdin, os.Stdout, stellarinterop.LedgerOptions{
		Network: *net, Epoch: *epoch, Start: uint32(*start), End: uint32(*end),
		MaxRecordBytes: *record, MaxInputBytes: *input,
	})
	return errors.Join(runErr, stellarinterop.WriteReceipt(sidecar, receipt))
}
