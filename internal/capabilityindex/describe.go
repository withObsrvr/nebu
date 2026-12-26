package capabilityindex

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

// DescribeAdapter serves the opted-in v2 contract when an already trusted
// adapter is invoked explicitly. Discovery reads the snapshot directly.
func DescribeAdapter(args []string, id string, out io.Writer) (bool, error) {
	if !slices.Contains(args, "--describe-json") {
		return false, nil
	}
	if !slices.Equal(args, []string{"--describe-json", "--manifest-version", "2"}) {
		return true, fmt.Errorf("use --describe-json --manifest-version 2 without execution flags")
	}
	snapshot, _, err := Load("", "")
	if err != nil {
		return true, err
	}
	entry, err := snapshot.Find(id, "")
	if err != nil {
		return true, err
	}
	return true, json.NewEncoder(out).Encode(entry.Manifest)
}
