package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	nebuErrors "github.com/withObsrvr/nebu/pkg/errors"
	"github.com/withObsrvr/nebu/pkg/processor"
	"github.com/withObsrvr/nebu/pkg/processor/jsonschema"
	"google.golang.org/protobuf/proto"
)

// OriginCapabilities supplies processor-specific declarations for an opt-in
// proto origin. The builder derives transport and flags from the shared CLI.
type OriginCapabilities struct {
	Owner       string
	Tags        []string
	State       string
	MayEmitZero bool
	Limitations []string
	Fields      map[string]string
	Evidence    []string
}

// NDJSONCapabilities describes a typed pass-through transform or a terminal
// sink. Its schema describes complete NDJSON records, including wire metadata.
type NDJSONCapabilities struct {
	Owner       string
	Tags        []string
	Schema      map[string]any
	Fields      map[string]string
	Limitations []string
	// DestinationFlag names the file destination on a terminal sink.
	DestinationFlag string
	Evidence        []string
}

type capabilityManifest struct {
	ManifestVersion int                    `json:"manifest_version"`
	ID              string                 `json:"id"`
	Name            string                 `json:"name"`
	Release         string                 `json:"release"`
	Kind            string                 `json:"kind"`
	Description     string                 `json:"description"`
	Owner           string                 `json:"owner"`
	Capabilities    []string               `json:"capabilities"`
	Inputs          []capabilityPort       `json:"inputs"`
	Outputs         []capabilityPort       `json:"outputs"`
	Flags           []capabilityFlag       `json:"flags"`
	Execution       capabilityRun          `json:"execution"`
	Effects         []capabilityEffect     `json:"effects"`
	Requirements    capabilityRequirements `json:"requirements"`
	Limitations     []string               `json:"limitations"`
	Evidence        []string               `json:"conformance_refs,omitempty"`
}

type capabilityPort struct {
	Port             string            `json:"port"`
	Schema           string            `json:"schema"`
	Transport        string            `json:"transport"`
	Framing          string            `json:"framing"`
	Cardinality      string            `json:"cardinality"`
	SchemaDigest     *string           `json:"schema_digest"`
	SchemaDefinition map[string]any    `json:"schema_definition,omitempty"`
	Requires         []string          `json:"requires,omitempty"`
	Fields           map[string]string `json:"field_semantics,omitempty"`
	SchemaMapping    string            `json:"schema_mapping,omitempty"`
}

type capabilityFlag struct {
	Name         string   `json:"name"`
	ValueType    string   `json:"value_type"`
	Required     bool     `json:"required"`
	Description  string   `json:"description"`
	RequiredWhen string   `json:"required_when,omitempty"`
	Enum         []string `json:"enum,omitempty"`
	Conflicts    []string `json:"conflicts,omitempty"`
	Default      *string  `json:"default,omitempty"`
	Environment  string   `json:"environment,omitempty"`
}

type capabilityRun struct {
	Modes         []string `json:"modes"`
	Determinism   string   `json:"determinism"`
	Conditions    []string `json:"determinism_conditions"`
	Ordering      string   `json:"ordering"`
	State         string   `json:"state"`
	MayEmitZero   bool     `json:"may_emit_zero"`
	MaxRecordSize *int     `json:"max_record_bytes"`
	Commit        string   `json:"commit,omitempty"`
	Cancellation  string   `json:"cancellation"`
	Retry         string   `json:"retry"`
}

type capabilityEffect struct {
	Kind            string `json:"kind"`
	When            string `json:"when"`
	DestinationFlag string `json:"destination_flag,omitempty"`
}

type capabilityRequirements struct {
	Protocol string   `json:"protocol"`
	SDK      string   `json:"sdk"`
	Runtime  string   `json:"runtime"`
	Identity []string `json:"identity"`
}

// describeCapabilities registers the opt-in selector after the v1 envelope
// has been collected. Its caller has not run any execution hooks.
func describeCapabilities(cmd *cobra.Command, w io.Writer, args []string, describe bool, build func([]processor.DescribeFlag) (capabilityManifest, error)) (bool, error) {
	cmd.Flags().String("manifest-version", "", "Select describe manifest version 1 or 2 (requires --describe-json)")
	version, found := manifestVersionArg(args)
	if !found {
		return false, nil
	}
	if !describe || (version != "1" && version != "2") {
		return false, nebuErrors.Usage(fmt.Errorf("--manifest-version requires --describe-json and a supported version (1 or 2)"))
	}
	if version == "1" {
		return false, nil
	}

	manifest, err := build(collectFlagInfo(cmd))
	if err != nil {
		return false, err
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return true, encoder.Encode(manifest)
}

func manifestVersionArg(args []string) (string, bool) {
	version := ""
	found := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if arg == "--manifest-version" || strings.HasPrefix(arg, "--manifest-version=") {
			if found {
				return "", true
			}
			found = true
			if arg == "--manifest-version" {
				if i+1 == len(args) {
					return "", true
				}
				i++
				version = args[i]
			} else {
				version = strings.TrimPrefix(arg, "--manifest-version=")
			}
		}
	}
	return version, found
}

func buildOriginCapabilities(v1 processor.DescribeEnvelope, flags []processor.DescribeFlag, declared OriginCapabilities) (capabilityManifest, error) {
	if v1.Schema.ID == "" || len(v1.Schema.Output) == 0 || v1.Version == "" || declared.Owner == "" ||
		len(declared.Tags) == 0 || len(declared.Limitations) == 0 || declared.State == "" {
		return capabilityManifest{}, fmt.Errorf("origin requires a version, output schema, owner, capabilities, state, and limitations for manifest v2")
	}
	// Keep the proto schema references at the root. Draft 2020-12 applies
	// sibling constraints alongside $ref, so the wire metadata is validated
	// in addition to the generated protobuf payload.
	wire := originWireSchema(v1, declared.Fields)
	output, err := ndjsonPort("stdout", v1.Schema.ID, wire, declared.Fields)
	if err != nil {
		return capabilityManifest{}, err
	}
	return capabilityManifest{
		ManifestVersion: 2,
		ID:              "nebu." + v1.Name, Name: v1.Name, Release: v1.Version, Kind: v1.Type,
		Description: v1.Description, Owner: declared.Owner, Capabilities: declared.Tags,
		Inputs: []capabilityPort{{
			Port: "stdin", Schema: "stellar.ledger_close_meta.v1", Transport: "binary_xdr",
			Framing: "stellar.lcm.concatenated-xdr.v1", Cardinality: "stream",
			Requires: []string{"full_ledger_metadata", "network_identity"},
		}},
		Outputs: []capabilityPort{output},
		Flags:   capabilityFlags(flags, true),
		Execution: capabilityRun{
			Modes: []string{"bounded", "follow", "stdin", "file"}, Determinism: "conditional",
			Conditions: []string{"same_ordered_input", "same_config", "same_processor_and_sdk_build"},
			Ordering:   "source_order", State: declared.State, MayEmitZero: declared.MayEmitZero,
			Cancellation: "sigint_or_sigterm", Retry: "replay_requires_reproducible_input",
		},
		Effects: []capabilityEffect{
			{Kind: "network_read", When: "direct_rpc"},
			{Kind: "local_read", When: "input_file"},
			{Kind: "stdout_write", When: "execution"},
			{Kind: "local_write", When: "status_file_or_flowctl_delivery_receipt_configured"},
		},
		Requirements: capabilityRequirements{
			Protocol: "unknown", SDK: linkedStellarSDKVersion(), Runtime: "unknown",
			Identity: []string{"network_id", "chain_epoch"},
		},
		Limitations: declared.Limitations, Evidence: declared.Evidence,
	}, nil
}

func capabilityFlags(declared []processor.DescribeFlag, origin bool) []capabilityFlag {
	flags := make([]capabilityFlag, 0, len(declared))
	for _, flag := range declared {
		if flag.Name == "manifest-version" {
			continue
		}
		// Cobra defaults can be derived from the current environment.
		entry := capabilityFlag{Name: "--" + flag.Name, ValueType: flag.Type, Required: flag.Required, Description: flag.Description}
		switch flag.Name {
		case "quiet", "max-record-bytes", "min-ledger", "end-ledger":
			entry.Default = &flag.Default
		case "start-ledger":
			if origin {
				entry.Default = &flag.Default
				entry.RequiredWhen = "direct_rpc_without_last"
				entry.Conflicts = []string{"--last"}
			}
		case "last":
			if origin {
				entry.Conflicts = []string{"--start-ledger"}
				entry.Environment = "NEBU_LAST"
			}
		case "on-ledger-error":
			if origin {
				entry.Enum = []string{"best-effort", "strict"}
				entry.Environment = "NEBU_ON_LEDGER_ERROR"
			}
		case "status-file":
			entry.Environment = "NEBU_STATUS_FILE"
		case "program-status":
			entry.Environment = "NEBU_PROGRAM_STATUS"
			entry.Enum = []string{"auto", "always", "never"}
		}
		flags = append(flags, entry)
	}
	return flags
}

func ndjsonPort(port, schema string, definition map[string]any, fields map[string]string) (capabilityPort, error) {
	canonical, err := json.Marshal(definition)
	if err != nil {
		return capabilityPort{}, fmt.Errorf("encode %s schema: %w", port, err)
	}
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(canonical))
	return capabilityPort{Port: port, Schema: schema, Transport: "ndjson", Framing: "json.object-per-line.v1",
		Cardinality: "stream", SchemaDefinition: definition, SchemaDigest: &digest, Fields: fields}, nil
}

func buildNDJSONCapabilities(v1 processor.DescribeEnvelope, flags []processor.DescribeFlag, declared NDJSONCapabilities, limit int) (capabilityManifest, error) {
	if v1.Schema.ID == "" || v1.Version == "" || declared.Owner == "" ||
		len(declared.Schema) == 0 || len(declared.Tags) == 0 || len(declared.Limitations) == 0 {
		return capabilityManifest{}, fmt.Errorf("NDJSON processor requires a release, input schema, owner, capabilities and limitations for manifest v2")
	}
	input, err := ndjsonPort("stdin", v1.Schema.ID, declared.Schema, declared.Fields)
	if err != nil {
		return capabilityManifest{}, err
	}
	manifest := capabilityManifest{
		ManifestVersion: 2, ID: "nebu." + v1.Name, Name: v1.Name, Release: v1.Version, Kind: v1.Type,
		Description: v1.Description, Owner: declared.Owner, Capabilities: declared.Tags,
		Inputs: []capabilityPort{input}, Outputs: []capabilityPort{}, Flags: capabilityFlags(flags, false),
		Execution: capabilityRun{Modes: []string{"stdin"}, Determinism: "conditional",
			Conditions: []string{"same_ordered_input", "same_config", "same_processor_build"},
			Ordering:   "source_order", State: "stateless_per_record", MayEmitZero: true, MaxRecordSize: &limit, Cancellation: "sigint_or_sigterm", Retry: "replay_requires_reproducible_input"},
		Effects:      []capabilityEffect{{Kind: "local_write", When: "status_file_configured"}},
		Requirements: capabilityRequirements{Protocol: "unknown", SDK: linkedStellarSDKVersion(), Runtime: "unknown", Identity: []string{}},
		Limitations:  declared.Limitations, Evidence: declared.Evidence,
	}
	if v1.Type == "transform" {
		output := input
		output.Port = "stdout"
		output.SchemaMapping = "same_as_input"
		manifest.Outputs = append(manifest.Outputs, output)
		manifest.Effects = append(manifest.Effects, capabilityEffect{Kind: "stdout_write", When: "execution"})
	} else {
		if declared.DestinationFlag == "" {
			return capabilityManifest{}, fmt.Errorf("file sink requires a destination flag for manifest v2")
		}
		manifest.Execution.Commit = "file_close_on_completion"
		manifest.Execution.Retry = "new_output_path_required"
		manifest.Effects = append(manifest.Effects, capabilityEffect{
			Kind: "local_write", When: "accepted_record", DestinationFlag: declared.DestinationFlag,
		})
	}
	return manifest, nil
}

// ProtoOriginOutputSchema describes the JSON wire output of a proto origin,
// with its generated payload schema and the shared envelope properties.
func ProtoOriginOutputSchema(id string, message proto.Message, requiredFields map[string]string) map[string]any {
	return originWireSchema(processor.DescribeEnvelope{Schema: processor.DescribeSchema{
		ID: id, Output: jsonschema.FromMessage(message),
	}}, requiredFields)
}

func originWireSchema(v1 processor.DescribeEnvelope, requiredFields map[string]string) map[string]any {
	wire := make(map[string]any, len(v1.Schema.Output)+3)
	for k, v := range v1.Schema.Output {
		wire[k] = v
	}
	wire["type"] = "object"
	properties := map[string]any{
		"_schema":       map[string]any{"const": v1.Schema.ID},
		"_nebu_version": map[string]any{"type": "string"},
		"network":       map[string]any{"type": "string"},
	}
	// The generated descriptor labels uint32s with a format. Also give
	// validators numeric bounds because format can be annotation-only.
	if ref, ok := wire["$ref"].(string); ok {
		defs, _ := wire["$defs"].(map[string]map[string]any)
		definition := defs[strings.TrimPrefix(ref, "#/$defs/")]
		sourceFields, _ := definition["properties"].(map[string]any)
		for field := range requiredFields {
			if property, ok := sourceFields[field].(map[string]any); ok && property["format"] == "uint32" {
				properties[field] = map[string]any{"minimum": 0, "maximum": math.MaxUint32}
			}
		}
	}
	wire["properties"] = properties
	wire["required"] = append([]string{"_schema", "_nebu_version", "network"}, slices.Sorted(maps.Keys(requiredFields))...)
	return wire
}

func linkedStellarSDKVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/stellar/go-stellar-sdk" && dep.Replace == nil && dep.Version != "" {
				return dep.Version
			}
		}
	}
	return "unknown"
}
