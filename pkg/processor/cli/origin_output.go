package cli

import (
	"context"
	"fmt"
	"io"
	"os"

	nebuErrors "github.com/withObsrvr/nebu/pkg/errors"
)

type originResult struct {
	count int
	err   error
}

// drainOriginOutput stops writing after the first failure and keeps draining
// until the producer closes. An origin blocked in Emit can then unwind.
func drainOriginOutput[T any](events <-chan T, cancel context.CancelFunc, write func(T) error) <-chan originResult {
	done := make(chan originResult, 1)
	go func() {
		var result originResult
		for event := range events {
			if result.err != nil {
				continue
			}
			if err := write(event); err != nil {
				result.err = nebuErrors.WithDiagnostic(fmt.Errorf("write origin output: %w", err), nebuErrors.OutputWriteFailed)
				cancel()
				continue
			}
			result.count++
		}
		done <- result
	}()
	return done
}

// originInput makes pipe input interruptible even when the inherited stdin
// descriptor is blocked in an OS read. io.Pipe gives the decoder backpressure
// with at most one copy buffer between it and the upstream process.
func originInput(ctx context.Context) (io.Reader, func()) {
	if info, err := os.Stdin.Stat(); err == nil && info.Mode().IsRegular() {
		return os.Stdin, func() {}
	}
	reader, writer := io.Pipe()
	stop := context.AfterFunc(ctx, func() {
		_ = reader.CloseWithError(ctx.Err()) // PipeReader.CloseWithError always returns nil.
	})
	go func() {
		_, err := io.Copy(writer, os.Stdin)
		_ = writer.CloseWithError(err) // PipeWriter.CloseWithError always returns nil.
	}()
	return reader, func() {
		stop()
		_ = reader.Close() // PipeReader.Close always returns nil.
	}
}
