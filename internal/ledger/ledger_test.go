package ledger_test

import (
	"errors"
	"testing"

	"guji/internal/errs"
	"guji/internal/ledger"
	"guji/internal/model"
	"guji/internal/seed"
	"guji/internal/store"
)

// newService builds a ledger service on the demo data set.
func newService(t *testing.T) (*ledger.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return ledger.New(st), st
}

func TestByPaperOfTheSeededLedger(t *testing.T) {
	service, _ := newService(t)
	rows := service.ByPaper("")
	if len(rows) != 1 {
		t.Fatalf("the ledger holds %d line(s), want 1: %+v", len(rows), rows)
	}
	want := ledger.PaperUse{
		PaperCode: "P-MA-08", Name: "薄麻纸",
		Draws: 1, Sheets: 12, Grams: 108, Tickets: 1,
	}
	if rows[0] != want {
		t.Fatalf("the line = %+v, want %+v", rows[0], want)
	}
}

func TestByPaperOfOneTicket(t *testing.T) {
	service, _ := newService(t)
	if got := len(service.ByPaper(seed.ClosedTicketID)); got != 1 {
		t.Errorf("the finished ticket holds %d line(s), want 1", got)
	}
	if got := len(service.ByPaper(seed.OpenTicketID)); got != 0 {
		t.Errorf("the open ticket has drawn nothing but holds %d line(s)", got)
	}
	if got := service.ByPaper("TK-9999"); len(got) != 0 || got == nil {
		t.Errorf("an unknown ticket = %+v, want an empty list", got)
	}
}

func TestByPaperOrdersTheHeaviestUseFirst(t *testing.T) {
	service, st := newService(t)
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 30,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0002", Step: model.StepInfill, PaperCode: "P-PI-14", Sheets: 5,
	})

	rows := service.ByPaper("")
	want := []string{"P-MA-12", "P-MA-08", "P-PI-14"}
	if len(rows) != len(want) {
		t.Fatalf("the ledger holds %d line(s), want %d: %+v", len(rows), len(want), rows)
	}
	for i := range want {
		if rows[i].PaperCode != want[i] {
			t.Errorf("line %d = %q, want %q", i, rows[i].PaperCode, want[i])
		}
	}
	for i := 1; i < len(rows); i++ {
		if rows[i-1].Sheets < rows[i].Sheets {
			t.Fatalf("the lines are not ordered: %+v", rows)
		}
	}
}

func TestByPaperCountsTheTicketsOnce(t *testing.T) {
	service, st := newService(t)
	// The same ticket draws the same paper twice; that is two draws but one ticket.
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 10,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepBind, PaperCode: "P-MA-12", Sheets: 4,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0002", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 6,
	})

	for _, row := range service.ByPaper("") {
		if row.PaperCode != "P-MA-12" {
			continue
		}
		if row.Draws != 3 {
			t.Errorf("Draws = %d, want 3", row.Draws)
		}
		if row.Tickets != 2 {
			t.Errorf("Tickets = %d, want 2", row.Tickets)
		}
		if row.Sheets != 20 {
			t.Errorf("Sheets = %d, want 20", row.Sheets)
		}
		// P-MA-12 weighs 12 grams a sheet.
		if row.Grams != 240 {
			t.Errorf("Grams = %d, want 240", row.Grams)
		}
		return
	}
	t.Fatal("the ledger never mentioned P-MA-12")
}

func TestByStepOfTheSeededLedger(t *testing.T) {
	service, _ := newService(t)
	rows := service.ByStep("")
	if len(rows) != 1 {
		t.Fatalf("the ledger holds %d step line(s), want 1: %+v", len(rows), rows)
	}
	want := ledger.StepUse{Step: model.StepInfill, StepLabel: "补纸", Draws: 1, Sheets: 12}
	if rows[0] != want {
		t.Fatalf("the line = %+v, want %+v", rows[0], want)
	}
}

func TestByStepKeepsTheOrderOfTheRun(t *testing.T) {
	service, st := newService(t)
	// Write the draws down out of order; the ledger still reports them in run order.
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepBind, PaperCode: "P-MA-12", Sheets: 2,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepClean, PaperCode: "P-MA-12", Sheets: 1,
	})

	rows := service.ByStep("")
	want := []model.Step{model.StepClean, model.StepInfill, model.StepBind}
	if len(rows) != len(want) {
		t.Fatalf("the ledger holds %d step line(s), want %d: %+v", len(rows), len(want), rows)
	}
	for i := range want {
		if rows[i].Step != want[i] {
			t.Errorf("line %d = %q, want %q", i, rows[i].Step, want[i])
		}
	}
}

func TestByStepOfAnEmptyLedger(t *testing.T) {
	service, _ := newService(t)
	if got := service.ByStep(seed.OpenTicketID); len(got) != 0 || got == nil {
		t.Fatalf("ByStep = %+v, want an empty list", got)
	}
}

func TestSum(t *testing.T) {
	service, _ := newService(t)
	want := ledger.Totals{Draws: 1, Sheets: 12, Grams: 108, Papers: 1, Tickets: 1}
	if got := service.Sum(""); got != want {
		t.Fatalf("Sum = %+v, want %+v", got, want)
	}
}

func TestSumFollowsANewDraw(t *testing.T) {
	service, st := newService(t)
	before := service.Sum("")
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 10,
	})
	after := service.Sum("")
	if after.Draws != before.Draws+1 {
		t.Errorf("Draws went from %d to %d", before.Draws, after.Draws)
	}
	if after.Sheets != before.Sheets+10 {
		t.Errorf("Sheets went from %d to %d", before.Sheets, after.Sheets)
	}
	if after.Grams != before.Grams+120 {
		t.Errorf("Grams went from %d to %d", before.Grams, after.Grams)
	}
	if after.Papers != before.Papers+1 {
		t.Errorf("Papers went from %d to %d", before.Papers, after.Papers)
	}
	if after.Tickets != 2 {
		t.Errorf("Tickets = %d, want 2", after.Tickets)
	}
}

func TestSumOfAnEmptyLedger(t *testing.T) {
	service, _ := newService(t)
	if got := service.Sum(seed.OpenTicketID); got != (ledger.Totals{}) {
		t.Fatalf("Sum = %+v", got)
	}
}

func TestShelves(t *testing.T) {
	service, _ := newService(t)
	shelves := service.Shelves()
	if len(shelves) != 7 {
		t.Fatalf("the store room holds %d kind(s) of paper, want 7", len(shelves))
	}

	want := map[string]struct {
		sheets int
		drawn  int
		low    bool
	}{
		"P-MA-08": {388, 12, false},
		"P-MA-12": {260, 0, false},
		"P-MA-16": {120, 0, false},
		"P-PI-10": {300, 0, false},
		"P-PI-14": {180, 0, false},
		"P-ZH-11": {220, 0, false},
		"P-ZH-15": {16, 0, true},
	}
	for _, shelf := range shelves {
		expected, ok := want[shelf.PaperCode]
		if !ok {
			t.Errorf("the shelf report holds an unexpected paper %q", shelf.PaperCode)
			continue
		}
		if shelf.Sheets != expected.sheets {
			t.Errorf("%s: Sheets = %d, want %d", shelf.PaperCode, shelf.Sheets, expected.sheets)
		}
		if shelf.Drawn != expected.drawn {
			t.Errorf("%s: Drawn = %d, want %d", shelf.PaperCode, shelf.Drawn, expected.drawn)
		}
		if shelf.Low != expected.low {
			t.Errorf("%s: Low = %v, want %v", shelf.PaperCode, shelf.Low, expected.low)
		}
		if shelf.Name == "" {
			t.Errorf("%s has no name", shelf.PaperCode)
		}
		delete(want, shelf.PaperCode)
	}
	for code := range want {
		t.Errorf("the shelf report never mentioned %s", code)
	}
}

func TestShelvesIsSortedByCode(t *testing.T) {
	service, _ := newService(t)
	shelves := service.Shelves()
	for i := 1; i < len(shelves); i++ {
		if shelves[i-1].PaperCode >= shelves[i].PaperCode {
			t.Fatalf("the shelf report is not sorted: %s then %s",
				shelves[i-1].PaperCode, shelves[i].PaperCode)
		}
	}
}

func TestLowWater(t *testing.T) {
	if ledger.LowWater != 20 {
		t.Fatalf("LowWater = %d, want 20", ledger.LowWater)
	}
}

func TestUse(t *testing.T) {
	service, _ := newService(t)
	row, err := service.Use("P-MA-08")
	if err != nil {
		t.Fatalf("Use returned %v", err)
	}
	if row.Sheets != 12 || row.Draws != 1 {
		t.Fatalf("the line = %+v", row)
	}
	if _, err := service.Use("P-NOPE"); !errors.Is(err, errs.PaperNotFound) {
		t.Errorf("Use of an unknown paper returned %v", err)
	}
	if _, err := service.Use("P-MA-12"); !errors.Is(err, errs.PaperNotFound) {
		t.Errorf("Use of a paper with no draws returned %v", err)
	}
}
