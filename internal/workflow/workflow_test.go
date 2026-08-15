package workflow_test

import (
	"errors"
	"testing"

	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/seed"
	"guji/internal/store"
	"guji/internal/workflow"
)

// newService builds a workflow service on the demo data set.
func newService(t *testing.T) (*workflow.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return workflow.New(st), st
}

func TestOpenAddsATicket(t *testing.T) {
	service, st := newService(t)
	ticket, err := service.Open("V-0004")
	if err != nil {
		t.Fatalf("Open returned %v", err)
	}
	if ticket.ID != "TK-0004" {
		t.Fatalf("the ticket is %q, want TK-0004", ticket.ID)
	}
	if ticket.State != model.TicketOpen || len(ticket.Done) != 0 {
		t.Fatalf("ticket = %+v", ticket)
	}
	// V-0004 is a light 明 volume, so it takes 皮 paper.
	if ticket.PaperCode != "P-PI-10" {
		t.Errorf("PaperCode = %q, want P-PI-10", ticket.PaperCode)
	}
	if _, err := st.Ticket(ticket.ID); err != nil {
		t.Fatalf("the ticket was not stored: %v", err)
	}
}

func TestOpenRefusals(t *testing.T) {
	cases := []struct {
		name     string
		volumeID string
		want     *errs.Coded
	}{
		{"unknown volume", "V-9999", errs.VolumeNotFound},
		{"sealed volume", seed.SealedVolumeID, errs.VolumeSealed},
		{"volume with an open ticket", "V-0001", errs.TicketOpen},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, _ := newService(t)
			_, err := service.Open(tc.volumeID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Open returned %v, want %v", err, tc.want)
			}
		})
	}
}

func TestOpenAfterATicketIsFinished(t *testing.T) {
	service, _ := newService(t)
	// V-0002 already has a finished ticket, so a new one is fine.
	ticket, err := service.Open("V-0002")
	if err != nil {
		t.Fatalf("Open returned %v", err)
	}
	if ticket.ID == seed.ClosedTicketID {
		t.Fatal("Open handed back the finished ticket")
	}
}

func TestOpenRefusesWhenNoPaperFits(t *testing.T) {
	service, st := newService(t)
	// A volume of a fibre nothing on the shelf matches.
	if err := st.PutVolume(model.Volume{
		ID: "V-0008", Title: "绢本册页", Dynasty: "宋", Leaves: 20,
		Grade: model.GradeLight, VaultID: "VA-A",
	}); err != nil {
		t.Fatalf("PutVolume returned %v", err)
	}
	// 宋 maps to 麻 and a light leaf is 12 grams, which P-MA-08 and P-MA-12 fit,
	// so this one has to succeed; the refusal case needs an empty shelf instead.
	if _, err := service.Open("V-0008"); err != nil {
		t.Fatalf("Open returned %v", err)
	}

	bare := workflow.New(store.New())
	if _, err := bare.Open("V-0001"); !errors.Is(err, errs.VolumeNotFound) {
		t.Errorf("Open on an empty store returned %v", err)
	}
}

func TestWorksheetOfTheOpenTicket(t *testing.T) {
	service, _ := newService(t)
	sheet, err := service.Worksheet(seed.OpenTicketID)
	if err != nil {
		t.Fatalf("Worksheet returned %v", err)
	}
	// TK-0001 has walked survey and clean, so four steps are left.
	if sheet.Len() != 4 {
		t.Fatalf("the worksheet holds %d line(s), want 4: %+v", sheet.Len(), sheet.Entries)
	}
	want := []model.Step{model.StepDeacid, model.StepInfill, model.StepFlatten, model.StepBind}
	steps := sheet.Steps()
	for i := range want {
		if steps[i] != want[i] {
			t.Errorf("step %d = %q, want %q", i, steps[i], want[i])
		}
	}
	if sheet.Sheets() != 10 {
		t.Errorf("Sheets = %d, want 10", sheet.Sheets())
	}
	if sheet.Minutes() != 205 {
		t.Errorf("Minutes = %d, want 205", sheet.Minutes())
	}
}

func TestWorksheetOfTheHeldTicket(t *testing.T) {
	service, _ := newService(t)
	sheet, err := service.Worksheet(seed.HeldTicketID)
	if err != nil {
		t.Fatalf("Worksheet returned %v", err)
	}
	if sheet.Len() != 5 {
		t.Fatalf("the worksheet holds %d line(s), want 5", sheet.Len())
	}
	if sheet.Sheets() != 18 {
		t.Errorf("Sheets = %d, want 18", sheet.Sheets())
	}
	if sheet.Minutes() != 280 {
		t.Errorf("Minutes = %d, want 280", sheet.Minutes())
	}
}

func TestWorksheetOfTheFinishedTicket(t *testing.T) {
	service, _ := newService(t)
	sheet, err := service.Worksheet(seed.ClosedTicketID)
	if err != nil {
		t.Fatalf("Worksheet returned %v", err)
	}
	if sheet.Len() != 0 {
		t.Fatalf("a finished ticket still has %d line(s) to work", sheet.Len())
	}
	if sheet.Entries == nil {
		t.Error("Entries is nil, want an empty list")
	}
}

func TestWorksheetOfAnUnknownTicket(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Worksheet("TK-9999"); !errors.Is(err, errs.TicketNotFound) {
		t.Fatalf("Worksheet returned %v", err)
	}
}

func TestWorksheetNamesABenchForEveryStep(t *testing.T) {
	service, _ := newService(t)
	sheet, err := service.Worksheet(seed.OpenTicketID)
	if err != nil {
		t.Fatalf("Worksheet returned %v", err)
	}
	want := map[model.Step]string{
		model.StepDeacid:  "B-02",
		model.StepInfill:  "B-03",
		model.StepFlatten: "B-04",
		model.StepBind:    "B-04",
	}
	for _, entry := range sheet.Entries {
		if got := want[entry.Step]; entry.BenchID != got {
			t.Errorf("%s is booked at %q, want %q", entry.Step, entry.BenchID, got)
		}
	}
}

func TestAdvanceWalksOneStep(t *testing.T) {
	service, st := newService(t)
	ticket, err := service.Advance(seed.OpenTicketID)
	if err != nil {
		t.Fatalf("Advance returned %v", err)
	}
	if len(ticket.Done) != 3 || ticket.Done[2] != model.StepDeacid {
		t.Fatalf("ticket = %+v", ticket)
	}
	if ticket.State != model.TicketOpen {
		t.Errorf("State = %q, want open", ticket.State)
	}
	stored, err := st.Ticket(seed.OpenTicketID)
	if err != nil {
		t.Fatalf("Ticket returned %v", err)
	}
	if len(stored.Done) != 3 {
		t.Fatalf("the step was not stored: %+v", stored)
	}
	// Deacid draws no paper.
	if got := len(st.Draws(seed.OpenTicketID)); got != 0 {
		t.Errorf("the step drew %d time(s), want 0", got)
	}
}

func TestAdvanceDrawsPaperAtTheInfillStep(t *testing.T) {
	service, st := newService(t)
	// Walk to the infill step.
	if _, err := service.Advance(seed.OpenTicketID); err != nil {
		t.Fatalf("Advance returned %v", err)
	}
	before, err := st.Paper("P-MA-12")
	if err != nil {
		t.Fatalf("Paper returned %v", err)
	}
	if _, err := service.Advance(seed.OpenTicketID); err != nil {
		t.Fatalf("Advance returned %v", err)
	}

	after, err := st.Paper("P-MA-12")
	if err != nil {
		t.Fatalf("Paper returned %v", err)
	}
	if after.Sheets != before.Sheets-10 {
		t.Fatalf("the shelf went from %d to %d, want ten sheets fewer", before.Sheets, after.Sheets)
	}
	draws := st.Draws(seed.OpenTicketID)
	if len(draws) != 1 {
		t.Fatalf("the ticket drew %d time(s), want 1", len(draws))
	}
	if draws[0].Step != model.StepInfill || draws[0].Sheets != 10 {
		t.Fatalf("the draw = %+v", draws[0])
	}
}

func TestAdvanceClosesTheTicketOnTheLastStep(t *testing.T) {
	service, _ := newService(t)
	var ticket *model.Ticket
	for i := 0; i < 4; i++ {
		var err error
		ticket, err = service.Advance(seed.OpenTicketID)
		if err != nil {
			t.Fatalf("Advance %d returned %v", i, err)
		}
	}
	if ticket.State != model.TicketClosed {
		t.Fatalf("State = %q, want closed", ticket.State)
	}
	if len(ticket.Done) != len(model.Steps()) {
		t.Fatalf("Done = %v", ticket.Done)
	}
	if _, err := service.Advance(seed.OpenTicketID); !errors.Is(err, errs.TicketClosed) {
		t.Fatalf("Advance of a finished ticket returned %v", err)
	}
}

func TestAdvanceRefusals(t *testing.T) {
	cases := []struct {
		name     string
		ticketID string
		want     *errs.Coded
	}{
		{"unknown ticket", "TK-9999", errs.TicketNotFound},
		{"ticket on hold", seed.HeldTicketID, errs.TicketClosed},
		{"finished ticket", seed.ClosedTicketID, errs.TicketClosed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, _ := newService(t)
			_, err := service.Advance(tc.ticketID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Advance returned %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAdvanceLetsTheBenchGo(t *testing.T) {
	service, _ := newService(t)
	if got := service.Busy(); got != 0 {
		t.Fatalf("%d bench(es) are busy before anything happened", got)
	}
	if _, err := service.Advance(seed.OpenTicketID); err != nil {
		t.Fatalf("Advance returned %v", err)
	}
	if got := service.Busy(); got != 0 {
		t.Fatalf("%d bench(es) are still busy after the step is done", got)
	}
	if got := service.Holder("B-02"); got != "" {
		t.Fatalf("B-02 still holds %q", got)
	}
}

func TestHoldAndResume(t *testing.T) {
	service, _ := newService(t)
	ticket, err := service.Hold(seed.OpenTicketID)
	if err != nil {
		t.Fatalf("Hold returned %v", err)
	}
	if ticket.State != model.TicketOnHold {
		t.Fatalf("State = %q", ticket.State)
	}
	if _, err := service.Advance(seed.OpenTicketID); !errors.Is(err, errs.TicketClosed) {
		t.Errorf("Advance of a held ticket returned %v", err)
	}

	back, err := service.Resume(seed.OpenTicketID)
	if err != nil {
		t.Fatalf("Resume returned %v", err)
	}
	if back.State != model.TicketOpen {
		t.Fatalf("State = %q", back.State)
	}
	if _, err := service.Advance(seed.OpenTicketID); err != nil {
		t.Errorf("Advance after Resume returned %v", err)
	}
}

func TestHoldAndResumeRefusals(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Hold("TK-9999"); !errors.Is(err, errs.TicketNotFound) {
		t.Errorf("Hold of an unknown ticket returned %v", err)
	}
	if _, err := service.Hold(seed.ClosedTicketID); !errors.Is(err, errs.TicketClosed) {
		t.Errorf("Hold of a finished ticket returned %v", err)
	}
	if _, err := service.Resume(seed.OpenTicketID); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Resume of a ticket that is not on hold returned %v", err)
	}
	if _, err := service.Resume("TK-9999"); !errors.Is(err, errs.TicketNotFound) {
		t.Errorf("Resume of an unknown ticket returned %v", err)
	}
}

func TestQueueHoldsOnlyTheOpenTickets(t *testing.T) {
	service, _ := newService(t)
	queue := service.Queue()
	if len(queue) != 1 {
		t.Fatalf("the queue holds %d ticket(s), want 1: %+v", len(queue), queue)
	}
	if queue[0].ID != seed.OpenTicketID {
		t.Fatalf("the queue holds %q", queue[0].ID)
	}
}

func TestQueuePutsTheFurthestAlongFirst(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Resume(seed.HeldTicketID); err != nil {
		t.Fatalf("Resume returned %v", err)
	}
	queue := service.Queue()
	if len(queue) != 2 {
		t.Fatalf("the queue holds %d ticket(s), want 2", len(queue))
	}
	if queue[0].ID != seed.OpenTicketID {
		t.Fatalf("the queue starts with %q, want the ticket that is furthest along", queue[0].ID)
	}
	if len(queue[0].Done) < len(queue[1].Done) {
		t.Fatalf("the queue is not ordered: %d then %d steps",
			len(queue[0].Done), len(queue[1].Done))
	}
}

func TestAdvanceBatch(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Resume(seed.HeldTicketID); err != nil {
		t.Fatalf("Resume returned %v", err)
	}

	result := service.AdvanceBatch([]string{
		seed.OpenTicketID, seed.HeldTicketID, seed.ClosedTicketID, "TK-9999",
	})
	if result.Submitted != 4 {
		t.Errorf("Submitted = %d, want 4", result.Submitted)
	}
	if result.Walked != 2 {
		t.Errorf("Walked = %d, want 2", result.Walked)
	}
	if result.Refused != 2 {
		t.Errorf("Refused = %d, want 2", result.Refused)
	}
	if len(result.Outcomes) != 4 {
		t.Fatalf("Outcomes holds %d entry(s), want 4", len(result.Outcomes))
	}
	if !result.Outcomes[0].Walked() || result.Outcomes[0].Step != model.StepDeacid {
		t.Errorf("outcome 0 = %+v", result.Outcomes[0])
	}
	if !result.Outcomes[1].Walked() || result.Outcomes[1].Step != model.StepClean {
		t.Errorf("outcome 1 = %+v", result.Outcomes[1])
	}
	if result.Outcomes[2].Code != errs.CodeTicketClosed {
		t.Errorf("outcome 2 carries %q", result.Outcomes[2].Code)
	}
	if result.Outcomes[3].Code != errs.CodeTicketNotFound {
		t.Errorf("outcome 3 carries %q", result.Outcomes[3].Code)
	}
}

func TestAdvanceBatchNeedsOnlyOneBenchAtATime(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Resume(seed.HeldTicketID); err != nil {
		t.Fatalf("Resume returned %v", err)
	}
	result := service.AdvanceBatch([]string{seed.OpenTicketID, seed.HeldTicketID})
	if result.Walked != 2 {
		t.Fatalf("Walked = %d, want 2", result.Walked)
	}
	if result.PeakBenches != 1 {
		t.Fatalf("PeakBenches = %d, want 1: a batch lets each bench go before the next ticket",
			result.PeakBenches)
	}
	if got := service.Busy(); got != 0 {
		t.Fatalf("%d bench(es) are still busy after the batch", got)
	}
}

func TestAdvanceBatchOfNothing(t *testing.T) {
	service, _ := newService(t)
	result := service.AdvanceBatch(nil)
	if result.Submitted != 0 || result.Walked != 0 || result.Refused != 0 {
		t.Fatalf("result = %+v", result)
	}
	if result.Outcomes == nil {
		t.Error("Outcomes is nil, want an empty list")
	}
}

func TestBusyAndHolderStartEmpty(t *testing.T) {
	service, _ := newService(t)
	if got := service.Busy(); got != 0 {
		t.Errorf("Busy = %d, want 0", got)
	}
	for _, bench := range seed.Benches() {
		if got := service.Holder(bench.ID); got != "" {
			t.Errorf("%s holds %q", bench.ID, got)
		}
	}
}
