package report_test

import (
	"testing"

	"guji/internal/ledger"
	"guji/internal/model"
	"guji/internal/report"
	"guji/internal/seed"
	"guji/internal/store"
	"guji/internal/workflow"
)

// newService builds the report service on the demo data set.
func newService(t *testing.T) (*report.Service, *workflow.Service, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	led := ledger.New(st)
	flow := workflow.New(st)
	return report.New(st, led, flow), flow, st
}

func TestOverview(t *testing.T) {
	service, _, _ := newService(t)
	want := report.Overview{
		Volumes:          7,
		SealedVolumes:    1,
		Tickets:          3,
		OpenTickets:      1,
		ClosedTickets:    1,
		HeldTickets:      1,
		StepsWalked:      9,
		Benches:          4,
		BusyBenches:      0,
		Papers:           7,
		SheetsLeft:       1484,
		SheetsDrawn:      12,
		Vaults:           3,
		VaultsOutOfRange: 1,
	}
	if got := service.Overview(); got != want {
		t.Fatalf("Overview = %+v, want %+v", got, want)
	}
	if got := service.Overview().Progress(); got != 50 {
		t.Errorf("Progress = %d, want 50", got)
	}
}

func TestOverviewProgressOfAnEmptyWorkshop(t *testing.T) {
	if got := (report.Overview{}).Progress(); got != 0 {
		t.Fatalf("Progress = %d", got)
	}
}

func TestOverviewFollowsAStep(t *testing.T) {
	service, flow, _ := newService(t)
	before := service.Overview()
	if _, err := flow.Advance(seed.OpenTicketID); err != nil {
		t.Fatalf("Advance returned %v", err)
	}
	after := service.Overview()
	if after.StepsWalked != before.StepsWalked+1 {
		t.Errorf("StepsWalked went from %d to %d", before.StepsWalked, after.StepsWalked)
	}
	if after.BusyBenches != 0 {
		t.Errorf("BusyBenches = %d after the step is done", after.BusyBenches)
	}
	if after.Tickets != before.Tickets {
		t.Errorf("Tickets moved to %d", after.Tickets)
	}
}

func TestOverviewFollowsADraw(t *testing.T) {
	service, flow, _ := newService(t)
	before := service.Overview()
	// Walk to and through the infill step, which draws ten sheets.
	if _, err := flow.Run(seed.OpenTicketID, 2); err != nil {
		t.Fatalf("Run returned %v", err)
	}
	after := service.Overview()
	if after.SheetsDrawn != before.SheetsDrawn+10 {
		t.Errorf("SheetsDrawn went from %d to %d", before.SheetsDrawn, after.SheetsDrawn)
	}
	if after.SheetsLeft != before.SheetsLeft-10 {
		t.Errorf("SheetsLeft went from %d to %d", before.SheetsLeft, after.SheetsLeft)
	}
}

func TestOverviewOfAnEmptyStore(t *testing.T) {
	st := store.New()
	led := ledger.New(st)
	flow := workflow.New(st)
	service := report.New(st, led, flow)
	if got := service.Overview(); got != (report.Overview{}) {
		t.Fatalf("Overview of an empty store = %+v", got)
	}
}

func TestGrades(t *testing.T) {
	service, _, _ := newService(t)
	rows := service.Grades()
	if len(rows) != 3 {
		t.Fatalf("Grades returned %d row(s), want 3", len(rows))
	}
	want := []report.GradeRow{
		{Grade: model.GradeLight, GradeLabel: "轻度", Volumes: 3, Leaves: 410, Tickets: 1},
		{Grade: model.GradeMedium, GradeLabel: "中度", Volumes: 2, Leaves: 198, Tickets: 1},
		{Grade: model.GradeHeavy, GradeLabel: "重度", Volumes: 2, Leaves: 48, Tickets: 1},
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestGradesAccountForEveryVolume(t *testing.T) {
	service, _, _ := newService(t)
	volumes, leaves := 0, 0
	for _, row := range service.Grades() {
		volumes += row.Volumes
		leaves += row.Leaves
	}
	if volumes != 7 {
		t.Errorf("the rows account for %d of the 7 volumes", volumes)
	}
	// 48 + 120 + 36 + 200 + 150 + 90 + 12.
	if leaves != 656 {
		t.Errorf("the rows account for %d leaves, want 656", leaves)
	}
}

func TestBenches(t *testing.T) {
	service, _, _ := newService(t)
	rows := service.Benches()
	if len(rows) != 4 {
		t.Fatalf("Benches returned %d row(s), want 4", len(rows))
	}
	want := map[string]struct {
		name  string
		steps int
	}{
		"B-01": {"检视台", 2},
		"B-02": {"脱酸台", 1},
		"B-03": {"补纸台", 1},
		"B-04": {"压平台", 2},
	}
	for _, row := range rows {
		expected, ok := want[row.BenchID]
		if !ok {
			t.Errorf("Benches reported an unexpected bench %q", row.BenchID)
			continue
		}
		if row.Name != expected.name {
			t.Errorf("%s: Name = %q, want %q", row.BenchID, row.Name, expected.name)
		}
		if len(row.Steps) != expected.steps {
			t.Errorf("%s: %d step(s), want %d", row.BenchID, len(row.Steps), expected.steps)
		}
		if row.Busy || row.Holder != "" {
			t.Errorf("%s is busy before anything happened: %+v", row.BenchID, row)
		}
	}
}

func TestBenchesAreSortedByIdentifier(t *testing.T) {
	service, _, _ := newService(t)
	rows := service.Benches()
	for i := 1; i < len(rows); i++ {
		if rows[i-1].BenchID >= rows[i].BenchID {
			t.Fatalf("the benches are not sorted: %s then %s", rows[i-1].BenchID, rows[i].BenchID)
		}
	}
}

func TestVaults(t *testing.T) {
	service, _, _ := newService(t)
	rows := service.Vaults()
	if len(rows) != 3 {
		t.Fatalf("Vaults returned %d row(s), want 3", len(rows))
	}
	// The store room that is out of range comes first.
	if rows[0].VaultID != "VA-C" || rows[0].InRange {
		t.Fatalf("the first row = %+v, want the store room that is out of range", rows[0])
	}
	want := map[string]struct {
		label   string
		inRange bool
		volumes int
	}{
		"VA-A": {"18.5℃", true, 3},
		"VA-B": {"19.5℃", true, 2},
		"VA-C": {"23.5℃", false, 2},
	}
	for _, row := range rows {
		expected, ok := want[row.VaultID]
		if !ok {
			t.Errorf("Vaults reported an unexpected store room %q", row.VaultID)
			continue
		}
		if row.CelsiusLabel != expected.label {
			t.Errorf("%s: CelsiusLabel = %q, want %q", row.VaultID, row.CelsiusLabel, expected.label)
		}
		if row.InRange != expected.inRange {
			t.Errorf("%s: InRange = %v, want %v", row.VaultID, row.InRange, expected.inRange)
		}
		if row.Volumes != expected.volumes {
			t.Errorf("%s: Volumes = %d, want %d", row.VaultID, row.Volumes, expected.volumes)
		}
	}
}

func TestVaultsAccountForEveryVolume(t *testing.T) {
	service, _, _ := newService(t)
	volumes := 0
	for _, row := range service.Vaults() {
		volumes += row.Volumes
	}
	if volumes != 7 {
		t.Errorf("the store rooms account for %d of the 7 volumes", volumes)
	}
}

func TestQueueAndShelvesAreExposed(t *testing.T) {
	service, _, _ := newService(t)
	if got := len(service.Queue()); got != 1 {
		t.Errorf("the queue holds %d ticket(s), want 1", got)
	}
	if got := len(service.Shelves()); got != 7 {
		t.Errorf("the shelf report holds %d line(s), want 7", got)
	}
	if got := len(service.PaperUse()); got != 1 {
		t.Errorf("the paper ledger holds %d line(s), want 1", got)
	}
	if got := len(service.StepUse()); got != 1 {
		t.Errorf("the step ledger holds %d line(s), want 1", got)
	}
}

func TestOverviewAgreesWithTheShelfReport(t *testing.T) {
	service, _, _ := newService(t)
	overview := service.Overview()
	left, drawn := 0, 0
	for _, shelf := range service.Shelves() {
		left += shelf.Sheets
		drawn += shelf.Drawn
	}
	if overview.SheetsLeft != left {
		t.Errorf("the overview says %d sheet(s) left but the shelves hold %d",
			overview.SheetsLeft, left)
	}
	if overview.SheetsDrawn != drawn {
		t.Errorf("the overview says %d sheet(s) went out but the shelves say %d",
			overview.SheetsDrawn, drawn)
	}
}
