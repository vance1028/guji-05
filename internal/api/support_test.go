package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"guji/internal/api"
	"guji/internal/ledger"
	"guji/internal/report"
	"guji/internal/seed"
	"guji/internal/store"
	"guji/internal/workflow"
)

// newServer builds a server on the demo data set.
func newServer(t *testing.T) (*api.Server, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	led := ledger.New(st)
	flow := workflow.New(st)
	return api.NewServer(api.Deps{
		Store:    st,
		Ledger:   led,
		Workflow: flow,
		Report:   report.New(st, led, flow),
	}), st
}

// do runs one request against the server.
func do(t *testing.T, server *api.Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	return rec
}

// getJSON runs a GET and decodes the response into target.
func getJSON(t *testing.T, server *api.Server, path string, target any) *httptest.ResponseRecorder {
	t.Helper()
	rec := do(t, server, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s answered %d: %s", path, rec.Code, rec.Body.String())
	}
	if target != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
			t.Fatalf("GET %s: decode %s: %v", path, rec.Body.String(), err)
		}
	}
	return rec
}

// postJSON runs a POST and insists on a status code.
func postJSON(t *testing.T, server *api.Server, path, body string, want int, target any) *httptest.ResponseRecorder {
	t.Helper()
	rec := do(t, server, http.MethodPost, path, body)
	if rec.Code != want {
		t.Fatalf("POST %s answered %d, want %d: %s", path, rec.Code, want, rec.Body.String())
	}
	if target != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
			t.Fatalf("POST %s: decode %s: %v", path, rec.Body.String(), err)
		}
	}
	return rec
}

// errorBody is the shape the server writes for a failure.
type errorBody struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// decodeError decodes a failure response.
func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode the failure %s: %v", rec.Body.String(), err)
	}
	return body
}

// listBody is the shape the server writes for a listing.
type listBody struct {
	Count int             `json:"count"`
	Items json.RawMessage `json:"items"`
}

// fields decodes a response into its top level fields, leaving every value as
// the raw bytes that went over the wire.
func fields(t *testing.T, rec *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	out := map[string]json.RawMessage{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

// openTicketOn opens a fresh ticket for a volume and returns its identifier.
func openTicketOn(t *testing.T, server *api.Server, volumeID string) string {
	t.Helper()
	var view struct {
		ID string `json:"id"`
	}
	postJSON(t, server, "/api/volumes/"+volumeID+"/tickets", "", http.StatusCreated, &view)
	if view.ID == "" {
		t.Fatalf("opening a ticket on %s handed back no identifier", volumeID)
	}
	return view.ID
}
