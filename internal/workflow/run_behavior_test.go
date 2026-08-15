package workflow_test

import (
	"errors"
	"testing"

	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/seed"
)

// The tests in this file pin how many benches a multi step run needs.
//
// 一个工位一次只放一册。走完一道工序就要把工位交还，下一道才有地方放。
// 如果交还的动作攒到整个 run 结束才发生，那么一次 run 里走过的每一道工序都会
// 一直占着自己的工位，工位很快就不够用，后面的工序全部走不下去。

func TestRunBenchesWalksTheWholeTicket(t *testing.T) {
	service, _ := newService(t)
	// TK-0001 has four steps left: deacid, infill, flatten, bind.
	result, err := service.Run(seed.OpenTicketID, 4)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if result.Walked != 4 {
		t.Fatalf("Walked = %d, want 4: %+v (code %q, detail %q)",
			result.Walked, result.Steps, result.Code, result.Detail)
	}
	want := []model.Step{model.StepDeacid, model.StepInfill, model.StepFlatten, model.StepBind}
	if len(result.Steps) != len(want) {
		t.Fatalf("Steps = %v, want %v", result.Steps, want)
	}
	for i := range want {
		if result.Steps[i] != want[i] {
			t.Errorf("step %d = %q, want %q", i, result.Steps[i], want[i])
		}
	}
	if !result.Done {
		t.Error("Done = false even though every step was walked")
	}
	if result.Code != "" {
		t.Errorf("Code = %q, want no failure", result.Code)
	}
}

func TestRunBenchesHoldsOneBenchAtATime(t *testing.T) {
	service, _ := newService(t)
	result, err := service.Run(seed.OpenTicketID, 4)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if result.PeakBenches != 1 {
		t.Fatalf("PeakBenches = %d, want 1: every step has to let its bench go "+
			"before the next step is picked up", result.PeakBenches)
	}
	if got := service.Busy(); got != 0 {
		t.Fatalf("%d bench(es) are still busy after the run", got)
	}
}

func TestRunBenchesLeaveEveryBenchFreeAfterwards(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Run(seed.OpenTicketID, 4); err != nil {
		t.Fatalf("Run returned %v", err)
	}
	for _, bench := range seed.Benches() {
		if holder := service.Holder(bench.ID); holder != "" {
			t.Errorf("%s still holds %q after the run", bench.ID, holder)
		}
	}
}

func TestRunBenchesWalkStepByStep(t *testing.T) {
	service, _ := newService(t)
	for want := 1; want <= 4; want++ {
		result, err := service.Run(seed.OpenTicketID, 1)
		if err != nil {
			t.Fatalf("Run %d returned %v", want, err)
		}
		if result.Walked != 1 {
			t.Fatalf("Run %d walked %d step(s), want 1", want, result.Walked)
		}
		if result.PeakBenches != 1 {
			t.Errorf("Run %d held %d bench(es), want 1", want, result.PeakBenches)
		}
		if got := service.Busy(); got != 0 {
			t.Fatalf("after Run %d, %d bench(es) are still busy", want, got)
		}
	}
}

func TestRunBenchesOfATicketFromTheStart(t *testing.T) {
	service, _ := newService(t)
	ticket, err := service.Open("V-0004")
	if err != nil {
		t.Fatalf("Open returned %v", err)
	}

	// A fresh ticket has all six steps to walk, and four benches to walk them at,
	// so the run only works when each bench is let go straight away.
	result, err := service.Run(ticket.ID, len(model.Steps()))
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if result.Walked != len(model.Steps()) {
		t.Fatalf("Walked = %d, want %d: %+v (code %q, detail %q)",
			result.Walked, len(model.Steps()), result.Steps, result.Code, result.Detail)
	}
	if result.PeakBenches != 1 {
		t.Fatalf("PeakBenches = %d, want 1", result.PeakBenches)
	}
	if !result.Done {
		t.Error("Done = false even though the whole run was walked")
	}
}

func TestRunBenchesStopWhenTheTicketIsThrough(t *testing.T) {
	service, _ := newService(t)
	// Ask for more steps than the ticket has left.
	result, err := service.Run(seed.OpenTicketID, 10)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if result.Asked != 10 {
		t.Errorf("Asked = %d, want 10", result.Asked)
	}
	if result.Walked != 4 {
		t.Fatalf("Walked = %d, want 4", result.Walked)
	}
	if result.Code != errs.CodeTicketClosed {
		t.Errorf("Code = %q, want the ticket to report itself closed", result.Code)
	}
	if !result.Done {
		t.Error("Done = false even though the ticket is finished")
	}
	if got := service.Busy(); got != 0 {
		t.Fatalf("%d bench(es) are still busy", got)
	}
}

func TestRunBenchesDrawPaperOnce(t *testing.T) {
	service, st := newService(t)
	before, err := st.Paper("P-MA-12")
	if err != nil {
		t.Fatalf("Paper returned %v", err)
	}
	if _, err := service.Run(seed.OpenTicketID, 4); err != nil {
		t.Fatalf("Run returned %v", err)
	}
	after, err := st.Paper("P-MA-12")
	if err != nil {
		t.Fatalf("Paper returned %v", err)
	}
	if after.Sheets != before.Sheets-10 {
		t.Fatalf("the shelf went from %d to %d, want ten sheets fewer",
			before.Sheets, after.Sheets)
	}
	draws := st.Draws(seed.OpenTicketID)
	if len(draws) != 1 {
		t.Fatalf("the run drew %d time(s), want 1: %+v", len(draws), draws)
	}
	if draws[0].Step != model.StepInfill || draws[0].Sheets != 10 {
		t.Fatalf("the draw = %+v", draws[0])
	}
}

func TestRunBenchesRefusals(t *testing.T) {
	service, _ := newService(t)
	for _, steps := range []int{0, -1} {
		if _, err := service.Run(seed.OpenTicketID, steps); !errors.Is(err, errs.BadRequest) {
			t.Errorf("Run(steps=%d) returned %v", steps, err)
		}
	}
	if _, err := service.Run("TK-9999", 1); !errors.Is(err, errs.TicketNotFound) {
		t.Errorf("Run of an unknown ticket returned %v", err)
	}
	if _, err := service.Run(seed.ClosedTicketID, 1); !errors.Is(err, errs.TicketClosed) {
		t.Errorf("Run of a finished ticket returned %v", err)
	}
	if _, err := service.Run(seed.HeldTicketID, 1); !errors.Is(err, errs.TicketClosed) {
		t.Errorf("Run of a held ticket returned %v", err)
	}
	if got := service.Busy(); got != 0 {
		t.Fatalf("a refused run left %d bench(es) busy", got)
	}
}

func TestRunBenchesOfTwoTicketsInARow(t *testing.T) {
	service, _ := newService(t)
	if _, err := service.Resume(seed.HeldTicketID); err != nil {
		t.Fatalf("Resume returned %v", err)
	}

	first, err := service.Run(seed.OpenTicketID, 4)
	if err != nil {
		t.Fatalf("the first Run returned %v", err)
	}
	if first.Walked != 4 {
		t.Fatalf("the first run walked %d step(s), want 4", first.Walked)
	}

	// The benches the first run used have to be free for the second one.
	second, err := service.Run(seed.HeldTicketID, 5)
	if err != nil {
		t.Fatalf("the second Run returned %v", err)
	}
	if second.Walked != 5 {
		t.Fatalf("the second run walked %d step(s), want 5: %+v (code %q, detail %q)",
			second.Walked, second.Steps, second.Code, second.Detail)
	}
	if second.PeakBenches != 1 {
		t.Errorf("the second run held %d bench(es), want 1", second.PeakBenches)
	}
	if got := service.Busy(); got != 0 {
		t.Fatalf("%d bench(es) are still busy after both runs", got)
	}
}

func TestRunBenchesNeverReportABusyBench(t *testing.T) {
	service, _ := newService(t)
	// Nothing else is running, so no step of this run may be turned away for want
	// of a bench.
	result, err := service.Run(seed.OpenTicketID, 4)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if result.Code == errs.CodeBenchBusy {
		t.Fatalf("the run stopped because a bench was busy: %q; it held %d bench(es) at once",
			result.Detail, result.PeakBenches)
	}
}

func TestRunBenchesRecordEveryStepItWalked(t *testing.T) {
	service, _ := newService(t)
	result, err := service.Run(seed.OpenTicketID, 3)
	if err != nil {
		t.Fatalf("Run returned %v", err)
	}
	if result.Walked != len(result.Steps) {
		t.Fatalf("Walked = %d but Steps holds %d entry(s)", result.Walked, len(result.Steps))
	}
	ticket, err := service.Advance(seed.OpenTicketID)
	if err != nil {
		t.Fatalf("Advance returned %v", err)
	}
	// Two steps were already behind the ticket, three came from the run, one from
	// the Advance above.
	if len(ticket.Done) != 6 {
		t.Fatalf("the ticket has walked %d step(s), want 6: %v", len(ticket.Done), ticket.Done)
	}
}
