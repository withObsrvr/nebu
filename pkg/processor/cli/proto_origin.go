// Package cli provides helpers for running processors as standalone CLI tools.
package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/stellar/go-stellar-sdk/network"
	nebuErrors "github.com/withObsrvr/nebu/pkg/errors"
	"github.com/withObsrvr/nebu/pkg/processor"
	"github.com/withObsrvr/nebu/pkg/runtime"
	"github.com/withObsrvr/nebu/pkg/source/rpc"
	"github.com/withObsrvr/nebu/pkg/version"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// ProtoOriginProcessor wraps a protobuf-based origin processor for CLI use.
// The event type T must implement proto.Message.
type ProtoOriginProcessor[T proto.Message] interface {
	processor.Origin
	Out() <-chan T
	Close()
}

// RunProtoOriginCLI creates and executes a CLI for a protobuf-based origin processor.
// This provides a full CLI experience with flags, help text, and all input modes.
// Events are output as JSON using protojson for proper protobuf → JSON conversion.
func RunProtoOriginCLI[T proto.Message](
	config OriginConfig,
	createProcessor func(networkPass string) ProtoOriginProcessor[T],
) {
	runProtoOriginCLI(config, createProcessor, nil)
}

// RunProtoOriginWithCapabilities opts an origin into version 2 descriptions.
// Bare --describe-json keeps the version 1 contract.
func RunProtoOriginWithCapabilities[T proto.Message](
	config OriginConfig,
	createProcessor func(networkPass string) ProtoOriginProcessor[T],
	capabilities OriginCapabilities,
) {
	runProtoOriginCLI(config, createProcessor, &capabilities)
}

func runProtoOriginCLI[T proto.Message](
	config OriginConfig,
	createProcessor func(networkPass string) ProtoOriginProcessor[T],
	capabilities *OriginCapabilities,
) {
	var status *commandStatus
	var (
		rpcURL      string
		startLedger uint32
		endLedger   uint32
		networkPass string
		quietMode   bool
		policyFlag  string
		lastFlag    uint32
	)

	// Build help text
	longHelp := buildOriginLongHelp(config)

	rootCmd := &cobra.Command{
		Use:     config.Name,
		Short:   config.Description,
		Version: config.Version,
		Long:    longHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Resolve the execution policy before any work: it decides
			// whether a ledger nobody could process ends the run, so an
			// unrecognized value must not quietly become best-effort.
			policy, policyErr := resolvePolicy(policyFlag)
			if policyErr != nil {
				return policyErr
			}

			delivery, deliveryErr := readSourceDelivery()
			if deliveryErr != nil {
				return nebuErrors.Usage(deliveryErr)
			}
			if delivery != nil {
				if len(args) != 0 || lastFlag != 0 || os.Getenv("NEBU_LAST") != "" ||
					(startLedger != 0 && startLedger != delivery.From) ||
					(endLedger != 0 && endLedger != delivery.Through) {
					return nebuErrors.Usage(fmt.Errorf("delivery requires RPC input and the assigned ledger range"))
				}
				startLedger, endLedger = delivery.From, delivery.Through
				policy = runtime.PolicyStrict
			}

			last, lastErr := resolveLast(lastFlag)
			if lastErr != nil {
				return lastErr
			}
			if last != 0 && startLedger != 0 {
				return nebuErrors.Usage(fmt.Errorf(
					"--last and --start-ledger are mutually exclusive; --last asks the " +
						"source where the range is"))
			}

			// Check input mode. Resolution order:
			//   1. Positional arg "-"        → explicit stdin
			//   2. Positional arg <path>     → explicit file
			//   3. --start-ledger N (N>0)    → explicit RPC mode
			//   4. stdin is a non-tty pipe   → auto-detect stdin
			//   5. (otherwise — error in validation below)
			//
			// Step 3 must come before step 4: in non-interactive
			// shells (CI, scripts, cron jobs) stdin is often
			// /dev/null, which is non-tty. Without this guard, the
			// auto-detect would override explicit --start-ledger
			// flags and fail with an EOF-decoding-XDR error.
			var inputFile string
			useStdin := false

			if len(args) == 1 {
				if args[0] == "-" {
					useStdin = true
				} else {
					inputFile = args[0]
				}
			} else if startLedger == 0 && last == 0 {
				// No positional arg, no explicit RPC range — try to
				// auto-detect a piped stdin source.
				stat, _ := os.Stdin.Stat()
				if (stat.Mode() & os.ModeCharDevice) == 0 {
					useStdin = true
				}
			}

			// Validate flags
			if useStdin || inputFile != "" {
				if last != 0 {
					return nebuErrors.Usage(fmt.Errorf(
						"--last has no meaning when ledgers come from stdin or a file; " +
							"the range is whatever is piped in"))
				}
			} else {
				if last != 0 {
					resolvedStart, resolvedEnd, err := lastLedgerRange(rpcURL, getAuthHeader(), last)
					if err != nil {
						return err
					}
					startLedger = resolvedStart
					endLedger = resolvedEnd
				}
				if startLedger == 0 {
					return nebuErrors.Usage(fmt.Errorf(
						"--start-ledger or --last is required for RPC mode (or provide input file/stdin)"))
				}
				// endLedger == 0 is valid (unbounded streaming)
			}

			// Create context with cancellation
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			// Handle Ctrl+C
			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
			go func() {
				<-sigCh
				status.cancel()
				if !quietMode {
					fmt.Fprintln(os.Stderr, "\nShutting down...")
				}
				cancel()

				// Force exit after 2 seconds if graceful shutdown fails
				time.Sleep(2 * time.Second)
				if !quietMode {
					fmt.Fprintln(os.Stderr, "Force shutdown after timeout")
				}
				os.Exit(130)
			}()

			// Normalize network passphrase (support "testnet", "mainnet", "pubnet" shortcuts)
			networkPass = normalizeNetworkPassphrase(networkPass)

			// Derive the network from ledger data rather than trusting
			// the flag, so the "network" field states provenance.
			resolver := newNetworkResolver(networkPass)

			// Create processor
			origin := createProcessor(networkPass)

			// Configure protojson marshaler
			marshaler := protojson.MarshalOptions{
				UseProtoNames:   false, // Use JSON names (camelCase)
				EmitUnpopulated: true,  // Emit all fields including zero values
				Indent:          "",    // Compact JSON
			}

			// Start event output goroutine
			eventCount := 0
			done := make(chan error, 1)
			go func() {
				schemaID := config.SchemaID
				if schemaID == "" {
					schemaID = version.GetSchemaVersion(config.Name)
				}
				for ev := range origin.Out() {
					eventCount++

					// Marshal protobuf to JSON
					jsonBytes, err := marshaler.Marshal(ev)
					if err != nil {
						done <- err
						return
					}

					// Prepend the nebu envelope keys to the marshalled
					// payload rather than round-tripping through a map, so
					// the payload's own field order is preserved exactly as
					// protojson emitted it.
					//
					// %q, not %s: these values are interpolated straight into
					// a JSON document, so they must be JSON-escaped. A schema
					// ID or network label containing a quote would otherwise
					// produce an unparseable line.
					prefix := fmt.Sprintf(`{"_schema":%q,"_nebu_version":%q,"network":%q`,
						schemaID, version.Version, resolver.label())

					if len(jsonBytes) > 2 { // payload has fields; splice them in
						// jsonBytes[1:] drops protojson's opening brace and
						// keeps its closing one.
						fmt.Print(prefix + "," + string(jsonBytes[1:]))
					} else {
						// Empty payload ("{}"). Closing the envelope directly
						// avoids the trailing comma that a naive splice
						// produced here, which made the line invalid JSON.
						fmt.Print(prefix + "}")
					}
					fmt.Println()
				}
				done <- nil
			}()

			// Run based on input mode
			var err error
			if useStdin {
				if !quietMode {
					fmt.Fprintln(os.Stderr, "Reading ledgers from stdin...")
				}
				err = processLedgerStream(ctx, origin, os.Stdin, status, 0, resolver, policy)
			} else if inputFile != "" {
				if !quietMode {
					fmt.Fprintf(os.Stderr, "Reading ledgers from %s...\n", inputFile)
				}
				err = processLedgerFile(ctx, origin, inputFile, status, 0, resolver, policy)
			} else {
				if !quietMode {
					if endLedger == 0 {
						fmt.Fprintf(os.Stderr, "Streaming ledgers from %d (unbounded)...\n", startLedger)
					} else {
						fmt.Fprintf(os.Stderr, "Processing ledgers %d to %d...\n", startLedger, endLedger)
					}
				}
				// Get auth header from environment
				authHeader := getAuthHeader()
				hooks := withStructuredStatusHook(config.Hooks, status, endLedger)
				if delivery != nil {
					hooks = append(append([]runtime.Hooks(nil), hooks...), delivery.coverageHook())
				}
				err = processFromRPCProto[T](ctx, origin, rpcURL, startLedger, endLedger, authHeader, hooks, resolver, policy)
			}

			if err != nil && err != context.Canceled {
				return err
			}

			// Close origin to signal completion to the output goroutine
			origin.Close()

			// Wait for events to finish outputting
			if err := <-done; err != nil {
				return err
			}

			if delivery != nil {
				if err != nil {
					return err
				}
				if err := ctx.Err(); err != nil {
					return err
				}
				if err := delivery.publish(); err != nil {
					return err
				}
			}

			if !quietMode {
				fmt.Fprintf(os.Stderr, "Processed %d events\n", eventCount)
			}
			return err
		},
	}

	rootCmd.Flags().StringVar(&rpcURL, "rpc-url", "https://archive-rpc.lightsail.network", "Stellar RPC endpoint")
	rootCmd.Flags().Uint32Var(&startLedger, "start-ledger", 0, "Start ledger sequence")
	rootCmd.Flags().Uint32Var(&endLedger, "end-ledger", 0, "End ledger sequence (0 for unbounded)")
	rootCmd.Flags().StringVar(&networkPass, "network", network.PublicNetworkPassphrase, "Network passphrase")
	rootCmd.Flags().BoolVarP(&quietMode, "quiet", "q", false, "Suppress non-error output")
	registerPolicyFlag(rootCmd, &policyFlag)
	registerLastFlag(rootCmd, &lastFlag)
	status = attachProgramStatus(rootCmd, config.Name, &quietMode)
	rootCmd.Flags().Bool(describeFlagName, false, "Emit machine-readable describe envelope to stdout and exit")

	// Short-circuit into the describe-json protocol before cobra
	// validates required flags. --describe-json must work even when
	// mandatory processor flags are missing.
	description := buildOriginEnvelope(rootCmd, config, descriptorOf[T]())
	if capabilities != nil {
		rootCmd.Flags().String("manifest-version", "", "Select describe manifest version 1 or 2 (requires --describe-json)")
		described, err := describeOriginCapabilities(os.Stdout, os.Args[1:], isDescribeJSONRequested(), description, *capabilities)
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

func processFromRPCProto[T proto.Message](ctx context.Context, origin ProtoOriginProcessor[T], rpcURL string, start, end uint32, authHeader string, hooks []runtime.Hooks, resolver *networkResolver, policy runtime.Policy) error {
	// Create RPC source with optional auth headers
	var src *rpc.LedgerSource
	var err error

	if authHeader != "" {
		headers := map[string]string{"Authorization": authHeader}
		src, err = rpc.NewLedgerSourceWithHeaders(rpcURL, headers)
	} else {
		src, err = rpc.NewLedgerSource(rpcURL)
	}

	if err != nil {
		return fmt.Errorf("failed to create RPC source: %w", err)
	}
	defer src.Close()

	hooks = withCoverageHook(withNetworkResolverHook(hooks, resolver))
	rt := runtime.NewRuntime()
	rt.SetPolicy(policy)
	attachHooks(rt, hooks)
	return rt.RunOrigin(ctx, src, origin, start, end)
}
