package ledger_test

import (
	"testing"

	"guji/internal/ledger"
	"guji/internal/model"
	"guji/internal/seed"
	"guji/internal/store"
)

// The tests in this file pin the numbers on the paper draw ledger.
//
// 台账是把领用记录一条条累加出来的。累加器放在 map 里，而 map 里存的是值不是指针：
// 取出来改完必须按同一个键写回去，否则 map 里那一行永远停在初始状态，
// 行数看着对、名字看着对，数字全是零。

func TestLedgerUsageCountsTheSeededDraw(t *testing.T) {
	service, _ := newService(t)
	rows := service.ByPaper("")
	if len(rows) != 1 {
		t.Fatalf("the ledger holds %d line(s), want 1: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.PaperCode != "P-MA-08" {
		t.Fatalf("the line is about %q", row.PaperCode)
	}
	if row.Draws != 1 {
		t.Errorf("Draws = %d, want 1: one draw is on the books", row.Draws)
	}
	if row.Sheets != 12 {
		t.Errorf("Sheets = %d, want 12", row.Sheets)
	}
	if row.Grams != 108 {
		t.Errorf("Grams = %d, want 108: twelve sheets of nine grams", row.Grams)
	}
	if row.Tickets != 1 {
		t.Errorf("Tickets = %d, want 1", row.Tickets)
	}
}

func TestLedgerUsageIsNotZero(t *testing.T) {
	service, _ := newService(t)
	for _, row := range service.ByPaper("") {
		if row.Draws == 0 {
			t.Errorf("%s: the ledger counted no draws even though it has a line", row.PaperCode)
		}
		if row.Sheets == 0 {
			t.Errorf("%s: the ledger counted no sheets", row.PaperCode)
		}
		if row.Grams == 0 {
			t.Errorf("%s: the ledger counted no weight", row.PaperCode)
		}
		if row.Tickets == 0 {
			t.Errorf("%s: the ledger counted no tickets", row.PaperCode)
		}
	}
}

func TestLedgerUsageAddsSeveralDrawsOfOnePaperUp(t *testing.T) {
	service, st := newService(t)
	// Three more draws of the same paper by two tickets.
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-08", Sheets: 5,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepBind, PaperCode: "P-MA-08", Sheets: 3,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0002", Step: model.StepInfill, PaperCode: "P-MA-08", Sheets: 4,
	})

	rows := service.ByPaper("")
	if len(rows) != 1 {
		t.Fatalf("the ledger holds %d line(s), want 1: %+v", len(rows), rows)
	}
	row := rows[0]
	if row.Draws != 4 {
		t.Errorf("Draws = %d, want 4", row.Draws)
	}
	if row.Sheets != 24 {
		t.Errorf("Sheets = %d, want 24: 12 + 5 + 3 + 4", row.Sheets)
	}
	if row.Grams != 216 {
		t.Errorf("Grams = %d, want 216: 24 sheets of nine grams", row.Grams)
	}
	if row.Tickets != 3 {
		t.Errorf("Tickets = %d, want 3", row.Tickets)
	}
}

func TestLedgerUsageKeepsThePapersApart(t *testing.T) {
	service, st := newService(t)
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 10,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0002", Step: model.StepInfill, PaperCode: "P-PI-14", Sheets: 18,
	})

	want := map[string]struct {
		draws  int
		sheets int
		grams  int
	}{
		"P-MA-08": {1, 12, 108},
		"P-MA-12": {1, 10, 120},
		"P-PI-14": {1, 18, 252},
	}
	rows := service.ByPaper("")
	if len(rows) != len(want) {
		t.Fatalf("the ledger holds %d line(s), want %d: %+v", len(rows), len(want), rows)
	}
	for _, row := range rows {
		expected, ok := want[row.PaperCode]
		if !ok {
			t.Errorf("the ledger holds an unexpected paper %q", row.PaperCode)
			continue
		}
		if row.Draws != expected.draws || row.Sheets != expected.sheets || row.Grams != expected.grams {
			t.Errorf("%s = draws %d sheets %d grams %d, want %d/%d/%d",
				row.PaperCode, row.Draws, row.Sheets, row.Grams,
				expected.draws, expected.sheets, expected.grams)
		}
		delete(want, row.PaperCode)
	}
	for code := range want {
		t.Errorf("the ledger never mentioned %s", code)
	}
}

func TestLedgerUsagePerStepCountsTheDraws(t *testing.T) {
	service, st := newService(t)
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 10,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepBind, PaperCode: "P-MA-12", Sheets: 2,
	})

	rows := service.ByStep("")
	want := map[model.Step]struct {
		draws  int
		sheets int
	}{
		model.StepInfill: {2, 22},
		model.StepBind:   {1, 2},
	}
	if len(rows) != len(want) {
		t.Fatalf("the ledger holds %d step line(s), want %d: %+v", len(rows), len(want), rows)
	}
	for _, row := range rows {
		expected, ok := want[row.Step]
		if !ok {
			t.Errorf("the ledger holds an unexpected step %q", row.Step)
			continue
		}
		if row.Draws != expected.draws {
			t.Errorf("%s: Draws = %d, want %d", row.Step, row.Draws, expected.draws)
		}
		if row.Sheets != expected.sheets {
			t.Errorf("%s: Sheets = %d, want %d", row.Step, row.Sheets, expected.sheets)
		}
		if row.StepLabel != model.StepLabel(row.Step) {
			t.Errorf("%s: StepLabel = %q", row.Step, row.StepLabel)
		}
	}
}

func TestLedgerUsageTotalsAgreeWithTheLines(t *testing.T) {
	service, st := newService(t)
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 10,
	})
	st.AppendDraw(model.Draw{
		TicketID: "TK-0002", Step: model.StepInfill, PaperCode: "P-PI-14", Sheets: 18,
	})

	draws, sheets, grams := 0, 0, 0
	for _, row := range service.ByPaper("") {
		draws += row.Draws
		sheets += row.Sheets
		grams += row.Grams
	}
	totals := service.Sum("")
	if totals.Draws != draws || totals.Sheets != sheets || totals.Grams != grams {
		t.Fatalf("Sum = %+v but the lines add up to draws %d sheets %d grams %d",
			totals, draws, sheets, grams)
	}
	if totals.Draws != 3 || totals.Sheets != 40 || totals.Grams != 480 {
		t.Fatalf("Sum = %+v, want 3 draws, 40 sheets, 480 grams", totals)
	}
	if totals.Papers != 3 || totals.Tickets != 3 {
		t.Fatalf("Sum = %+v, want 3 papers and 3 tickets", totals)
	}
}

func TestLedgerUsageAgreesWithTheShelfReport(t *testing.T) {
	service, st := newService(t)
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 10,
	})

	drawn := map[string]int{}
	for _, row := range service.ByPaper("") {
		drawn[row.PaperCode] = row.Sheets
	}
	for _, shelf := range service.Shelves() {
		if shelf.Drawn != drawn[shelf.PaperCode] {
			t.Errorf("%s: the shelf report says %d sheet(s) went out but the ledger says %d",
				shelf.PaperCode, shelf.Drawn, drawn[shelf.PaperCode])
		}
	}
}

func TestLedgerUsageOfOneTicketOnly(t *testing.T) {
	service, st := newService(t)
	st.AppendDraw(model.Draw{
		TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 10,
	})

	rows := service.ByPaper("TK-0001")
	if len(rows) != 1 {
		t.Fatalf("TK-0001 holds %d line(s), want 1: %+v", len(rows), rows)
	}
	if rows[0].PaperCode != "P-MA-12" || rows[0].Sheets != 10 || rows[0].Draws != 1 {
		t.Fatalf("the line = %+v", rows[0])
	}
	if rows[0].Tickets != 1 {
		t.Errorf("Tickets = %d, want 1", rows[0].Tickets)
	}

	closed := service.ByPaper(seed.ClosedTicketID)
	if len(closed) != 1 || closed[0].Sheets != 12 {
		t.Fatalf("the finished ticket holds %+v", closed)
	}
}

func TestLedgerUsageAfterAWholeRunOfDraws(t *testing.T) {
	service, st := newService(t)
	// One ticket draws the same paper at every step of the run.
	for i, step := range model.Steps() {
		st.AppendDraw(model.Draw{
			TicketID: "TK-0001", Step: step, PaperCode: "P-ZH-11", Sheets: i + 1,
		})
	}

	rows := service.ByPaper("TK-0001")
	if len(rows) != 1 {
		t.Fatalf("TK-0001 holds %d line(s), want 1", len(rows))
	}
	row := rows[0]
	if row.Draws != 6 {
		t.Errorf("Draws = %d, want 6", row.Draws)
	}
	// 1 + 2 + 3 + 4 + 5 + 6 sheets of eleven grams.
	if row.Sheets != 21 {
		t.Errorf("Sheets = %d, want 21", row.Sheets)
	}
	if row.Grams != 231 {
		t.Errorf("Grams = %d, want 231", row.Grams)
	}

	steps := service.ByStep("TK-0001")
	if len(steps) != 6 {
		t.Fatalf("the ledger holds %d step line(s), want 6", len(steps))
	}
	for i, line := range steps {
		if line.Draws != 1 {
			t.Errorf("%s: Draws = %d, want 1", line.Step, line.Draws)
		}
		if line.Sheets != i+1 {
			t.Errorf("%s: Sheets = %d, want %d", line.Step, line.Sheets, i+1)
		}
	}
}

func TestLedgerUsageIsStableAcrossReads(t *testing.T) {
	service, _ := newService(t)
	first := service.ByPaper("")
	for round := 0; round < 3; round++ {
		again := service.ByPaper("")
		if len(again) != len(first) {
			t.Fatalf("round %d holds %d line(s), want %d", round, len(again), len(first))
		}
		for i := range first {
			if again[i] != first[i] {
				t.Fatalf("round %d line %d = %+v, want %+v", round, i, again[i], first[i])
			}
		}
	}
}

func TestLedgerUsageOfAnEmptyStore(t *testing.T) {
	st := store.New()
	service := newBare(st)
	if got := service.ByPaper(""); len(got) != 0 || got == nil {
		t.Errorf("ByPaper = %+v, want an empty list", got)
	}
	if got := service.ByStep(""); len(got) != 0 || got == nil {
		t.Errorf("ByStep = %+v, want an empty list", got)
	}
	if got := service.Sum(""); got != (totalsZero()) {
		t.Errorf("Sum = %+v", got)
	}
}

// newBare builds a ledger service on a store that was never seeded.
func newBare(st *store.Store) *ledger.Service {
	return ledger.New(st)
}

// totalsZero is what the totals of an empty ledger look like.
func totalsZero() ledger.Totals {
	return ledger.Totals{}
}
