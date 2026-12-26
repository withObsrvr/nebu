package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	nebuErrors "github.com/withObsrvr/nebu/pkg/errors"
	"github.com/withObsrvr/nebu/pkg/processor"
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
}

type capabilityFlag struct {
	Name         string   `json:"name"`
	ValueType    string   `json:"value_type"`
	Required     bool     `json:"required"`
	Description  string   `json:"description"`
	RequiredWhen string   `json:"required_when,omitempty"`
	Enum         []string `json:"enum,omitempty"`
	Conflicts    []string `json:"conflicts,omitempty"`
}

type capabilityRun struct {
	Modes         []string `json:"modes"`
	Determinism   string   `json:"determinism"`
	Conditions    []string `json:"determinism_conditions"`
	Ordering      string   `json:"ordering"`
	State         string   `json:"state"`
	MayEmitZero   bool     `json:"may_emit_zero"`
	MaxRecordSize *int     `json:"max_record_bytes"`
}

type capabilityEffect struct {
	Kind string `json:"kind"`
	When string `json:"when"`
}

type capabilityRequirements struct {
	Protocol string   `json:"protocol"`
	SDK      string   `json:"sdk"`
	Runtime  string   `json:"runtime"`
	Identity []string `json:"identity"`
}

func describeOriginCapabilities(w io.Writer, args []string, describe bool, v1 processor.DescribeEnvelope, declared OriginCapabilities) (bool, error) {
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

	manifest, err := buildOriginCapabilities(v1, declared)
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

func buildOriginCapabilities(v1 processor.DescribeEnvelope, declared OriginCapabilities) (capabilityManifest, error) {
	if v1.Schema.ID == "" || len(v1.Schema.Output) == 0 || v1.Version == "" || declared.Owner == "" ||
		len(declared.Tags) == 0 || len(declared.Limitations) == 0 || declared.State == "" {
		return capabilityManifest{}, fmt.Errorf("origin requires a version, output schema, owner, capabilities, state, and limitations for manifest v2")
	}
	// Keep the proto schema references at the root. Draft 2020-12 applies
	// sibling constraints alongside $ref, so the wire metadata is validated
	// in addition to the generated protobuf payload.
	wire := originWireSchema(v1)
	canonical, err := json.Marshal(wire)
	if err != nil {
		return capabilityManifest{}, fmt.Errorf("encode output schema: %w", err)
	}
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(canonical))

	flags := make([]capabilityFlag, 0, len(v1.Flags))
	for _, flag := range v1.Flags {
		// DescribeFlag.Default may come from the current environment. The
		// versioned manifest should be reproducible and contain no secrets.
		entry := capabilityFlag{
			Name: "--" + flag.Name, ValueType: flag.Type,
			Required: flag.Required, Description: flag.Description,
		}
		switch flag.Name {
		case "start-ledger":
			entry.RequiredWhen = "direct_rpc_without_last"
			entry.Conflicts = []string{"--last"}
		case "last":
			entry.Conflicts = []string{"--start-ledger"}
		case "on-ledger-error":
			entry.Enum = []string{"best-effort", "strict"}
		case "program-status":
			entry.Enum = []string{"auto", "always", "never"}
		}
		flags = append(flags, entry)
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
		Outputs: []capabilityPort{{
			Port: "stdout", Schema: v1.Schema.ID, Transport: "ndjson",
			Framing: "json.object-per-line.v1", Cardinality: "stream",
			SchemaDigest: &digest, SchemaDefinition: wire, Fields: declared.Fields,
		}},
		Flags: flags,
		Execution: capabilityRun{
			Modes: []string{"bounded", "follow", "stdin", "file"}, Determinism: "conditional",
			Conditions: []string{"same_ordered_input", "same_config", "same_processor_and_sdk_build"},
			Ordering:   "source_order", State: declared.State, MayEmitZero: declared.MayEmitZero,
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
		Limitations: declared.Limitations,
	}, nil
}

func originWireSchema(v1 processor.DescribeEnvelope) map[string]any {
	wire := make(map[string]any, len(v1.Schema.Output)+3)
	for k, v := range v1.Schema.Output {
		wire[k] = v
	}
	wire["type"] = "object"
	wire["properties"] = map[string]any{
		"_schema":       map[string]any{"const": v1.Schema.ID},
		"_nebu_version": map[string]any{"type": "string"},
		"network":       map[string]any{"type": "string"},
	}
	wire["required"] = []string{"_schema", "_nebu_version", "network"}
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
