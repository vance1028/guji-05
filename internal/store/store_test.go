package store_test

import (
	"errors"
	"testing"

	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/store"
)

func TestNextTicketIDCountsUp(t *testing.T) {
	st := store.New()
	for _, want := range []string{"TK-0001", "TK-0002", "TK-0003"} {
		if got := st.NextTicketID(); got != want {
			t.Fatalf("NextTicketID = %q, want %q", got, want)
		}
	}
}

func TestVolumes(t *testing.T) {
	st := store.New()
	volumes := []model.Volume{
		{ID: "V-0002", Dynasty: "元", Grade: model.GradeLight, VaultID: "VA-A", Leaves: 120},
		{ID: "V-0001", Dynasty: "宋", Grade: model.GradeMedium, VaultID: "VA-A", Leaves: 48},
		{ID: "V-0003", Dynasty: "明", Grade: model.GradeHeavy, VaultID: "VA-B", Leaves: 36},
	}
	for _, volume := range volumes {
		if err := st.PutVolume(volume); err != nil {
			t.Fatalf("PutVolume returned %v", err)
		}
	}

	all := st.ListVolumes(store.VolumeFilter{})
	if len(all) != 3 || all[0].ID != "V-0001" {
		t.Fatalf("the volumes are wrong: %+v", all)
	}

	cases := []struct {
		name   string
		filter store.VolumeFilter
		want   int
	}{
		{"one grade", store.VolumeFilter{Grade: model.GradeMedium}, 1},
		{"one vault", store.VolumeFilter{VaultID: "VA-A"}, 2},
		{"one dynasty", store.VolumeFilter{Dynasty: "明"}, 1},
		{"vault and grade", store.VolumeFilter{VaultID: "VA-A", Grade: model.GradeLight}, 1},
		{"nothing matches", store.VolumeFilter{Dynasty: "唐"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := len(st.ListVolumes(tc.filter)); got != tc.want {
				t.Fatalf("the filter matched %d volume(s), want %d", got, tc.want)
			}
		})
	}

	if err := st.PutVolume(model.Volume{}); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutVolume without an id returned %v", err)
	}
	if _, err := st.Volume("V-9999"); !errors.Is(err, errs.VolumeNotFound) {
		t.Errorf("Volume of an unknown id returned %v", err)
	}
}

func TestPapersAndTakeSheets(t *testing.T) {
	st := store.New()
	if err := st.PutPaper(model.Paper{
		Code: "P-MA-08", Name: "薄麻纸", Fibre: "麻", GramsPerSheet: 9, Thickness: 6, Sheets: 400,
	}); err != nil {
		t.Fatalf("PutPaper returned %v", err)
	}

	if err := st.TakeSheets("P-MA-08", 12); err != nil {
		t.Fatalf("TakeSheets returned %v", err)
	}
	paper, err := st.Paper("P-MA-08")
	if err != nil {
		t.Fatalf("Paper returned %v", err)
	}
	if paper.Sheets != 388 {
		t.Fatalf("Sheets = %d, want 388", paper.Sheets)
	}

	if err := st.TakeSheets("P-MA-08", 389); !errors.Is(err, errs.PaperShort) {
		t.Errorf("TakeSheets past the shelf returned %v", err)
	}
	if err := st.TakeSheets("P-MA-08", 388); err != nil {
		t.Errorf("TakeSheets of the whole shelf returned %v", err)
	}
	if err := st.TakeSheets("P-MA-08", 1); !errors.Is(err, errs.PaperShort) {
		t.Errorf("TakeSheets of an empty shelf returned %v", err)
	}
	if err := st.TakeSheets("P-MA-08", 0); !errors.Is(err, errs.BadRequest) {
		t.Errorf("TakeSheets of nothing returned %v", err)
	}
	if err := st.TakeSheets("P-NOPE", 1); !errors.Is(err, errs.PaperNotFound) {
		t.Errorf("TakeSheets of an unknown paper returned %v", err)
	}
	if err := st.PutPaper(model.Paper{}); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutPaper without a code returned %v", err)
	}
	if _, err := st.Paper("P-NOPE"); !errors.Is(err, errs.PaperNotFound) {
		t.Errorf("Paper of an unknown code returned %v", err)
	}
}

func TestListPapersIsSorted(t *testing.T) {
	st := store.New()
	for _, code := range []string{"P-ZH-11", "P-MA-08", "P-PI-10"} {
		if err := st.PutPaper(model.Paper{Code: code}); err != nil {
			t.Fatalf("PutPaper returned %v", err)
		}
	}
	got := st.ListPapers()
	want := []string{"P-MA-08", "P-PI-10", "P-ZH-11"}
	for i := range want {
		if got[i].Code != want[i] {
			t.Errorf("paper %d = %q, want %q", i, got[i].Code, want[i])
		}
	}
}

func TestTickets(t *testing.T) {
	st := store.New()
	tickets := []*model.Ticket{
		{ID: "TK-0002", VolumeID: "V-0003", State: model.TicketOnHold},
		{ID: "TK-0001", VolumeID: "V-0001", State: model.TicketOpen,
			Done: []model.Step{model.StepSurvey}},
		{ID: "TK-0003", VolumeID: "V-0002", State: model.TicketClosed},
	}
	for _, ticket := range tickets {
		if err := st.PutTicket(ticket); err != nil {
			t.Fatalf("PutTicket returned %v", err)
		}
	}

	all := st.ListTickets(store.TicketFilter{})
	if len(all) != 3 || all[0].ID != "TK-0001" {
		t.Fatalf("the tickets are wrong: %+v", all)
	}
	if got := len(st.ListTickets(store.TicketFilter{State: model.TicketOpen})); got != 1 {
		t.Errorf("%d ticket(s) are open, want 1", got)
	}
	if got := len(st.ListTickets(store.TicketFilter{VolumeID: "V-0001"})); got != 1 {
		t.Errorf("V-0001 has %d ticket(s), want 1", got)
	}

	// The store hands out copies.
	stored, err := st.Ticket("TK-0001")
	if err != nil {
		t.Fatalf("Ticket returned %v", err)
	}
	stored.Done = append(stored.Done, model.StepClean)
	stored.State = model.TicketClosed
	again, err := st.Ticket("TK-0001")
	if err != nil {
		t.Fatalf("Ticket returned %v", err)
	}
	if len(again.Done) != 1 || again.State != model.TicketOpen {
		t.Fatalf("the store handed out its own record: %+v", again)
	}

	if err := st.PutTicket(nil); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutTicket(nil) returned %v", err)
	}
	if _, err := st.Ticket("TK-9999"); !errors.Is(err, errs.TicketNotFound) {
		t.Errorf("Ticket of an unknown id returned %v", err)
	}
}

func TestBenches(t *testing.T) {
	st := store.New()
	for _, bench := range []model.Bench{
		{ID: "B-02", Name: "脱酸台", Steps: []model.Step{model.StepDeacid}},
		{ID: "B-01", Name: "检视台", Steps: []model.Step{model.StepSurvey}},
	} {
		if err := st.PutBench(bench); err != nil {
			t.Fatalf("PutBench returned %v", err)
		}
	}
	all := st.ListBenches()
	if len(all) != 2 || all[0].ID != "B-01" {
		t.Fatalf("the benches are wrong: %+v", all)
	}

	stored, err := st.Bench("B-01")
	if err != nil {
		t.Fatalf("Bench returned %v", err)
	}
	stored.Steps[0] = model.StepBind
	again, err := st.Bench("B-01")
	if err != nil {
		t.Fatalf("Bench returned %v", err)
	}
	if again.Steps[0] != model.StepSurvey {
		t.Fatal("the store handed out its own slice")
	}

	if err := st.PutBench(model.Bench{}); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutBench without an id returned %v", err)
	}
	if _, err := st.Bench("B-99"); !errors.Is(err, errs.BenchNotFound) {
		t.Errorf("Bench of an unknown id returned %v", err)
	}
}

func TestVaults(t *testing.T) {
	st := store.New()
	for _, vault := range []model.Vault{
		{ID: "VA-B", Name: "乙库", Celsius: 195, Humidity: 58},
		{ID: "VA-A", Name: "甲库", Celsius: 185, Humidity: 52},
	} {
		if err := st.PutVault(vault); err != nil {
			t.Fatalf("PutVault returned %v", err)
		}
	}
	all := st.ListVaults()
	if len(all) != 2 || all[0].ID != "VA-A" {
		t.Fatalf("the vaults are wrong: %+v", all)
	}
	if err := st.PutVault(model.Vault{}); !errors.Is(err, errs.BadRequest) {
		t.Errorf("PutVault without an id returned %v", err)
	}
	if _, err := st.Vault("VA-Z"); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Vault of an unknown id returned %v", err)
	}
}

func TestDrawsKeepTheOrderTheyWereWrittenIn(t *testing.T) {
	st := store.New()
	draws := []model.Draw{
		{TicketID: "TK-0003", Step: model.StepInfill, PaperCode: "P-MA-08", Sheets: 12},
		{TicketID: "TK-0001", Step: model.StepInfill, PaperCode: "P-MA-12", Sheets: 10},
		{TicketID: "TK-0003", Step: model.StepBind, PaperCode: "P-MA-08", Sheets: 2},
	}
	for _, draw := range draws {
		st.AppendDraw(draw)
	}

	all := st.Draws("")
	if len(all) != 3 {
		t.Fatalf("the ledger holds %d draw(s), want 3", len(all))
	}
	for i := range draws {
		if all[i] != draws[i] {
			t.Errorf("draw %d = %+v, want %+v", i, all[i], draws[i])
		}
	}
	one := st.Draws("TK-0003")
	if len(one) != 2 || one[0].Sheets != 12 || one[1].Sheets != 2 {
		t.Fatalf("the draws of TK-0003 are wrong: %+v", one)
	}
	if got := len(st.Draws("TK-9999")); got != 0 {
		t.Errorf("an unknown ticket has %d draw(s)", got)
	}
}

func TestEmptyStoreAnswersEmptyLists(t *testing.T) {
	st := store.New()
	if got := st.ListVolumes(store.VolumeFilter{}); len(got) != 0 || got == nil {
		t.Errorf("ListVolumes = %v", got)
	}
	if got := st.ListPapers(); len(got) != 0 || got == nil {
		t.Errorf("ListPapers = %v", got)
	}
	if got := st.ListTickets(store.TicketFilter{}); len(got) != 0 || got == nil {
		t.Errorf("ListTickets = %v", got)
	}
	if got := st.ListBenches(); len(got) != 0 || got == nil {
		t.Errorf("ListBenches = %v", got)
	}
	if got := st.ListVaults(); len(got) != 0 || got == nil {
		t.Errorf("ListVaults = %v", got)
	}
	if got := st.Draws(""); len(got) != 0 || got == nil {
		t.Errorf("Draws = %v", got)
	}
}
