package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"guji/internal/seed"
)

// A list field of the API is always a JSON array, even when it came back empty.
// A builder that starts from a slice with room for what it is about to hold
// renders an empty answer as [], while a builder that starts from a slice that
// was never allocated renders it as null. A client that walks the field would
// then have to tell the two apart, so the shape is pinned down here.

func TestListShapeOfVolumesWithoutTickets(t *testing.T) {
	server, _ := newServer(t)

	// These volumes were never given a ticket, so the ticket list of each one is
	// empty.
	for _, volumeID := range []string{"V-0004", "V-0005", "V-0006", seed.SealedVolumeID} {
		rec := do(t, server, http.MethodGet, "/api/volumes/"+volumeID, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET the volume %s answered %d", volumeID, rec.Code)
		}
		raw := fields(t, rec)["tickets"]
		if string(raw) != "[]" {
			t.Errorf("the ticket list of %s rendered as %s, want []", volumeID, raw)
		}
	}
}

func TestListShapeOfAVolumeListing(t *testing.T) {
	server, _ := newServer(t)

	// A filter that matches nothing still answers with a list.
	rec := do(t, server, http.MethodGet, "/api/volumes?vault_id=VA-Z", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET a listing that matches nothing answered %d", rec.Code)
	}
	if raw := fields(t, rec)["items"]; string(raw) != "[]" {
		t.Errorf("an empty volume listing rendered as %s, want []", raw)
	}

	// Every row of a listing that does match carries the same shape.
	var body struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	getJSON(t, server, "/api/volumes", &body)
	for _, item := range body.Items {
		raw := string(item["tickets"])
		if raw == "null" || raw == "" {
			t.Errorf("the volume %s rendered its ticket list as %q",
				string(item["id"]), raw)
		}
	}
}

func TestListShapeOfAFreshTicket(t *testing.T) {
	server, _ := newServer(t)

	// A ticket that was just opened has walked nothing, so both of its step lists
	// are empty.
	id := openTicketOn(t, server, "V-0004")

	rec := do(t, server, http.MethodGet, "/api/tickets/"+id, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET the fresh ticket answered %d", rec.Code)
	}
	values := fields(t, rec)
	for _, field := range []string{"done", "done_labels"} {
		if raw := string(values[field]); raw != "[]" {
			t.Errorf("the %q of a fresh ticket rendered as %s, want []", field, raw)
		}
	}
}

func TestListShapeOfAFreshTicketInAListing(t *testing.T) {
	server, _ := newServer(t)

	id := openTicketOn(t, server, "V-0005")

	var body struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	getJSON(t, server, "/api/tickets", &body)

	found := false
	for _, item := range body.Items {
		var itemID string
		if err := json.Unmarshal(item["id"], &itemID); err != nil {
			t.Fatalf("decode the ticket identifier %s: %v", item["id"], err)
		}
		if itemID != id {
			continue
		}
		found = true
		for _, field := range []string{"done", "done_labels"} {
			if raw := string(item[field]); raw != "[]" {
				t.Errorf("the %q of the fresh ticket in the listing rendered as %s, want []",
					field, raw)
			}
		}
	}
	if !found {
		t.Fatalf("the fresh ticket %s is not in the listing", id)
	}
}

func TestListShapeOfAFinishedWorksheet(t *testing.T) {
	server, _ := newServer(t)

	// A ticket that has walked every step has nothing left on its worksheet.
	rec := do(t, server, http.MethodGet, "/api/tickets/"+seed.ClosedTicketID+"/plan", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET the worksheet of a finished ticket answered %d", rec.Code)
	}
	if raw := fields(t, rec)["entries"]; string(raw) != "[]" {
		t.Errorf("the worksheet of a finished ticket rendered its entries as %s, want []", raw)
	}
}

func TestListShapeOfAWorksheetThatRanEmpty(t *testing.T) {
	server, _ := newServer(t)

	// Walk a fresh ticket all the way through, then ask for its worksheet again.
	id := openTicketOn(t, server, "V-0006")
	postJSON(t, server, "/api/tickets/"+id+"/run", `{"steps":6}`, http.StatusOK, nil)

	rec := do(t, server, http.MethodGet, "/api/tickets/"+id+"/plan", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET the worksheet answered %d: %s", rec.Code, rec.Body.String())
	}
	if raw := fields(t, rec)["entries"]; string(raw) != "[]" {
		t.Errorf("the worksheet of a ticket that ran through rendered its entries as %s, want []", raw)
	}
}

func TestListShapeOfPaperCandidates(t *testing.T) {
	server, _ := newServer(t)

	// Whatever the store room holds, the candidate list is a list.
	for _, volumeID := range []string{"V-0001", "V-0004", seed.SealedVolumeID} {
		rec := do(t, server, http.MethodGet, "/api/volumes/"+volumeID+"/papers", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET the paper candidates of %s answered %d", volumeID, rec.Code)
		}
		raw := string(fields(t, rec)["candidates"])
		if raw == "null" || raw == "" {
			t.Errorf("the candidates of %s rendered as %q", volumeID, raw)
		}
	}
}

func TestListShapeOfEmptyListings(t *testing.T) {
	server, _ := newServer(t)

	// Each of these answers with nothing on the demo data set, and each of them
	// still has to answer with a list.
	paths := []string{
		"/api/tickets?state=on_hold&volume_id=V-0004",
		"/api/tickets/" + seed.OpenTicketID + "/draws",
		"/api/ledger/papers?ticket_id=" + seed.OpenTicketID,
		"/api/ledger/steps?ticket_id=" + seed.OpenTicketID,
	}
	for _, path := range paths {
		rec := do(t, server, http.MethodGet, path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s answered %d", path, rec.Code)
		}
		values := fields(t, rec)
		if raw := string(values["items"]); raw != "[]" {
			t.Errorf("GET %s rendered its items as %s, want []", path, raw)
		}
		var count int
		if err := json.Unmarshal(values["count"], &count); err != nil {
			t.Fatalf("GET %s: decode the count %s: %v", path, values["count"], err)
		}
		if count != 0 {
			t.Errorf("GET %s reported the count %d, want 0", path, count)
		}
	}
}

func TestListShapeOfTheQueueWhenNothingIsOpen(t *testing.T) {
	server, _ := newServer(t)

	// Put the only open ticket on hold, which leaves the queue empty.
	postJSON(t, server, "/api/tickets/"+seed.OpenTicketID+"/hold", "", http.StatusOK, nil)

	rec := do(t, server, http.MethodGet, "/api/report/queue", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET the queue answered %d", rec.Code)
	}
	if raw := fields(t, rec)["items"]; string(raw) != "[]" {
		t.Errorf("an empty queue rendered as %s, want []", raw)
	}
}

func TestListShapeOfABatchOfNothing(t *testing.T) {
	server, _ := newServer(t)

	rec := do(t, server, http.MethodPost, "/api/tickets/advance", `{"tickets":[]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("a batch of nothing answered %d: %s", rec.Code, rec.Body.String())
	}
	if raw := fields(t, rec)["outcomes"]; string(raw) != "[]" {
		t.Errorf("a batch of nothing rendered its outcomes as %s, want []", raw)
	}
}

func TestListShapeSurvivesARoundTrip(t *testing.T) {
	server, _ := newServer(t)

	// Reading an empty list back has to hand out an empty slice, not a nil one, so
	// that the caller can walk it and append to it without a guard.
	id := openTicketOn(t, server, "V-0004")

	var view struct {
		Done       []string `json:"done"`
		DoneLabels []string `json:"done_labels"`
	}
	getJSON(t, server, "/api/tickets/"+id, &view)
	if view.Done == nil || view.DoneLabels == nil {
		t.Fatalf("a fresh ticket decoded to done=%v labels=%v", view.Done, view.DoneLabels)
	}
	if len(view.Done) != 0 || len(view.DoneLabels) != 0 {
		t.Errorf("a fresh ticket decoded to done=%v labels=%v", view.Done, view.DoneLabels)
	}
}
