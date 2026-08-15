// Package errs carries the failures of the workshop in a machine readable form.
//
// Every failure the workshop reports is a *Coded: it carries a code the desk and
// the API both understand, a human readable detail, and optionally the cause it
// grew out of.
//
// Callers must classify a failure with errors.Is against the package level
// failures below. A failure is often wrapped on its way up, so comparing with ==
// only ever matches the bare package level value and misses everything that
// really happened.
package errs

import (
	"errors"
	"fmt"
)

// Code names one kind of failure.
type Code string

// The codes the workshop reports.
const (
	CodeVolumeNotFound Code = "VOLUME_NOT_FOUND"
	CodeVolumeSealed   Code = "VOLUME_SEALED"

	CodeTicketNotFound Code = "TICKET_NOT_FOUND"
	CodeTicketClosed   Code = "TICKET_CLOSED"
	CodeTicketOpen     Code = "TICKET_OPEN"

	CodeStepUnknown   Code = "STEP_UNKNOWN"
	CodeStepOutOfTurn Code = "STEP_OUT_OF_TURN"

	CodePaperNotFound Code = "PAPER_NOT_FOUND"
	CodePaperShort    Code = "PAPER_SHORT"
	CodePaperMismatch Code = "PAPER_MISMATCH"

	CodeBenchBusy     Code = "BENCH_BUSY"
	CodeBenchNotFound Code = "BENCH_NOT_FOUND"

	CodeVaultOutOfRange Code = "VAULT_OUT_OF_RANGE"

	CodeBadRequest Code = "BAD_REQUEST"
	CodeBusy       Code = "WORKSHOP_BUSY"
)

// Codes returns every code the workshop reports, in declaration order.
func Codes() []Code {
	return []Code{
		CodeVolumeNotFound, CodeVolumeSealed,
		CodeTicketNotFound, CodeTicketClosed, CodeTicketOpen,
		CodeStepUnknown, CodeStepOutOfTurn,
		CodePaperNotFound, CodePaperShort, CodePaperMismatch,
		CodeBenchBusy, CodeBenchNotFound,
		CodeVaultOutOfRange,
		CodeBadRequest, CodeBusy,
	}
}

// Known reports whether value names a code the workshop reports.
func Known(value Code) bool {
	for _, code := range Codes() {
		if code == value {
			return true
		}
	}
	return false
}

// Coded is a failure of the workshop.
type Coded struct {
	// Code says what kind of failure this is.
	Code Code
	// Detail is the human readable part of the message.
	Detail string
	// cause is the failure this one grew out of, if any.
	cause error
}

// New builds a failure without a cause.
func New(code Code, format string, args ...any) *Coded {
	return &Coded{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// Wrap builds a failure that grew out of cause.
func Wrap(code Code, cause error, format string, args ...any) *Coded {
	return &Coded{Code: code, Detail: fmt.Sprintf(format, args...), cause: cause}
}

// Error renders the failure.
func (c *Coded) Error() string {
	if c == nil {
		return "<nil>"
	}
	head := string(c.Code)
	if c.Detail != "" {
		head += ": " + c.Detail
	}
	if c.cause != nil {
		return head + ": " + c.cause.Error()
	}
	return head
}

// Unwrap returns the failure this one grew out of.
func (c *Coded) Unwrap() error {
	if c == nil {
		return nil
	}
	return c.cause
}

// Is reports whether target describes the same failure as c.
//
// Two coded failures are the same failure only when their whole codes match.
func (c *Coded) Is(target error) bool {
	if c == nil {
		return false
	}
	other, ok := target.(*Coded)
	if !ok {
		return false
	}
	return c.Code == other.Code
}

// The failures callers compare against with errors.Is.
var (
	VolumeNotFound = &Coded{Code: CodeVolumeNotFound}
	VolumeSealed   = &Coded{Code: CodeVolumeSealed}

	TicketNotFound = &Coded{Code: CodeTicketNotFound}
	TicketClosed   = &Coded{Code: CodeTicketClosed}
	TicketOpen     = &Coded{Code: CodeTicketOpen}

	StepUnknown   = &Coded{Code: CodeStepUnknown}
	StepOutOfTurn = &Coded{Code: CodeStepOutOfTurn}

	PaperNotFound = &Coded{Code: CodePaperNotFound}
	PaperShort    = &Coded{Code: CodePaperShort}
	PaperMismatch = &Coded{Code: CodePaperMismatch}

	BenchBusy     = &Coded{Code: CodeBenchBusy}
	BenchNotFound = &Coded{Code: CodeBenchNotFound}

	VaultOutOfRange = &Coded{Code: CodeVaultOutOfRange}

	BadRequest = &Coded{Code: CodeBadRequest}
	Busy       = &Coded{Code: CodeBusy}
)

// CodeOf returns the code of the outermost coded failure in the chain of err,
// or an empty code when there is none.
func CodeOf(err error) Code {
	var coded *Coded
	if errors.As(err, &coded) && coded != nil {
		return coded.Code
	}
	return ""
}

// DetailOf returns the detail of the outermost coded failure in the chain.
func DetailOf(err error) string {
	var coded *Coded
	if errors.As(err, &coded) && coded != nil {
		return coded.Detail
	}
	return ""
}

// Retryable reports whether err is worth another attempt.
func Retryable(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, Busy) || errors.Is(err, BenchBusy)
}

// NotFound reports whether err says that something does not exist.
func NotFound(err error) bool {
	if err == nil {
		return false
	}
	for _, missing := range []*Coded{
		VolumeNotFound, TicketNotFound, PaperNotFound, BenchNotFound,
	} {
		if errors.Is(err, missing) {
			return true
		}
	}
	return false
}
