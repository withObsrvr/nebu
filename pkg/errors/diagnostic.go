package errors

import (
	"context"
	"errors"
)

// DiagnosticCode identifies a machine-readable terminal failure category.
type DiagnosticCode string

const (
	InvalidArgument     DiagnosticCode = "INVALID_ARGUMENT"
	InputSchemaMismatch DiagnosticCode = "INPUT_SCHEMA_MISMATCH"
	NotFound            DiagnosticCode = "NOT_FOUND"
	InvalidRecord       DiagnosticCode = "INVALID_RECORD"
	TruncatedStream     DiagnosticCode = "TRUNCATED_STREAM"
	SourceUnavailable   DiagnosticCode = "SOURCE_UNAVAILABLE"
	SourceCoverageGap   DiagnosticCode = "SOURCE_COVERAGE_GAP"
	OutputWriteFailed   DiagnosticCode = "OUTPUT_WRITE_FAILED"
	Cancelled           DiagnosticCode = "CANCELLED"
	ResourceLimit       DiagnosticCode = "RESOURCE_LIMIT"
	InternalError       DiagnosticCode = "INTERNAL_ERROR"
)

type diagnosticError struct {
	error
	code DiagnosticCode
}

func (e diagnosticError) Unwrap() error { return e.error }

// WithDiagnostic annotates an error without changing its message, cause, or exit code.
func WithDiagnostic(err error, code DiagnosticCode) error {
	if err == nil {
		return nil
	}
	return diagnosticError{error: err, code: code}
}

// TerminalCode derives a code from typed errors without inspecting error text.
func TerminalCode(err error) DiagnosticCode {
	if errors.Is(err, context.Canceled) {
		return Cancelled
	}
	var tagged diagnosticError
	if errors.As(err, &tagged) {
		return tagged.code
	}
	var classified *NebuError
	if errors.As(err, &classified) {
		switch classified.Kind {
		case KindUsage:
			return InvalidArgument
		case KindNotFound:
			return NotFound
		case KindUnreachable:
			return SourceUnavailable
		case KindIncomplete:
			return SourceCoverageGap
		}
	}
	return InternalError
}
