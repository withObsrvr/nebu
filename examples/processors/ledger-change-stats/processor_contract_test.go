package ledger_change_stats

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/stretchr/testify/require"
	"github.com/withObsrvr/nebu/examples/processors/ledger-change-stats/record"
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

// Build all three real programs together so the tests exercise flags, signal
// handling and the stdout channel as seen by the shell.
func TestReferencePipeline(t *testing.T) {
	dir := t.TempDir()
	build := exec.Command("go", "build", "-o", dir+string(os.PathSeparator), "./cmd/...")
	output, err := build.CombinedOutput()
	require.NoError(t, err, "%s", output)
	// Register executable sources as test cache inputs. The shared record
	// package also links the CLI helpers into this test binary.
	for _, name := range []string{"stats", "filter", "file"} {
		_, err := os.ReadFile(filepath.Join("cmd", "ledger-change-"+name, "main.go"))
		require.NoError(t, err)
	}
	reference := func(name string) string { return filepath.Join(dir, "ledger-change-"+name) }
	run := func(name string, input []byte, args ...string) ([]byte, []byte, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, reference(name), args...)
		cmd.Env = []string{"TERM=dumb", "NEBU_RPC_AUTH=fixture-only"}
		cmd.Stdin = bytes.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		return out, stderr.Bytes(), err
	}
	manifestJSON, err := os.ReadFile("../../../docs/schemas/processor-capability-v2.schema.json")
	require.NoError(t, err)
	manifestSchema := loadContractSchema(t, manifestJSON)
	expectedDigest := ""
	for _, name := range []string{"stats", "filter", "file"} {
		prefix := ""
		if name != "stats" {
			prefix = name + "-"
		}
		for _, version := range []string{"1", "2"} {
			want, err := os.ReadFile("testdata/" + prefix + "describe-v" + version + ".json")
			require.NoError(t, err)
			got, stderr, err := run(name, nil, "--describe-json", "--manifest-version="+version)
			require.NoError(t, err, "%s", stderr)
			require.Empty(t, stderr)
			require.Equal(t, want, got)
			if version == "1" {
				bare, stderr, err := run(name, nil, "--describe-json")
				require.NoError(t, err, "%s", stderr)
				require.Equal(t, got, bare)
				continue
			}
			var doc map[string]any
			require.NoError(t, json.Unmarshal(got, &doc))
			require.NoError(t, manifestSchema.Validate(doc))
			require.NotContains(t, string(got), "fixture-only")
			for _, direction := range []string{"inputs", "outputs"} {
				ports := doc[direction].([]any)
				if name == "file" && direction == "outputs" {
					require.Empty(t, ports)
					continue
				}
				port := ports[0].(map[string]any)
				if port["transport"] != "ndjson" {
					continue
				}
				if expectedDigest == "" {
					expectedDigest = port["schema_digest"].(string)
				}
				require.Equal(t, expectedDigest, port["schema_digest"])
			}
		}
	}

	xdrBytes := referenceLedgers(t, 100, 101)
	origin, stderr, err := run("stats", xdrBytes, "--program-status=always", "-")
	require.NoError(t, err, "%s", stderr)
	require.Contains(t, string(stderr), "\x1b")
	require.NotContains(t, string(origin), "\x1b")
	lines := bytes.Split(bytes.TrimSuffix(origin, []byte("\n")), []byte("\n"))
	require.Len(t, lines, 2)
	firstRecord := append(bytes.Clone(lines[0]), '\n')
	secondRecord := append(bytes.Clone(lines[1]), '\n')
	filtered, stderr, err := run("filter", origin, "--min-ledger", "101")
	require.NoError(t, err, "%s", stderr)
	var want map[string]any
	require.NoError(t, json.Unmarshal(secondRecord, &want))
	var kept map[string]any
	require.NoError(t, json.Unmarshal(filtered, &kept))
	require.Equal(t, want, kept)
	require.Equal(t, float64(101), kept["ledgerSequence"])
	require.Equal(t, record.SchemaID, kept["_schema"])

	path := filepath.Join(dir, "result.ndjson")
	stdout, stderr, err := run("file", filtered, "--out", path)
	require.NoError(t, err, "%s", stderr)
	require.Empty(t, stdout)
	persisted, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, filtered, persisted)

	t.Run("structured errors", func(t *testing.T) {
		for _, tc := range []struct {
			name, code string
			input      []byte
			args       []string
		}{
			{"filter", "INPUT_SCHEMA_MISMATCH", []byte("{\"_schema\":\"fixture-private-schema\"}\n"), nil},
			{"filter", "INVALID_RECORD", []byte("{\"fixture-private-value\":invalid}\n"), nil},
			{"filter", "RESOURCE_LIMIT", firstRecord, []string{"--max-record-bytes", fmt.Sprint(len(firstRecord) - 2)}},
			{"file", "OUTPUT_WRITE_FAILED", filtered, []string{"--out", path}},
			{"stats", "RESOURCE_LIMIT", xdrBytes, []string{"--max-record-bytes", "4", "-"}},
		} {
			status := filepath.Join(t.TempDir(), "error.ndjson")
			args := append([]string{"--status-file", status}, tc.args...)
			stdout, _, err := run(tc.name, tc.input, args...)
			requireExitCode(t, err, 1)
			require.Empty(t, stdout)
			data := requireTerminal(t, status, "failed", tc.code)
			require.NotContains(t, string(data), "fixture-private")
		}
		stillThere, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, persisted, stillThere)
	})

	t.Run("exact and large record limits", func(t *testing.T) {
		max := fmt.Sprint(len(firstRecord) - 1)
		out, stderr, err := run("filter", bytes.ReplaceAll(firstRecord, []byte("\n"), []byte("\r\n")), "--max-record-bytes", max)
		require.NoError(t, err, "%s", stderr)
		require.NotEmpty(t, out)
		large := append(bytes.Clone(firstRecord[:len(firstRecord)-2]), []byte(",\"note\":\""+strings.Repeat("x", 80<<10)+"\"}\n")...)
		out, stderr, err = run("filter", large, "--max-record-bytes", fmt.Sprint(len(large)-1))
		require.NoError(t, err, "%s", stderr)
		require.Contains(t, string(out), "note")
		wide := append(bytes.Clone(firstRecord[:len(firstRecord)-2]), []byte(",\"exact\":9007199254740993}\n")...)
		out, stderr, err = run("filter", wide)
		require.NoError(t, err, "%s", stderr)
		require.Contains(t, string(out), "9007199254740993")
		raw, stderr, err := run("stats", xdrBytes, "--max-record-bytes", fmt.Sprint(len(xdrBytes)/2), "-")
		require.NoError(t, err, "%s", stderr)
		require.Equal(t, origin, raw)
	})

	t.Run("status aliases", func(t *testing.T) {
		_, _, err := run("file", filtered, "--status-file", path, "--out", path)
		requireExitCode(t, err, 2)
		stillThere, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, persisted, stillThere)
	})

	if runtime.GOOS != "windows" {
		for _, tc := range []struct {
			name   string
			signal os.Signal
			input  []byte
			args   []string
		}{
			{"stats", os.Interrupt, referenceLedgers(t, 100), []string{"-"}},
			{"filter", syscall.SIGTERM, firstRecord, nil},
			{"file", syscall.SIGTERM, firstRecord, []string{"--out", filepath.Join(dir, "cancel.jsonl")}},
		} {
			t.Run("cancel "+tc.name, func(t *testing.T) {
				cmd, input, status := startReference(t, reference(tc.name), nil, tc.args...)
				_, err := input.Write(tc.input)
				require.NoError(t, err)
				waitForProgress(t, status)
				require.NoError(t, cmd.Process.Signal(tc.signal))
				requireExitCode(t, cmd.Wait(), 130)
				requireTerminal(t, status, "cancelled", "CANCELLED")
			})
		}
	}
	if runtime.GOOS == "linux" {
		t.Run("stdout failure while upstream is open", func(t *testing.T) {
			for _, tc := range []struct {
				name  string
				input []byte
				args  []string
			}{
				{"stats", referenceLedgers(t, 100), []string{"-"}},
				{"filter", firstRecord, nil},
			} {
				full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
				require.NoError(t, err)
				cmd, input, status := startReference(t, reference(tc.name), full, tc.args...)
				_, err = input.Write(tc.input)
				require.NoError(t, err)
				requireExitCode(t, cmd.Wait(), 1)
				require.NoError(t, full.Close())
				requireTerminal(t, status, "failed", "OUTPUT_WRITE_FAILED")
			}
		})
		t.Run("closed reader remains a nonzero pipe failure", func(t *testing.T) {
			reader, writer, err := os.Pipe()
			require.NoError(t, err)
			require.NoError(t, reader.Close())
			defer writer.Close()
			cmd, input, _ := startReference(t, reference("stats"), writer, "-")
			_, err = input.Write(xdrBytes)
			require.NoError(t, err)
			require.NoError(t, input.Close())
			var status *exec.ExitError
			require.ErrorAs(t, cmd.Wait(), &status)
			require.Equal(t, syscall.SIGPIPE, status.Sys().(syscall.WaitStatus).Signal())
		})
	}
}

func referenceLedgers(t *testing.T, sequences ...xdr.Uint32) []byte {
	t.Helper()
	var source bytes.Buffer
	for _, sequence := range sequences {
		ledger := xdr.LedgerCloseMeta{V: 0, V0: &xdr.LedgerCloseMetaV0{
			LedgerHeader: xdr.LedgerHeaderHistoryEntry{Header: xdr.LedgerHeader{LedgerSeq: sequence}},
		}}
		_, err := xdr.Marshal(&source, ledger)
		require.NoError(t, err)
	}
	return source.Bytes()
}

func requireExitCode(t *testing.T, err error, code int) {
	t.Helper()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, code, exit.ExitCode(), "%v", err)
}

func requireTerminal(t *testing.T, path, lifecycle, code string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	rows := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	terminals := 0
	for i, line := range rows {
		var status struct {
			Lifecycle  string `json:"lifecycle"`
			Diagnostic string `json:"diagnostic_code"`
		}
		require.NoError(t, json.Unmarshal(line, &status))
		switch status.Lifecycle {
		case "failed", "cancelled", "succeeded":
			terminals++
			require.Equal(t, len(rows)-1, i)
			require.Equal(t, lifecycle, status.Lifecycle)
			require.Equal(t, code, status.Diagnostic)
		}
	}
	require.Equal(t, 1, terminals)
	return data
}

func startReference(t *testing.T, binary string, stdout io.Writer, args ...string) (*exec.Cmd, io.WriteCloser, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(cancel)
	status := filepath.Join(t.TempDir(), "status.ndjson")
	cmd := exec.CommandContext(ctx, binary, append([]string{"--quiet", "--status-file", status}, args...)...)
	cmd.Env = []string{"TERM=dumb"}
	cmd.Stdout = stdout
	input, err := cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait() // Best effort cleanup after a failed assertion.
		}
	})
	return cmd, input, status
}

func waitForProgress(t *testing.T, path string) {
	t.Helper()
	require.Eventually(t, func() bool {
		data, err := os.ReadFile(path)
		return err == nil && (bytes.Contains(data, []byte(`"events_processed"`)) || bytes.Contains(data, []byte(`"current_ledger"`)))
	}, 3*time.Second, 10*time.Millisecond)
}
