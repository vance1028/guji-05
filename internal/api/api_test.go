package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/seed"
)

func TestHealthz(t *testing.T) {
	server, _ := newServer(t)

	var body map[string]any
	rec := getJSON(t, server, "/healthz", &body)
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if body["status"] != "ok" {
		t.Errorf("status = %v", body["status"])
	}
}

func TestListVolumes(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			ID           string `json:"id"`
			Title        string `json:"title"`
			GradeLabel   string `json:"grade_label"`
			Sealed       bool   `json:"sealed"`
			VaultID      string `json:"vault_id"`
			Tickets      []string
			InfillSheets int `json:"infill_sheets"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/volumes", &body)
	if body.Count != len(seed.Volumes()) {
		t.Fatalf("count = %d, want %d", body.Count, len(seed.Volumes()))
	}
	if body.Items[0].ID != "V-0001" {
		t.Errorf("the first volume is %s", body.Items[0].ID)
	}
	if body.Items[0].GradeLabel != model.GradeLabel(model.GradeMedium) {
		t.Errorf("V-0001 grade label = %q", body.Items[0].GradeLabel)
	}
	// V-0001 is a medium volume of 48 leaves, so the infill step needs a fifth of
	// its leaves rounded up.
	if body.Items[0].InfillSheets != 10 {
		t.Errorf("V-0001 infill sheets = %d, want 10", body.Items[0].InfillSheets)
	}

	sealed := 0
	for _, item := range body.Items {
		if item.Sealed {
			sealed++
			if item.ID != seed.SealedVolumeID {
				t.Errorf("%s is sealed", item.ID)
			}
		}
	}
	if sealed != 1 {
		t.Errorf("sealed volumes = %d, want 1", sealed)
	}
}

func TestListVolumesFiltered(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		query string
		want  int
	}{
		{"grade=light", 3},
		{"grade=medium", 2},
		{"grade=heavy", 2},
		{"vault_id=VA-A", 3},
		{"vault_id=VA-B", 2},
		{"vault_id=VA-C", 2},
		{"dynasty=清", 2},
		{"dynasty=明", 2},
		{"grade=light&vault_id=VA-C", 1},
		{"grade=heavy&dynasty=唐", 1},
		{"vault_id=VA-Z", 0},
	}
	for _, tc := range cases {
		var body listBody
		getJSON(t, server, "/api/volumes?"+tc.query, &body)
		if body.Count != tc.want {
			t.Errorf("volumes?%s count = %d, want %d", tc.query, body.Count, tc.want)
		}
	}
}

func TestVolume(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		ID      string   `json:"id"`
		Dynasty string   `json:"dynasty"`
		Leaves  int      `json:"leaves"`
		Tickets []string `json:"tickets"`
	}
	getJSON(t, server, "/api/volumes/V-0001", &view)
	if view.ID != "V-0001" || view.Dynasty != "宋" || view.Leaves != 48 {
		t.Fatalf("V-0001 = %+v", view)
	}
	if len(view.Tickets) != 1 || view.Tickets[0] != seed.OpenTicketID {
		t.Errorf("V-0001 tickets = %v", view.Tickets)
	}
}

func TestVolumeMissing(t *testing.T) {
	server, _ := newServer(t)

	rec := do(t, server, http.MethodGet, "/api/volumes/V-9999", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("a volume that does not exist answered %d: %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != string(errs.CodeVolumeNotFound) {
		t.Errorf("code = %q", got)
	}
}

func TestVolumePapers(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		VolumeID   string `json:"volume_id"`
		Fibre      string `json:"fibre"`
		Sheets     int    `json:"sheets"`
		Candidates []struct {
			PaperCode string `json:"paper_code"`
		} `json:"candidates"`
	}
	getJSON(t, server, "/api/volumes/V-0001/papers", &view)
	if view.VolumeID != "V-0001" || view.Sheets != 10 {
		t.Fatalf("the paper candidates of V-0001 = %+v", view)
	}
	if len(view.Candidates) == 0 {
		t.Fatal("V-0001 has no paper candidate")
	}
}

func TestOpenTicket(t *testing.T) {
	server, _ := newServer(t)

	id := openTicketOn(t, server, "V-0004")
	if id != "TK-0004" {
		t.Fatalf("the new ticket is %s, want TK-0004", id)
	}

	var view struct {
		VolumeID string       `json:"volume_id"`
		State    string       `json:"state"`
		Done     []model.Step `json:"done"`
		Next     model.Step   `json:"next"`
		Progress int          `json:"progress"`
	}
	getJSON(t, server, "/api/tickets/"+id, &view)
	if view.VolumeID != "V-0004" || view.State != string(model.TicketOpen) {
		t.Fatalf("the new ticket = %+v", view)
	}
	if len(view.Done) != 0 || view.Progress != 0 {
		t.Errorf("the new ticket has already walked %v", view.Done)
	}
	if view.Next != model.StepSurvey {
		t.Errorf("next = %q, want %q", view.Next, model.StepSurvey)
	}
}

func TestOpenTicketRefused(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		volumeID string
		status   int
		code     errs.Code
	}{
		{seed.SealedVolumeID, http.StatusUnprocessableEntity, errs.CodeVolumeSealed},
		{"V-0001", http.StatusConflict, errs.CodeTicketOpen},
		{"V-9999", http.StatusNotFound, errs.CodeVolumeNotFound},
	}
	for _, tc := range cases {
		rec := do(t, server, http.MethodPost, "/api/volumes/"+tc.volumeID+"/tickets", "")
		if rec.Code != tc.status {
			t.Errorf("opening a ticket on %s answered %d, want %d: %s",
				tc.volumeID, rec.Code, tc.status, rec.Body.String())
			continue
		}
		if got := decodeError(t, rec).Code; got != string(tc.code) {
			t.Errorf("opening a ticket on %s reported %q, want %q", tc.volumeID, got, tc.code)
		}
	}
}

func TestListPapersAndBenchesAndVaults(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		path string
		want int
	}{
		{"/api/papers", len(seed.Papers())},
		{"/api/benches", len(seed.Benches())},
		{"/api/vaults", len(seed.Vaults())},
	}
	for _, tc := range cases {
		var body listBody
		getJSON(t, server, tc.path, &body)
		if body.Count != tc.want {
			t.Errorf("GET %s count = %d, want %d", tc.path, body.Count, tc.want)
		}
	}
}

func TestListTickets(t *testing.T) {
	server, _ := newServer(t)

	var body listBody
	getJSON(t, server, "/api/tickets", &body)
	if body.Count != 3 {
		t.Fatalf("tickets = %d, want 3", body.Count)
	}

	cases := []struct {
		query string
		want  int
	}{
		{"state=open", 1},
		{"state=on_hold", 1},
		{"state=closed", 1},
		{"volume_id=V-0001", 1},
		{"volume_id=V-0004", 0},
	}
	for _, tc := range cases {
		var filtered listBody
		getJSON(t, server, "/api/tickets?"+tc.query, &filtered)
		if filtered.Count != tc.want {
			t.Errorf("tickets?%s count = %d, want %d", tc.query, filtered.Count, tc.want)
		}
	}
}

func TestTicketPlan(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		TicketID string `json:"ticket_id"`
		VolumeID string `json:"volume_id"`
		Entries  []struct {
			Step    model.Step `json:"step"`
			BenchID string     `json:"bench_id"`
			Sheets  int        `json:"sheets"`
			Minutes int        `json:"minutes"`
		} `json:"entries"`
		Sheets  int `json:"sheets"`
		Minutes int `json:"minutes"`
	}
	getJSON(t, server, "/api/tickets/"+seed.OpenTicketID+"/plan", &view)
	if view.TicketID != seed.OpenTicketID || view.VolumeID != "V-0001" {
		t.Fatalf("the worksheet = %+v", view)
	}
	// TK-0001 has walked the survey and the cleaning, so four steps are left.
	if len(view.Entries) != 4 {
		t.Fatalf("the worksheet holds %d lines, want 4", len(view.Entries))
	}
	if view.Sheets != 10 || view.Minutes != 205 {
		t.Errorf("the worksheet needs %d sheets and %d minutes, want 10 and 205",
			view.Sheets, view.Minutes)
	}
	if view.Entries[0].Step != model.StepDeacid || view.Entries[0].BenchID != "B-02" {
		t.Errorf("the first line = %+v", view.Entries[0])
	}
	if view.Entries[1].Sheets != 10 {
		t.Errorf("the infill line needs %d sheets, want 10", view.Entries[1].Sheets)
	}
}

func TestTicketPlanOfAFinishedTicket(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		Entries []json.RawMessage `json:"entries"`
		Sheets  int               `json:"sheets"`
		Minutes int               `json:"minutes"`
	}
	getJSON(t, server, "/api/tickets/"+seed.ClosedTicketID+"/plan", &view)
	if len(view.Entries) != 0 || view.Sheets != 0 || view.Minutes != 0 {
		t.Fatalf("the worksheet of a finished ticket = %+v", view)
	}
}

func TestTicketDraws(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			TicketID  string     `json:"ticket_id"`
			Step      model.Step `json:"step"`
			PaperCode string     `json:"paper_code"`
			Sheets    int        `json:"sheets"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/tickets/"+seed.ClosedTicketID+"/draws", &body)
	if body.Count != 1 {
		t.Fatalf("draws = %d, want 1", body.Count)
	}
	got := body.Items[0]
	if got.PaperCode != "P-MA-08" || got.Sheets != 12 || got.Step != model.StepInfill {
		t.Errorf("the draw = %+v", got)
	}

	var none listBody
	getJSON(t, server, "/api/tickets/"+seed.OpenTicketID+"/draws", &none)
	if none.Count != 0 {
		t.Errorf("TK-0001 has %d draws, want 0", none.Count)
	}
}

func TestAdvance(t *testing.T) {
	server, _ := newServer(t)

	var view struct {
		Done     []model.Step `json:"done"`
		Next     model.Step   `json:"next"`
		Progress int          `json:"progress"`
	}
	postJSON(t, server, "/api/tickets/"+seed.OpenTicketID+"/advance", "", http.StatusOK, &view)
	if len(view.Done) != 3 || view.Done[2] != model.StepDeacid {
		t.Fatalf("after one step the ticket has walked %v", view.Done)
	}
	if view.Next != model.StepInfill {
		t.Errorf("next = %q, want %q", view.Next, model.StepInfill)
	}
	if view.Progress != 50 {
		t.Errorf("progress = %d, want 50", view.Progress)
	}
}

func TestAdvanceRefused(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		ticketID string
		status   int
		code     errs.Code
	}{
		{seed.ClosedTicketID, http.StatusUnprocessableEntity, errs.CodeTicketClosed},
		{seed.HeldTicketID, http.StatusUnprocessableEntity, errs.CodeTicketClosed},
		{"TK-9999", http.StatusNotFound, errs.CodeTicketNotFound},
	}
	for _, tc := range cases {
		rec := do(t, server, http.MethodPost, "/api/tickets/"+tc.ticketID+"/advance", "")
		if rec.Code != tc.status {
			t.Errorf("advancing %s answered %d, want %d: %s",
				tc.ticketID, rec.Code, tc.status, rec.Body.String())
			continue
		}
		if got := decodeError(t, rec).Code; got != string(tc.code) {
			t.Errorf("advancing %s reported %q, want %q", tc.ticketID, got, tc.code)
		}
	}
}

func TestHoldAndResume(t *testing.T) {
	server, _ := newServer(t)

	var held struct {
		State string `json:"state"`
	}
	postJSON(t, server, "/api/tickets/"+seed.OpenTicketID+"/hold", "", http.StatusOK, &held)
	if held.State != string(model.TicketOnHold) {
		t.Fatalf("state after the hold = %q", held.State)
	}

	rec := do(t, server, http.MethodPost, "/api/tickets/"+seed.OpenTicketID+"/advance", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("advancing a ticket on hold answered %d", rec.Code)
	}

	var resumed struct {
		State string `json:"state"`
	}
	postJSON(t, server, "/api/tickets/"+seed.OpenTicketID+"/resume", "", http.StatusOK, &resumed)
	if resumed.State != string(model.TicketOpen) {
		t.Fatalf("state after the resume = %q", resumed.State)
	}

	again := do(t, server, http.MethodPost, "/api/tickets/"+seed.OpenTicketID+"/resume", "")
	if again.Code != http.StatusBadRequest {
		t.Errorf("resuming a ticket that is not on hold answered %d", again.Code)
	}
}

func TestRunTicket(t *testing.T) {
	server, _ := newServer(t)

	var result struct {
		TicketID    string       `json:"ticket_id"`
		Asked       int          `json:"asked"`
		Walked      int          `json:"walked"`
		Steps       []model.Step `json:"steps"`
		Done        bool         `json:"done"`
		PeakBenches int          `json:"peak_benches"`
	}
	postJSON(t, server, "/api/tickets/"+seed.OpenTicketID+"/run", `{"steps":4}`,
		http.StatusOK, &result)
	if result.Asked != 4 || result.Walked != 4 {
		t.Fatalf("the run = %+v", result)
	}
	if !result.Done {
		t.Error("the ticket is not finished after four steps")
	}
	// Every step lets its bench go before the next one is picked up, so a run of
	// any length only ever needs one bench at a time.
	if result.PeakBenches != 1 {
		t.Errorf("peak benches = %d, want 1", result.PeakBenches)
	}
	if len(result.Steps) != 4 || result.Steps[3] != model.StepBind {
		t.Errorf("the run walked %v", result.Steps)
	}
}

func TestRunTicketRefused(t *testing.T) {
	server, _ := newServer(t)

	cases := []struct {
		path   string
		body   string
		status int
	}{
		{"/api/tickets/" + seed.OpenTicketID + "/run", `{"steps":0}`, http.StatusBadRequest},
		{"/api/tickets/" + seed.OpenTicketID + "/run", `{"steps":-2}`, http.StatusBadRequest},
		{"/api/tickets/" + seed.OpenTicketID + "/run", `{"legs":2}`, http.StatusBadRequest},
		{"/api/tickets/" + seed.OpenTicketID + "/run", `not json`, http.StatusBadRequest},
		{"/api/tickets/TK-9999/run", `{"steps":1}`, http.StatusNotFound},
		{"/api/tickets/" + seed.ClosedTicketID + "/run", `{"steps":1}`, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		rec := do(t, server, http.MethodPost, tc.path, tc.body)
		if rec.Code != tc.status {
			t.Errorf("POST %s %s answered %d, want %d: %s",
				tc.path, tc.body, rec.Code, tc.status, rec.Body.String())
		}
	}
}

func TestRunTicketStopsShort(t *testing.T) {
	server, _ := newServer(t)

	var result struct {
		Walked int    `json:"walked"`
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	postJSON(t, server, "/api/tickets/"+seed.OpenTicketID+"/run", `{"steps":9}`,
		http.StatusMultiStatus, &result)
	if result.Walked != 4 {
		t.Fatalf("the run walked %d steps, want 4", result.Walked)
	}
	if result.Code != string(errs.CodeTicketClosed) {
		t.Errorf("the run stopped with %q", result.Code)
	}
	if result.Detail == "" {
		t.Error("the run reported no detail")
	}
}

func TestAdvanceBatch(t *testing.T) {
	server, _ := newServer(t)

	var result struct {
		Submitted int `json:"submitted"`
		Walked    int `json:"walked"`
		Refused   int `json:"refused"`
		Outcomes  []struct {
			TicketID string     `json:"ticket_id"`
			Step     model.Step `json:"step"`
			Code     string     `json:"code"`
		} `json:"outcomes"`
		PeakBenches int `json:"peak_benches"`
	}
	body := `{"tickets":["` + seed.OpenTicketID + `","` + seed.HeldTicketID +
		`","` + seed.ClosedTicketID + `","TK-9999"]}`
	postJSON(t, server, "/api/tickets/advance", body, http.StatusMultiStatus, &result)
	if result.Submitted != 4 || result.Walked != 1 || result.Refused != 3 {
		t.Fatalf("the batch = %+v", result)
	}
	if result.PeakBenches != 1 {
		t.Errorf("peak benches = %d, want 1", result.PeakBenches)
	}
	if result.Outcomes[0].Step != model.StepDeacid || result.Outcomes[0].Code != "" {
		t.Errorf("the first outcome = %+v", result.Outcomes[0])
	}
	if result.Outcomes[3].Code != string(errs.CodeTicketNotFound) {
		t.Errorf("the last outcome = %+v", result.Outcomes[3])
	}
}

func TestAdvanceBatchAllWalked(t *testing.T) {
	server, _ := newServer(t)

	var result struct {
		Walked  int `json:"walked"`
		Refused int `json:"refused"`
	}
	postJSON(t, server, "/api/tickets/advance",
		`{"tickets":["`+seed.OpenTicketID+`"]}`, http.StatusOK, &result)
	if result.Walked != 1 || result.Refused != 0 {
		t.Fatalf("the batch = %+v", result)
	}
}

func TestAdvanceBatchBadBody(t *testing.T) {
	server, _ := newServer(t)

	rec := do(t, server, http.MethodPost, "/api/tickets/advance", `{"ticket":"TK-0001"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a body with an unknown field answered %d: %s", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != string(errs.CodeBadRequest) {
		t.Errorf("code = %q", got)
	}
}

func TestLedgerPapers(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			PaperCode string `json:"paper_code"`
			Name      string `json:"name"`
			Draws     int    `json:"draws"`
			Sheets    int    `json:"sheets"`
			Grams     int    `json:"grams"`
			Tickets   int    `json:"tickets"`
		} `json:"items"`
		Totals struct {
			Draws   int `json:"draws"`
			Sheets  int `json:"sheets"`
			Grams   int `json:"grams"`
			Papers  int `json:"papers"`
			Tickets int `json:"tickets"`
		} `json:"totals"`
	}
	getJSON(t, server, "/api/ledger/papers", &body)
	if body.Count != 1 {
		t.Fatalf("ledger lines = %d, want 1", body.Count)
	}
	row := body.Items[0]
	if row.PaperCode != "P-MA-08" || row.Draws != 1 || row.Sheets != 12 || row.Grams != 108 {
		t.Errorf("the ledger line = %+v", row)
	}
	if row.Name != "薄麻纸" || row.Tickets != 1 {
		t.Errorf("the ledger line names %q for %d tickets", row.Name, row.Tickets)
	}
	if body.Totals.Sheets != 12 || body.Totals.Grams != 108 || body.Totals.Papers != 1 {
		t.Errorf("the totals = %+v", body.Totals)
	}
}

func TestLedgerSteps(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			Step      model.Step `json:"step"`
			StepLabel string     `json:"step_label"`
			Draws     int        `json:"draws"`
			Sheets    int        `json:"sheets"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/ledger/steps", &body)
	if body.Count != 1 {
		t.Fatalf("step lines = %d, want 1", body.Count)
	}
	if body.Items[0].Step != model.StepInfill || body.Items[0].Sheets != 12 {
		t.Errorf("the step line = %+v", body.Items[0])
	}
	if body.Items[0].StepLabel != model.StepLabel(model.StepInfill) {
		t.Errorf("the step label = %q", body.Items[0].StepLabel)
	}
}

func TestLedgerShelves(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			PaperCode string `json:"paper_code"`
			Sheets    int    `json:"sheets"`
			Drawn     int    `json:"drawn"`
			Low       bool   `json:"low"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/ledger/shelves", &body)
	if body.Count != len(seed.Papers()) {
		t.Fatalf("shelf lines = %d, want %d", body.Count, len(seed.Papers()))
	}

	low := 0
	for _, item := range body.Items {
		if item.Low {
			low++
			if item.PaperCode != "P-ZH-15" {
				t.Errorf("%s counts as running low", item.PaperCode)
			}
		}
		if item.PaperCode == "P-MA-08" && (item.Sheets != 388 || item.Drawn != 12) {
			t.Errorf("the P-MA-08 shelf = %+v", item)
		}
	}
	if low != 1 {
		t.Errorf("shelves running low = %d, want 1", low)
	}
}

func TestLedgerFilteredByTicket(t *testing.T) {
	server, _ := newServer(t)

	var body listBody
	getJSON(t, server, "/api/ledger/papers?ticket_id="+seed.OpenTicketID, &body)
	if body.Count != 0 {
		t.Errorf("TK-0001 has %d ledger lines, want 0", body.Count)
	}

	var closed listBody
	getJSON(t, server, "/api/ledger/papers?ticket_id="+seed.ClosedTicketID, &closed)
	if closed.Count != 1 {
		t.Errorf("TK-0003 has %d ledger lines, want 1", closed.Count)
	}
}

func TestOverview(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Volumes          int `json:"volumes"`
		SealedVolumes    int `json:"sealed_volumes"`
		Tickets          int `json:"tickets"`
		OpenTickets      int `json:"open_tickets"`
		ClosedTickets    int `json:"closed_tickets"`
		HeldTickets      int `json:"held_tickets"`
		StepsWalked      int `json:"steps_walked"`
		Benches          int `json:"benches"`
		BusyBenches      int `json:"busy_benches"`
		Papers           int `json:"papers"`
		SheetsLeft       int `json:"sheets_left"`
		SheetsDrawn      int `json:"sheets_drawn"`
		Vaults           int `json:"vaults"`
		VaultsOutOfRange int `json:"vaults_out_of_range"`
		Progress         int `json:"progress"`
	}
	getJSON(t, server, "/api/report/overview", &body)

	want := map[string][2]int{
		"volumes":             {body.Volumes, 7},
		"sealed_volumes":      {body.SealedVolumes, 1},
		"tickets":             {body.Tickets, 3},
		"open_tickets":        {body.OpenTickets, 1},
		"closed_tickets":      {body.ClosedTickets, 1},
		"held_tickets":        {body.HeldTickets, 1},
		"steps_walked":        {body.StepsWalked, 9},
		"benches":             {body.Benches, 4},
		"busy_benches":        {body.BusyBenches, 0},
		"papers":              {body.Papers, 7},
		"sheets_left":         {body.SheetsLeft, 1484},
		"sheets_drawn":        {body.SheetsDrawn, 12},
		"vaults":              {body.Vaults, 3},
		"vaults_out_of_range": {body.VaultsOutOfRange, 1},
		"progress":            {body.Progress, 50},
	}
	for name, pair := range want {
		if pair[0] != pair[1] {
			t.Errorf("%s = %d, want %d", name, pair[0], pair[1])
		}
	}
}

func TestGrades(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			Grade      model.Grade `json:"grade"`
			GradeLabel string      `json:"grade_label"`
			Volumes    int         `json:"volumes"`
			Leaves     int         `json:"leaves"`
			Tickets    int         `json:"tickets"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/report/grades", &body)
	if body.Count != 3 {
		t.Fatalf("grade rows = %d, want 3", body.Count)
	}
	if body.Items[0].Grade != model.GradeLight || body.Items[2].Grade != model.GradeHeavy {
		t.Fatalf("the grades came back as %q .. %q", body.Items[0].Grade, body.Items[2].Grade)
	}
	if body.Items[0].Volumes != 3 || body.Items[0].Leaves != 410 {
		t.Errorf("the light row = %+v", body.Items[0])
	}
	if body.Items[1].Volumes != 2 || body.Items[1].Tickets != 1 {
		t.Errorf("the medium row = %+v", body.Items[1])
	}
	if body.Items[2].Volumes != 2 || body.Items[2].Leaves != 48 {
		t.Errorf("the heavy row = %+v", body.Items[2])
	}
}

func TestBenches(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			BenchID string       `json:"bench_id"`
			Name    string       `json:"name"`
			Steps   []model.Step `json:"steps"`
			Busy    bool         `json:"busy"`
			Holder  string       `json:"holder"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/report/benches", &body)
	if body.Count != 4 {
		t.Fatalf("bench rows = %d, want 4", body.Count)
	}
	for _, item := range body.Items {
		if item.Busy || item.Holder != "" {
			t.Errorf("%s is busy while nothing is running: %+v", item.BenchID, item)
		}
	}
	if body.Items[0].BenchID != "B-01" || len(body.Items[0].Steps) != 2 {
		t.Errorf("the first bench = %+v", body.Items[0])
	}
}

func TestVaults(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			VaultID      string `json:"vault_id"`
			Name         string `json:"name"`
			CelsiusLabel string `json:"celsius_label"`
			Humidity     int    `json:"humidity"`
			InRange      bool   `json:"in_range"`
			Volumes      int    `json:"volumes"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/report/vaults", &body)
	if body.Count != 3 {
		t.Fatalf("vault rows = %d, want 3", body.Count)
	}
	// The store rooms outside their range come first.
	if body.Items[0].VaultID != "VA-C" || body.Items[0].InRange {
		t.Fatalf("the first vault = %+v", body.Items[0])
	}
	if body.Items[0].CelsiusLabel != "23.5℃" || body.Items[0].Humidity != 67 {
		t.Errorf("the VA-C reading = %+v", body.Items[0])
	}
	if body.Items[1].VaultID != "VA-A" || body.Items[1].Volumes != 3 {
		t.Errorf("the second vault = %+v", body.Items[1])
	}
	if body.Items[2].VaultID != "VA-B" || !body.Items[2].InRange {
		t.Errorf("the third vault = %+v", body.Items[2])
	}
}

func TestQueue(t *testing.T) {
	server, _ := newServer(t)

	var body struct {
		Count int `json:"count"`
		Items []struct {
			ID   string     `json:"id"`
			Next model.Step `json:"next"`
		} `json:"items"`
	}
	getJSON(t, server, "/api/report/queue", &body)
	if body.Count != 1 {
		t.Fatalf("the queue holds %d tickets, want 1", body.Count)
	}
	if body.Items[0].ID != seed.OpenTicketID || body.Items[0].Next != model.StepDeacid {
		t.Errorf("the head of the queue = %+v", body.Items[0])
	}
}

func TestUnknownRoute(t *testing.T) {
	server, _ := newServer(t)

	rec := do(t, server, http.MethodGet, "/api/nothing", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("an unknown route answered %d", rec.Code)
	}
}

func TestWrongMethod(t *testing.T) {
	server, _ := newServer(t)

	rec := do(t, server, http.MethodPost, "/api/volumes", `{}`)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST on a listing answered %d", rec.Code)
	}
}
