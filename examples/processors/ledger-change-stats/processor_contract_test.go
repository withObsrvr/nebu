package ledger_change_stats

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/stretchr/testify/require"
)

func TestProcessorContracts(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "ledger-change-stats")
	build := exec.Command("go", "build", "-o", binary, "./cmd/ledger-change-stats")
	output, err := build.CombinedOutput()
	require.NoError(t, err, "%s", output)

	run := func(input []byte, env []string, args ...string) ([]byte, []byte, error) {
		cmd := exec.Command(binary, args...)
		cmd.Env = append([]string{"TERM=dumb"}, env...)
		cmd.Stdin = bytes.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		return out, stderr.Bytes(), err
	}

	v1, err := os.ReadFile("testdata/describe-v1.json")
	require.NoError(t, err)
	for _, args := range [][]string{{"--describe-json"}, {"--manifest-version=1", "--describe-json"}} {
		got, stderr, err := run(nil, nil, args...)
		require.NoError(t, err, "%s", stderr)
		require.Empty(t, stderr)
		require.Equal(t, v1, got)
	}

	for _, args := range [][]string{
		{"--describe-json", "--manifest-version=99"},
		{"--describe-json", "--manifest-version"},
		{"--describe-json", "--manifest-version=2", "--manifest-version=1"},
		{"--manifest-version", "2"},
	} {
		out, _, err := run(nil, nil, args...)
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit)
		require.Equal(t, 2, exit.ExitCode())
		require.Empty(t, out)
	}

	status := filepath.Join(dir, "not-created.ndjson")
	got, stderr, err := run(nil, []string{
		"NEBU_STATUS_FILE=" + status, "NEBU_RPC_AUTH=fixture-only",
	}, "--manifest-version", "2", "--describe-json")
	require.NoError(t, err, "%s", stderr)
	require.Empty(t, stderr)
	require.NoFileExists(t, status)
	golden, err := os.ReadFile("testdata/describe-v2.json")
	require.NoError(t, err)
	require.Equal(t, golden, got)

	var doc map[string]any
	require.NoError(t, json.Unmarshal(got, &doc))
	formalSchema, err := os.ReadFile("../../../docs/schemas/processor-capability-v2.schema.json")
	require.NoError(t, err)
	manifestSchema := loadContractSchema(t, formalSchema)
	require.NoError(t, manifestSchema.Validate(doc))

	port := doc["outputs"].([]any)[0].(map[string]any)
	canonical, err := json.Marshal(port["schema_definition"])
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)), port["schema_digest"])
	wireSchema := loadContractSchema(t, canonical)
	delete(doc["inputs"].([]any)[0].(map[string]any), "framing")
	require.Error(t, manifestSchema.Validate(doc))

	var source bytes.Buffer
	for _, sequence := range []xdr.Uint32{100, 101} {
		ledger := xdr.LedgerCloseMeta{V: 0, V0: &xdr.LedgerCloseMetaV0{
			LedgerHeader: xdr.LedgerHeaderHistoryEntry{Header: xdr.LedgerHeader{LedgerSeq: sequence}},
		}}
		_, err := xdr.Marshal(&source, ledger)
		require.NoError(t, err)
	}
	full, stderr, err := run(source.Bytes(), nil, "--quiet", "-")
	require.NoError(t, err, "%s", stderr)
	require.Empty(t, stderr)
	records := bytes.Split(bytes.TrimSuffix(full, []byte("\n")), []byte("\n"))
	require.Len(t, records, 2)
	for i, line := range records {
		var event map[string]any
		require.NoError(t, json.Unmarshal(line, &event))
		require.NoError(t, wireSchema.Validate(event))
		require.Equal(t, float64(100+i), event["ledgerSequence"])
		require.Equal(t, float64(0), event["ledgerEntriesCreated"])
		delete(event, "_schema")
		require.Error(t, wireSchema.Validate(event))
	}

	_, stderr, err = run(source.Bytes()[:source.Len()-8], nil, "--quiet", "--status-file", status, "-")
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 1, exit.ExitCode())
	require.Contains(t, string(stderr), "ledger 2")
	updates, err := os.ReadFile(status)
	require.NoError(t, err)
	require.Contains(t, string(updates), `"diagnostic_code":"TRUNCATED_STREAM"`)
	require.NotContains(t, string(updates), "Failed to decode XDR")
}

func loadContractSchema(t *testing.T, data []byte) *jsonschema.Resolved {
	t.Helper()
	var schema jsonschema.Schema
	require.NoError(t, json.Unmarshal(data, &schema))
	resolved, err := schema.Resolve(nil)
	require.NoError(t, err)
	return resolved
}
