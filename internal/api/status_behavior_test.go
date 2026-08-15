package api_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"guji/internal/api"
	"guji/internal/errs"
	"guji/internal/seed"
)

// The failures the workshop reports never reach the HTTP layer as the bare
// package level values: a service builds a fresh failure with a detail of its
// own, and the layers above it wrap that failure again on the way up. The
// classification therefore has to look through the whole chain, which is what
// errors.Is does. A classification that compares the failure with the package
// level value instead only ever matches the value itself, so every failure that
// really happened lands in the default arm and goes out as 500.

// statusCase is one failure and the status code it has to map onto.
type statusCase struct {
	name string
	code errs.Code
	err  error
	want int
}

// statusCases lists one freshly built failure per code the workshop reports.
func statusCases() []statusCase {
	return []statusCase{
		{"volume not found", errs.CodeVolumeNotFound, nil, http.StatusNotFound},
		{"ticket not found", errs.CodeTicketNotFound, nil, http.StatusNotFound},
		{"paper not found", errs.CodePaperNotFound, nil, http.StatusNotFound},
		{"bench not found", errs.CodeBenchNotFound, nil, http.StatusNotFound},

		{"ticket already open", errs.CodeTicketOpen, nil, http.StatusConflict},
		{"bench busy", errs.CodeBenchBusy, nil, http.StatusConflict},

		{"volume sealed", errs.CodeVolumeSealed, nil, http.StatusUnprocessableEntity},
		{"ticket closed", errs.CodeTicketClosed, nil, http.StatusUnprocessableEntity},
		{"step out of turn", errs.CodeStepOutOfTurn, nil, http.StatusUnprocessableEntity},
		{"step unknown", errs.CodeStepUnknown, nil, http.StatusUnprocessableEntity},
		{"paper short", errs.CodePaperShort, nil, http.StatusUnprocessableEntity},
		{"paper mismatch", errs.CodePaperMismatch, nil, http.StatusUnprocessableEntity},
		{"vault out of range", errs.CodeVaultOutOfRange, nil, http.StatusUnprocessableEntity},

		{"bad request", errs.CodeBadRequest, nil, http.StatusBadRequest},
		{"workshop busy", errs.CodeBusy, nil, http.StatusServiceUnavailable},
	}
}

func TestStatusMappingOfFreshFailures(t *testing.T) {
	for _, tc := range statusCases() {
		err := errs.New(tc.code, "%s while working on %s", tc.name, "V-0001")
		if got := api.StatusFor(err); got != tc.want {
			t.Errorf("StatusFor(a fresh %s) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestStatusMappingLooksThroughOneWrap(t *testing.T) {
	for _, tc := range statusCases() {
		inner := errs.New(tc.code, "%s", tc.name)
		wrapped := errs.Wrap(tc.code, inner, "while walking the ticket")
		if got := api.StatusFor(wrapped); got != tc.want {
			t.Errorf("StatusFor(a wrapped %s) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestStatusMappingLooksThroughSeveralWraps(t *testing.T) {
	for _, tc := range statusCases() {
		err := error(errs.New(tc.code, "%s", tc.name))
		for depth := 0; depth < 3; depth++ {
			err = errs.Wrap(tc.code, err, "layer %d", depth)
		}
		if got := api.StatusFor(err); got != tc.want {
			t.Errorf("StatusFor(%s wrapped three deep) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestStatusMappingOfAForeignCause(t *testing.T) {
	// A failure that grew out of something the workshop does not know still has to
	// be classified by its own code.
	for _, tc := range statusCases() {
		err := errs.Wrap(tc.code, fmt.Errorf("read the shelf card: %w",
			errors.New("unexpected end of input")), "%s", tc.name)
		if got := api.StatusFor(err); got != tc.want {
			t.Errorf("StatusFor(%s over a foreign cause) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestStatusMappingOfTheBareValues(t *testing.T) {
	// The package level values classify the same way as the failures built from
	// their codes, so the two paths must not disagree.
	bare := map[errs.Code]error{
		errs.CodeVolumeNotFound:  errs.VolumeNotFound,
		errs.CodeVolumeSealed:    errs.VolumeSealed,
		errs.CodeTicketNotFound:  errs.TicketNotFound,
		errs.CodeTicketClosed:    errs.TicketClosed,
		errs.CodeTicketOpen:      errs.TicketOpen,
		errs.CodeStepUnknown:     errs.StepUnknown,
		errs.CodeStepOutOfTurn:   errs.StepOutOfTurn,
		errs.CodePaperNotFound:   errs.PaperNotFound,
		errs.CodePaperShort:      errs.PaperShort,
		errs.CodePaperMismatch:   errs.PaperMismatch,
		errs.CodeBenchBusy:       errs.BenchBusy,
		errs.CodeBenchNotFound:   errs.BenchNotFound,
		errs.CodeVaultOutOfRange: errs.VaultOutOfRange,
		errs.CodeBadRequest:      errs.BadRequest,
		errs.CodeBusy:            errs.Busy,
	}
	for _, tc := range statusCases() {
		value, ok := bare[tc.code]
		if !ok {
			t.Fatalf("no package level failure for %s", tc.code)
		}
		if got := api.StatusFor(value); got != tc.want {
			t.Errorf("StatusFor(errs.%s) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestStatusMappingOfNilAndUnknown(t *testing.T) {
	if got := api.StatusFor(nil); got != http.StatusOK {
		t.Errorf("StatusFor(nil) = %d, want %d", got, http.StatusOK)
	}
	if got := api.StatusFor(errors.New("the bench collapsed")); got != http.StatusInternalServerError {
		t.Errorf("StatusFor(a failure the workshop does not know) = %d, want %d",
			got, http.StatusInternalServerError)
	}
	if got := api.StatusFor(errs.New(errs.Code("SOMETHING_ELSE"), "no such code")); got != http.StatusInternalServerError {
		t.Errorf("StatusFor(an unknown code) = %d, want %d", got, http.StatusInternalServerError)
	}
}

func TestStatusMappingCoversEveryCode(t *testing.T) {
	// Every code the workshop reports has to be classified, so none of them may
	// fall through to the default arm.
	seen := map[errs.Code]bool{}
	for _, tc := range statusCases() {
		seen[tc.code] = true
	}
	for _, code := range errs.Codes() {
		if !seen[code] {
			t.Errorf("the code %s is not covered", code)
			continue
		}
		if got := api.StatusFor(errs.New(code, "raised")); got == http.StatusInternalServerError {
			t.Errorf("the code %s falls through to %d", code, http.StatusInternalServerError)
		}
	}
}

func TestStatusMappingOverHTTP(t *testing.T) {
	// The same classification has to hold for the failures the routes really
	// raise, none of which is a bare package level value.
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{"a volume that does not exist", http.MethodGet, "/api/volumes/V-9999", "", http.StatusNotFound},
		{"a ticket that does not exist", http.MethodGet, "/api/tickets/TK-9999", "", http.StatusNotFound},
		{"the worksheet of a ticket that does not exist", http.MethodGet,
			"/api/tickets/TK-9999/plan", "", http.StatusNotFound},
		{"the paper candidates of a volume that does not exist", http.MethodGet,
			"/api/volumes/V-9999/papers", "", http.StatusNotFound},
		{"a volume that already has an open ticket", http.MethodPost,
			"/api/volumes/V-0001/tickets", "", http.StatusConflict},
		{"a sealed volume", http.MethodPost,
			"/api/volumes/" + seed.SealedVolumeID + "/tickets", "", http.StatusUnprocessableEntity},
		{"advancing a finished ticket", http.MethodPost,
			"/api/tickets/" + seed.ClosedTicketID + "/advance", "", http.StatusUnprocessableEntity},
		{"advancing a ticket on hold", http.MethodPost,
			"/api/tickets/" + seed.HeldTicketID + "/advance", "", http.StatusUnprocessableEntity},
		{"resuming a ticket that is not on hold", http.MethodPost,
			"/api/tickets/" + seed.OpenTicketID + "/resume", "", http.StatusBadRequest},
		{"a run of no steps", http.MethodPost,
			"/api/tickets/" + seed.OpenTicketID + "/run", `{"steps":0}`, http.StatusBadRequest},
		{"a body the route does not understand", http.MethodPost,
			"/api/tickets/advance", `{"ticket":"TK-0001"}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		server, _ := newServer(t)
		rec := do(t, server, tc.method, tc.path, tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s answered %d, want %d: %s", tc.name, rec.Code, tc.want, rec.Body.String())
			continue
		}
		if body := decodeError(t, rec); body.Code == "" || body.Detail == "" {
			t.Errorf("%s answered without a code or a detail: %s", tc.name, rec.Body.String())
		}
	}
}

func TestStatusMappingNeverHidesAKnownFailureBehind500(t *testing.T) {
	// A route that refuses a request must never answer 500: that status is kept
	// for the failures the workshop cannot name.
	server, _ := newServer(t)

	paths := []string{
		"/api/volumes/V-9999",
		"/api/tickets/TK-9999",
		"/api/tickets/TK-9999/plan",
	}
	for _, path := range paths {
		rec := do(t, server, http.MethodGet, path, "")
		if rec.Code == http.StatusInternalServerError {
			t.Errorf("GET %s answered %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}
