package seed_test

import (
	"testing"

	"guji/internal/model"
	"guji/internal/paper"
	"guji/internal/plan"
	"guji/internal/seed"
	"guji/internal/store"
)

// loaded returns a store with the demo data set in it.
func loaded(t *testing.T) *store.Store {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	return st
}

func TestLoadFillsTheStore(t *testing.T) {
	st := loaded(t)
	counts := map[string]int{
		"volumes": len(st.ListVolumes(store.VolumeFilter{})),
		"papers":  len(st.ListPapers()),
		"benches": len(st.ListBenches()),
		"vaults":  len(st.ListVaults()),
		"tickets": len(st.ListTickets(store.TicketFilter{})),
		"draws":   len(st.Draws("")),
	}
	want := map[string]int{
		"volumes": 7, "papers": 7, "benches": 4, "vaults": 3, "tickets": 3, "draws": 1,
	}
	for what, expected := range want {
		if counts[what] != expected {
			t.Errorf("the data set holds %d %s, want %d", counts[what], what, expected)
		}
	}
}

func TestLoadIsNotRepeatable(t *testing.T) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("the first Load returned %v", err)
	}
	// Loading again would hand out ticket numbers the data set already uses.
	if err := seed.Load(st); err == nil {
		t.Fatal("loading the data set twice onto one store reported success")
	}
}

func TestTicketIdentifiersComeOffTheStoreSequence(t *testing.T) {
	st := loaded(t)
	if got := st.NextTicketID(); got != "TK-0004" {
		t.Fatalf("the next ticket number is %q, want TK-0004", got)
	}
}

func TestTheSeededTicketStates(t *testing.T) {
	st := loaded(t)
	states := map[string]model.TicketState{}
	for _, ticket := range st.ListTickets(store.TicketFilter{}) {
		states[ticket.ID] = ticket.State
	}
	want := map[string]model.TicketState{
		seed.OpenTicketID:   model.TicketOpen,
		seed.HeldTicketID:   model.TicketOnHold,
		seed.ClosedTicketID: model.TicketClosed,
	}
	for id, expected := range want {
		if states[id] != expected {
			t.Errorf("%s is %q, want %q", id, states[id], expected)
		}
	}
}

func TestEveryTicketHangsOffAVolume(t *testing.T) {
	st := loaded(t)
	for _, ticket := range st.ListTickets(store.TicketFilter{}) {
		volume, err := st.Volume(ticket.VolumeID)
		if err != nil {
			t.Errorf("ticket %s hangs off %s, which is not in the data set",
				ticket.ID, ticket.VolumeID)
			continue
		}
		if volume.Sealed {
			t.Errorf("ticket %s was opened for the sealed volume %s", ticket.ID, volume.ID)
		}
		if _, err := st.Paper(ticket.PaperCode); err != nil {
			t.Errorf("ticket %s picked %s, which is not on the shelf", ticket.ID, ticket.PaperCode)
		}
	}
}

func TestEveryTicketStepListIsAPrefixOfTheRun(t *testing.T) {
	st := loaded(t)
	for _, ticket := range st.ListTickets(store.TicketFilter{}) {
		for i, step := range ticket.Done {
			if !model.KnownStep(step) {
				t.Errorf("ticket %s walked %q, which is not a step of the run", ticket.ID, step)
				continue
			}
			if model.StepIndex(step) != i {
				t.Errorf("ticket %s walked %q at position %d, want position %d",
					ticket.ID, step, i, model.StepIndex(step))
			}
		}
	}
}

func TestTheFinishedTicketWalkedTheWholeRun(t *testing.T) {
	st := loaded(t)
	ticket, err := st.Ticket(seed.ClosedTicketID)
	if err != nil {
		t.Fatalf("Ticket returned %v", err)
	}
	if len(ticket.Done) != len(model.Steps()) {
		t.Fatalf("the finished ticket walked %d step(s), want %d",
			len(ticket.Done), len(model.Steps()))
	}
	if _, ok := ticket.NextDue(); ok {
		t.Error("the finished ticket still has a step due")
	}
	if got := ticket.Progress(); got != 100 {
		t.Errorf("Progress = %d, want 100", got)
	}
}

func TestTheSealedVolumeIsOnTheBooks(t *testing.T) {
	st := loaded(t)
	volume, err := st.Volume(seed.SealedVolumeID)
	if err != nil {
		t.Fatalf("Volume returned %v", err)
	}
	if !volume.Sealed {
		t.Fatalf("%s is meant to be sealed", volume.ID)
	}
	sealed := 0
	for _, one := range st.ListVolumes(store.VolumeFilter{}) {
		if one.Sealed {
			sealed++
		}
	}
	if sealed != 1 {
		t.Errorf("the data set holds %d sealed volume(s), want 1", sealed)
	}
}

func TestEveryVolumeSitsInAVault(t *testing.T) {
	st := loaded(t)
	for _, volume := range st.ListVolumes(store.VolumeFilter{}) {
		if _, err := st.Vault(volume.VaultID); err != nil {
			t.Errorf("volume %s sits in %s, which is not in the data set",
				volume.ID, volume.VaultID)
		}
		if !model.KnownGrade(volume.Grade) {
			t.Errorf("volume %s is graded %q", volume.ID, volume.Grade)
		}
		if volume.Leaves <= 0 {
			t.Errorf("volume %s holds %d leaf(s)", volume.ID, volume.Leaves)
		}
		if volume.Title == "" || volume.Dynasty == "" {
			t.Errorf("volume %s = %+v", volume.ID, volume)
		}
	}
}

func TestExactlyOneVaultIsOutOfRange(t *testing.T) {
	st := loaded(t)
	out := 0
	for _, vault := range st.ListVaults() {
		if !vault.InRange() {
			out++
		}
	}
	if out != 1 {
		t.Fatalf("%d store room(s) are out of range, want 1", out)
	}
}

func TestEveryBenchIsFittedForSomething(t *testing.T) {
	st := loaded(t)
	covered := map[model.Step]int{}
	for _, bench := range st.ListBenches() {
		if len(bench.Steps) == 0 {
			t.Errorf("bench %s is fitted for nothing", bench.ID)
		}
		for _, step := range bench.Steps {
			if !model.KnownStep(step) {
				t.Errorf("bench %s is fitted for %q, which is not a step of the run",
					bench.ID, step)
				continue
			}
			covered[step]++
		}
	}
	for _, step := range model.Steps() {
		if covered[step] == 0 {
			t.Errorf("no bench is fitted for %q", step)
		}
	}
}

func TestEveryPaperIsUsable(t *testing.T) {
	st := loaded(t)
	fibres := map[string]int{}
	for _, one := range st.ListPapers() {
		if one.Name == "" || one.Fibre == "" {
			t.Errorf("paper %s = %+v", one.Code, one)
		}
		if one.GramsPerSheet <= 0 || one.Thickness <= 0 {
			t.Errorf("paper %s = %+v", one.Code, one)
		}
		if one.Sheets < 0 {
			t.Errorf("paper %s holds %d sheet(s)", one.Code, one.Sheets)
		}
		fibres[one.Fibre]++
	}
	for _, fibre := range []string{"麻", "皮", "竹"} {
		if fibres[fibre] == 0 {
			t.Errorf("the store room holds no %s paper", fibre)
		}
	}
}

func TestEveryUnsealedVolumeCanFindPaper(t *testing.T) {
	st := loaded(t)
	papers := st.ListPapers()
	for _, volume := range st.ListVolumes(store.VolumeFilter{}) {
		if volume.Sealed {
			continue
		}
		leaf := paper.Leaf(volume)
		sheets := plan.SheetsFor(model.StepInfill, volume.Grade, volume.Leaves)
		if _, err := paper.Pick(papers, leaf, sheets); err != nil {
			t.Errorf("volume %s needs %d sheet(s) of %s but nothing on the shelf fits: %v",
				volume.ID, sheets, leaf.Fibre, err)
		}
	}
}

func TestTheSeededDrawMatchesTheShelf(t *testing.T) {
	st := loaded(t)
	draws := st.Draws("")
	if len(draws) != 1 {
		t.Fatalf("the data set holds %d draw(s), want 1", len(draws))
	}
	draw := draws[0]
	if draw.TicketID != seed.ClosedTicketID {
		t.Errorf("the draw belongs to %q", draw.TicketID)
	}
	if draw.Step != model.StepInfill || draw.Sheets != 12 {
		t.Errorf("the draw = %+v", draw)
	}

	// The shelf was taken down by exactly those sheets.
	one, err := st.Paper(draw.PaperCode)
	if err != nil {
		t.Fatalf("Paper returned %v", err)
	}
	var opening int
	for _, seeded := range seed.Papers() {
		if seeded.Code == draw.PaperCode {
			opening = seeded.Sheets
		}
	}
	if one.Sheets != opening-draw.Sheets {
		t.Fatalf("the shelf holds %d sheet(s), want %d", one.Sheets, opening-draw.Sheets)
	}
}

func TestExactlyOneShelfIsRunningLow(t *testing.T) {
	low := 0
	for _, one := range seed.Papers() {
		if one.Sheets <= 20 {
			low++
		}
	}
	if low != 1 {
		t.Fatalf("%d shelf(s) are running low, want 1", low)
	}
}
