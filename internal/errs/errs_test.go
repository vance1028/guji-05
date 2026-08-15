package errs_test

import (
	"errors"
	"fmt"
	"testing"

	"guji/internal/errs"
)

func TestNewCarriesCodeAndDetail(t *testing.T) {
	err := errs.New(errs.CodeBenchBusy, "bench %s already holds ticket %s", "B-03", "TK-0001")
	if err.Code != errs.CodeBenchBusy {
		t.Fatalf("Code = %q", err.Code)
	}
	if err.Detail != "bench B-03 already holds ticket TK-0001" {
		t.Fatalf("Detail = %q", err.Detail)
	}
	if got := err.Error(); got != "BENCH_BUSY: bench B-03 already holds ticket TK-0001" {
		t.Fatalf("Error = %q", got)
	}
	if err.Unwrap() != nil {
		t.Fatalf("Unwrap = %v", err.Unwrap())
	}
}

func TestWrapKeepsTheCause(t *testing.T) {
	cause := errs.New(errs.CodePaperShort, "paper P-ZH-15 has 16 sheet(s)")
	err := errs.Wrap(errs.CodeBadRequest, cause, "open ticket for %s", "V-0005")
	if err.Unwrap() != cause {
		t.Fatalf("Unwrap = %v", err.Unwrap())
	}
	if !errors.Is(err, errs.BadRequest) {
		t.Error("the wrapper does not carry its own code")
	}
	if !errors.Is(err, errs.PaperShort) {
		t.Error("the wrapper does not carry the cause")
	}
	if errors.Is(err, errs.PaperMismatch) {
		t.Error("the wrapper gained a code nobody raised")
	}
}

func TestErrorOfANilFailure(t *testing.T) {
	var err *errs.Coded
	if got := err.Error(); got != "<nil>" {
		t.Fatalf("Error = %q", got)
	}
	if err.Unwrap() != nil {
		t.Error("Unwrap of a nil failure is not nil")
	}
	if err.Is(errs.BadRequest) {
		t.Error("a nil failure matches BadRequest")
	}
}

func TestErrorWithoutADetail(t *testing.T) {
	if got := (&errs.Coded{Code: errs.CodeBusy}).Error(); got != "WORKSHOP_BUSY" {
		t.Fatalf("Error = %q", got)
	}
}

func TestEveryFailureMatchesItsOwnCode(t *testing.T) {
	for _, code := range errs.Codes() {
		raised := errs.New(code, "something went wrong")
		if !errors.Is(raised, &errs.Coded{Code: code}) {
			t.Errorf("%s does not match itself", code)
		}
		if got := errs.CodeOf(raised); got != code {
			t.Errorf("CodeOf = %q, want %q", got, code)
		}
	}
}

func TestNoFailureMatchesAnother(t *testing.T) {
	codes := errs.Codes()
	for _, mine := range codes {
		raised := errs.New(mine, "x")
		for _, other := range codes {
			if other == mine {
				continue
			}
			if errors.Is(raised, &errs.Coded{Code: other}) {
				t.Errorf("%s matches %s", mine, other)
			}
		}
	}
}

func TestARaisedFailureIsNotThePackageLevelValue(t *testing.T) {
	// A raised failure is a fresh value with its own detail, so it never compares
	// equal to the package level failure it classifies as. Callers therefore have
	// to use errors.Is rather than ==.
	raised := errs.New(errs.CodeVolumeNotFound, "volume V-9999")
	if raised == errs.VolumeNotFound {
		t.Fatal("a raised failure compared equal to the package level value")
	}
	if !errors.Is(raised, errs.VolumeNotFound) {
		t.Fatal("a raised failure does not classify as the package level value")
	}

	var asError error = raised
	if asError == errs.VolumeNotFound {
		t.Fatal("comparing the interface with == matched, which it must not")
	}
	if !errors.Is(asError, errs.VolumeNotFound) {
		t.Fatal("errors.Is did not classify the failure")
	}
}

func TestAWrappedFailureIsNeverEqualToWhatItCarries(t *testing.T) {
	inner := errs.New(errs.CodeBenchBusy, "bench B-04 is busy")
	outer := errs.Wrap(errs.CodeBadRequest, inner, "run ticket TK-0001")

	var asError error = outer
	if asError == errs.BenchBusy || asError == errs.BadRequest {
		t.Fatal("a wrapped failure compared equal to a package level value")
	}
	if !errors.Is(asError, errs.BenchBusy) || !errors.Is(asError, errs.BadRequest) {
		t.Fatal("errors.Is did not walk the chain")
	}
}

func TestCodesAndKnown(t *testing.T) {
	codes := errs.Codes()
	if len(codes) != 15 {
		t.Fatalf("the workshop reports %d code(s), want 15", len(codes))
	}
	seen := map[errs.Code]struct{}{}
	for _, code := range codes {
		if _, ok := seen[code]; ok {
			t.Errorf("code %q is listed twice", code)
		}
		seen[code] = struct{}{}
		if !errs.Known(code) {
			t.Errorf("Known(%q) = false", code)
		}
	}
	if errs.Known(errs.Code("MYSTERY")) || errs.Known(errs.Code("")) {
		t.Error("Known accepted a code the workshop does not report")
	}
}

func TestCodeOfAndDetailOf(t *testing.T) {
	inner := errs.New(errs.CodePaperShort, "not enough sheets")
	outer := errs.Wrap(errs.CodeBadRequest, inner, "batch refused")
	if got := errs.CodeOf(outer); got != errs.CodeBadRequest {
		t.Errorf("CodeOf = %q, want the outermost code", got)
	}
	if got := errs.DetailOf(outer); got != "batch refused" {
		t.Errorf("DetailOf = %q", got)
	}
	if got := errs.CodeOf(nil); got != "" {
		t.Errorf("CodeOf(nil) = %q", got)
	}
	if got := errs.DetailOf(errors.New("plain")); got != "" {
		t.Errorf("DetailOf of a plain error = %q", got)
	}
}

func TestCodeOfSurvivesANilCodedInAnInterface(t *testing.T) {
	var typed *errs.Coded
	var asError error = typed
	if asError == nil {
		t.Fatal("a nil *Coded in an error interface should not compare equal to nil")
	}
	if got := errs.CodeOf(asError); got != "" {
		t.Errorf("CodeOf = %q", got)
	}
	if errs.Retryable(asError) || errs.NotFound(asError) {
		t.Error("a nil *Coded says nothing about retrying or missing records")
	}
}

func TestRetryable(t *testing.T) {
	for _, code := range []errs.Code{errs.CodeBusy, errs.CodeBenchBusy} {
		if !errs.Retryable(errs.New(code, "x")) {
			t.Errorf("%s is worth retrying", code)
		}
	}
	for _, code := range []errs.Code{
		errs.CodeVolumeNotFound, errs.CodeVolumeSealed, errs.CodePaperShort,
		errs.CodeBadRequest, errs.CodeStepOutOfTurn,
	} {
		if errs.Retryable(errs.New(code, "x")) {
			t.Errorf("%s is not worth retrying", code)
		}
	}
	if errs.Retryable(nil) {
		t.Error("Retryable(nil) = true")
	}
	if !errs.Retryable(errs.Wrap(errs.CodeBadRequest, errs.New(errs.CodeBenchBusy, "x"), "run")) {
		t.Error("a busy bench inside a wrap is still worth retrying")
	}
}

func TestNotFound(t *testing.T) {
	for _, code := range []errs.Code{
		errs.CodeVolumeNotFound, errs.CodeTicketNotFound,
		errs.CodePaperNotFound, errs.CodeBenchNotFound,
	} {
		if !errs.NotFound(errs.New(code, "x")) {
			t.Errorf("NotFound(%s) = false", code)
		}
	}
	for _, code := range []errs.Code{
		errs.CodeVolumeSealed, errs.CodeTicketClosed, errs.CodePaperShort,
		errs.CodeBenchBusy, errs.CodeBadRequest, errs.CodeBusy,
	} {
		if errs.NotFound(errs.New(code, "x")) {
			t.Errorf("NotFound(%s) = true", code)
		}
	}
	if errs.NotFound(nil) {
		t.Error("NotFound(nil) = true")
	}
}

func TestJoinedFailuresKeepTheirCodes(t *testing.T) {
	joined := errors.Join(
		errs.New(errs.CodeBenchBusy, "B-04"),
		errs.New(errs.CodePaperShort, "P-ZH-15"),
	)
	if !errors.Is(joined, errs.BenchBusy) || !errors.Is(joined, errs.PaperShort) {
		t.Error("the joined failure lost one of its codes")
	}
	if errors.Is(joined, errs.VolumeSealed) {
		t.Error("the joined failure gained a code nobody raised")
	}
}

func TestFailuresAreUsableInFmt(t *testing.T) {
	err := errs.New(errs.CodeStepOutOfTurn, "ticket TK-0003 has walked every step")
	if got := fmt.Sprintf("%v", err); got != "STEP_OUT_OF_TURN: ticket TK-0003 has walked every step" {
		t.Fatalf("%%v = %q", got)
	}
	if wrapped := fmt.Errorf("advance: %w", err); !errors.Is(wrapped, errs.StepOutOfTurn) {
		t.Error("fmt.Errorf with %w lost the code")
	}
}
