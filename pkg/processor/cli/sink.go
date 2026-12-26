package cli

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	nebuErrors "github.com/withObsrvr/nebu/pkg/errors"
	"github.com/withObsrvr/nebu/pkg/processor"
	"google.golang.org/protobuf/proto"
)

// SinkConfig holds configuration for running a sink processor as a CLI tool.
type SinkConfig struct {
	Name        string
	Description string
	Version     string

	// SchemaID is the canonical identifier for the events this
	// sink consumes (e.g., "nebu.token_transfer.v1"). Surfaced
	// verbatim in --describe-json output. Optional.
	SchemaID string

	// InputType is a zero-value instance of the protobuf message
	// type this sink accepts as input. When set, a JSON Schema is
	// generated from its descriptor and published in the describe
	// envelope's schema.input field. Optional: sinks that accept any
	// JSON shape (like json-file-sink) should leave this nil.
	InputType proto.Message

	// Optional rich help configuration
	Help *HelpConfig
}

// SinkFunc is a function that processes an event and produces a side effect.
// Returns an error if processing fails.
type SinkFunc func(event map[string]interface{}) error

// RunSinkCLI creates and executes a CLI for a sink processor.
// Sink processors read JSON events from stdin and produce side effects (write to DB, files, etc).
func RunSinkCLI(config SinkConfig, sinkFunc SinkFunc, flags func(*cobra.Command)) {
	runSinkCLI(config, sinkFunc, flags, nil, nil)
}

// RunSinkWithCapabilities runs a typed terminal file sink. A rejected record
// or callback error fails the run, even if earlier records were written.
func RunSinkWithCapabilities(config SinkConfig, sinkFunc SinkFunc, flags func(*cobra.Command), capabilities NDJSONCapabilities, closeOutput func() error) {
	runSinkCLI(config, sinkFunc, flags, &capabilities, closeOutput)
}

const legacySinkRecordLimit = 10 * 1024 * 1024

func runSinkCLI(config SinkConfig, sinkFunc SinkFunc, flags func(*cobra.Command), capabilities *NDJSONCapabilities, closeOutput func() error) {
	var quietMode bool
	var recordLimit int
	var status *commandStatus

	// Build help text
	longHelp := buildSinkLongHelp(config)

	rootCmd := &cobra.Command{
		Use:     config.Name,
		Short:   config.Description,
		Version: config.Version,
		Long:    longHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateRecordLimit(recordLimit); err != nil {
				return err
			}
			err := runSink(sinkFunc, quietMode, status, recordLimit, capabilities != nil)
			if closeOutput != nil {
				err = errors.Join(err, nebuErrors.WithDiagnostic(closeOutput(), nebuErrors.OutputWriteFailed))
			}
			return err
		},
	}

	rootCmd.Flags().BoolVarP(&quietMode, "quiet", "q", false, "Suppress non-error output")
	status = attachProgramStatus(rootCmd, config.Name, &quietMode)
	rootCmd.Flags().Bool(describeFlagName, false, "Emit machine-readable describe envelope to stdout and exit")

	// Allow the sink to add custom flags
	if flags != nil {
		flags(rootCmd)
	}

	// Short-circuit into the describe-json protocol before cobra
	// validates required flags. --describe-json must work even when
	// mandatory processor flags are missing.
	description := buildSinkEnvelope(rootCmd, config)
	if capabilities != nil {
		status.destinationFlag = strings.TrimPrefix(capabilities.DestinationFlag, "--")
		addRecordLimit(rootCmd, &recordLimit, legacySinkRecordLimit, "Maximum bytes per input JSON record (0 uses the legacy scanner limit)")
		described, err := describeCapabilities(rootCmd, os.Stdout, os.Args[1:], isDescribeJSONRequested(), func(flags []processor.DescribeFlag) (capabilityManifest, error) {
			return buildNDJSONCapabilities(description, flags, *capabilities, recordLimit)
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(nebuErrors.ExitCode(err))
		}
		if described {
			os.Exit(0)
		}
	}
	emitDescribeIfRequested(description)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(nebuErrors.ExitCode(err))
	}
}

func runSink(sinkFunc SinkFunc, quietMode bool, status *commandStatus, limit int, strict bool) error {
	// Handle Ctrl+C
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		status.cancel()
		if !quietMode {
			fmt.Fprintln(os.Stderr, "\nShutting down...")
		}
		os.Exit(130)
	}()

	if !quietMode {
		fmt.Fprintln(os.Stderr, "Reading events from stdin...")
	}

	scanner := ndjsonScanner(os.Stdin, legacySinkRecordLimit, limit)
	eventCount := 0

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		// Parse input event
		var event map[string]interface{}
		if err := decodeNDJSON(line, &event, strict); err != nil {
			if strict {
				return nebuErrors.WithDiagnostic(err, nebuErrors.InvalidRecord)
			}
			if !quietMode {
				fmt.Fprintf(os.Stderr, "Warning: failed to parse JSON: %v\n", err)
			}
			continue
		}

		// Process the event. Per-event failures are logged as warnings
		// and the loop continues (streams-never-throw). Genuinely fatal
		// conditions must be handled by the sinkFunc itself — either
		// return a non-nil error (which is logged as a warning and the
		// loop continues), or call os.Exit / panic directly for
		// unrecoverable failures. The SinkFunc signature does not
		// accept a context; sinks that need cancellation should wire
		// their own via package-level variables or closure capture.
		if err := sinkFunc(event); err != nil {
			if strict {
				return err
			}
			if !quietMode {
				fmt.Fprintf(os.Stderr, "[sink] warning: failed to process event: %v\n", err)
			}
			continue
		}

		eventCount++
		if err := status.eventProgress(uint64(eventCount)); err != nil {
			return err
		}

		if !quietMode && eventCount%1000 == 0 {
			fmt.Fprintf(os.Stderr, "Processed %d events...\n", eventCount)
		}
	}

	if err := scanner.Err(); err != nil {
		return ndjsonReadError(err)
	}

	if !quietMode {
		fmt.Fprintf(os.Stderr, "Processed %d events\n", eventCount)
	}

	return nil
}
