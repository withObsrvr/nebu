package stellarinterop

import (
	"encoding/json"
	"errors"
	"os"
)

// OpenReceipt reserves an optional output path without overwriting evidence.
func OpenReceipt(path string) (*os.File, error) {
	if path == "" {
		return nil, nil
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
}

func WriteReceipt(file *os.File, receipt any) error {
	if file == nil {
		return nil
	}
	return errors.Join(json.NewEncoder(file).Encode(receipt), file.Close())
}
