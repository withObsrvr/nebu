package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/spf13/cobra"
	nebuErrors "github.com/withObsrvr/nebu/pkg/errors"
)

var errRecordLimit = errors.New("record exceeds --max-record-bytes")

func addRecordLimit(cmd *cobra.Command, limit *int, initial int, description string) {
	cmd.Flags().IntVar(limit, "max-record-bytes", initial, description)
}

func validateRecordLimit(limit int) error {
	if limit < 0 || limit > math.MaxInt-2 {
		return nebuErrors.Usage(fmt.Errorf("--max-record-bytes is out of range"))
	}
	return nil
}

func ndjsonScanner(input io.Reader, legacyLimit, limit int) *bufio.Scanner {
	scanner := bufio.NewScanner(input)
	if limit == 0 {
		if legacyLimit != bufio.MaxScanTokenSize {
			scanner.Buffer(make([]byte, legacyLimit), legacyLimit)
		}
		return scanner
	}
	// Allow room for CRLF while measuring only the record payload.
	scanner.Buffer(make([]byte, min(limit+2, 4096)), limit+2)
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		n, record, err := bufio.ScanLines(data, atEOF)
		if len(record) > limit || (n == 0 && len(data) == limit+2) {
			return 0, nil, errRecordLimit
		}
		return n, record, err
	})
	return scanner
}

func ndjsonReadError(err error) error {
	if errors.Is(err, errRecordLimit) {
		return nebuErrors.WithDiagnostic(err, nebuErrors.ResourceLimit)
	}
	return fmt.Errorf("error reading stdin: %w", err)
}

// decodeNDJSON keeps wide numbers exact for opted-in processors. Legacy
// callbacks keep consuming float64 values as before.
func decodeNDJSON(line string, event *map[string]interface{}, strict bool) error {
	if !strict {
		return json.Unmarshal([]byte(line), event)
	}
	if !json.Valid([]byte(line)) {
		return errors.New("invalid JSON record")
	}
	decoder := json.NewDecoder(strings.NewReader(line))
	decoder.UseNumber()
	if err := decoder.Decode(event); err != nil {
		return err
	}
	if *event == nil {
		return errors.New("expected a JSON object")
	}
	return nil
}
