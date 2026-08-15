package plan_test

import (
	"errors"
	"strings"
	"testing"

	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/plan"
)

func TestNewStartsEmpty(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if sheet.TicketID != "TK-0001" || sheet.VolumeID != "V-0001" {
		t.Fatalf("sheet = %+v", sheet)
	}
	if sheet.Len() != 0 || sheet.Sheets() != 0 || sheet.Minutes() != 0 {
		t.Fatalf("a fresh worksheet is not empty: %+v", sheet)
	}
	if sheet.Entries == nil {
		t.Error("Entries is nil, want an empty list")
	}
}

func TestAddPutsALineOnTheWorksheet(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if err := sheet.Add(model.StepDeacid, "B-02", 0, 40); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	if sheet.Len() != 1 {
		t.Fatalf("Len = %d, want 1", sheet.Len())
	}
	entry := sheet.Entries[0]
	if entry.Step != model.StepDeacid || entry.StepLabel != "脱酸" {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.BenchID != "B-02" || entry.Sheets != 0 || entry.Minutes != 40 {
		t.Fatalf("entry = %+v", entry)
	}
}

func TestAddKeepsTheOrderItWasCalledIn(t *testing.T) {
	sheet := plan.New("TK-0002", "V-0003")
	order := []model.Step{
		model.StepClean, model.StepDeacid, model.StepInfill,
		model.StepFlatten, model.StepBind,
	}
	for _, step := range order {
		if err := sheet.Add(step, "B-01", 0, 10); err != nil {
			t.Fatalf("Add(%q) returned %v", step, err)
		}
	}
	if sheet.Len() != len(order) {
		t.Fatalf("Len = %d, want %d", sheet.Len(), len(order))
	}
	steps := sheet.Steps()
	for i := range order {
		if steps[i] != order[i] {
			t.Errorf("step %d = %q, want %q", i, steps[i], order[i])
		}
	}
}

func TestAddRefusals(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if err := sheet.Add(model.Step("varnish"), "B-01", 0, 10); !errors.Is(err, errs.StepUnknown) {
		t.Errorf("Add of an unknown step returned %v", err)
	}
	if err := sheet.Add(model.StepClean, "B-01", -1, 10); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Add of negative sheets returned %v", err)
	}
	if err := sheet.Add(model.StepClean, "B-01", 0, -1); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Add of negative minutes returned %v", err)
	}
	if sheet.Len() != 0 {
		t.Fatalf("a refused Add still put %d line(s) on the worksheet", sheet.Len())
	}

	var nilSheet *plan.Plan
	if err := nilSheet.Add(model.StepClean, "B-01", 0, 10); !errors.Is(err, errs.BadRequest) {
		t.Errorf("Add on nothing returned %v", err)
	}
}

func TestSheetsAndMinutesAddTheLinesUp(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if err := sheet.Add(model.StepDeacid, "B-02", 0, 40); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	if err := sheet.Add(model.StepInfill, "B-03", 10, 70); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	if err := sheet.Add(model.StepFlatten, "B-04", 0, 35); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	if got := sheet.Sheets(); got != 10 {
		t.Errorf("Sheets = %d, want 10", got)
	}
	if got := sheet.Minutes(); got != 145 {
		t.Errorf("Minutes = %d, want 145", got)
	}
}

func TestHolds(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if err := sheet.Add(model.StepInfill, "B-03", 10, 70); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	if !sheet.Holds(model.StepInfill) {
		t.Error("the worksheet does not hold the line that was just added")
	}
	if sheet.Holds(model.StepBind) {
		t.Error("the worksheet holds a line nobody added")
	}
}

func TestNilPlanAnswersZero(t *testing.T) {
	var sheet *plan.Plan
	if sheet.Len() != 0 || sheet.Sheets() != 0 || sheet.Minutes() != 0 {
		t.Error("a nil worksheet does not answer zero")
	}
	if sheet.Steps() != nil {
		t.Error("a nil worksheet answered with steps")
	}
	if sheet.Holds(model.StepBind) {
		t.Error("a nil worksheet holds a line")
	}
	if sheet.Text() != "" {
		t.Error("a nil worksheet rendered something")
	}
}

func TestText(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if err := sheet.Add(model.StepDeacid, "B-02", 0, 40); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	if err := sheet.Add(model.StepInfill, "B-03", 10, 70); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	text := sheet.Text()
	if !strings.HasPrefix(text, "# TK-0001 V-0001  工序 2 道  用纸 10 张  工时 110 分钟") {
		t.Fatalf("the heading is wrong:\n%s", text)
	}
	if !strings.HasSuffix(text, "\n") {
		t.Error("the worksheet does not end with a newline")
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("the worksheet holds %d line(s), want a heading and 2 step(s):\n%s", len(lines), text)
	}
	if !strings.Contains(lines[1], "脱酸") || !strings.Contains(lines[1], "B-02") {
		t.Errorf("line 1 = %q", lines[1])
	}
	if !strings.Contains(lines[2], "补纸") || !strings.Contains(lines[2], "B-03") {
		t.Errorf("line 2 = %q", lines[2])
	}
}

func TestTextOfAnEmptyWorksheet(t *testing.T) {
	sheet := plan.New("TK-0003", "V-0002")
	if got := sheet.Text(); got != "# TK-0003 V-0002  工序 0 道  用纸 0 张  工时 0 分钟\n" {
		t.Fatalf("Text = %q", got)
	}
}

func TestSheetsFor(t *testing.T) {
	cases := []struct {
		step   model.Step
		grade  model.Grade
		leaves int
		want   int
	}{
		{model.StepInfill, model.GradeLight, 120, 12},
		{model.StepInfill, model.GradeLight, 90, 9},
		{model.StepInfill, model.GradeLight, 200, 20},
		{model.StepInfill, model.GradeMedium, 48, 10},
		{model.StepInfill, model.GradeMedium, 150, 30},
		{model.StepInfill, model.GradeHeavy, 36, 18},
		{model.StepInfill, model.GradeHeavy, 12, 6},
		{model.StepSurvey, model.GradeHeavy, 36, 0},
		{model.StepClean, model.GradeHeavy, 36, 0},
		{model.StepDeacid, model.GradeHeavy, 36, 0},
		{model.StepFlatten, model.GradeHeavy, 36, 0},
		{model.StepBind, model.GradeHeavy, 36, 0},
		{model.StepInfill, model.GradeHeavy, 0, 0},
		{model.StepInfill, model.Grade("ruined"), 36, 0},
	}
	for _, tc := range cases {
		if got := plan.SheetsFor(tc.step, tc.grade, tc.leaves); got != tc.want {
			t.Errorf("SheetsFor(%q, %q, %d) = %d, want %d",
				tc.step, tc.grade, tc.leaves, got, tc.want)
		}
	}
}

func TestSheetsForRoundsUp(t *testing.T) {
	// A light volume needs one sheet per ten leaves, rounded up, so nothing is
	// left unpatched.
	for leaves, want := range map[int]int{1: 1, 9: 1, 10: 1, 11: 2, 19: 2, 20: 2} {
		if got := plan.SheetsFor(model.StepInfill, model.GradeLight, leaves); got != want {
			t.Errorf("SheetsFor(light, %d leaves) = %d, want %d", leaves, got, want)
		}
	}
}

func TestMinutesFor(t *testing.T) {
	cases := []struct {
		step   model.Step
		grade  model.Grade
		leaves int
		want   int
	}{
		{model.StepSurvey, model.GradeLight, 48, 25},
		{model.StepClean, model.GradeLight, 48, 45},
		{model.StepDeacid, model.GradeMedium, 48, 40},
		{model.StepInfill, model.GradeMedium, 48, 70},
		{model.StepFlatten, model.GradeMedium, 48, 35},
		{model.StepBind, model.GradeMedium, 48, 60},
		{model.StepClean, model.GradeHeavy, 36, 55},
		{model.StepInfill, model.GradeHeavy, 36, 75},
		{model.StepBind, model.GradeHeavy, 36, 65},
		{model.StepClean, model.GradeLight, 200, 60},
		{model.Step("varnish"), model.GradeLight, 48, 0},
	}
	for _, tc := range cases {
		if got := plan.MinutesFor(tc.step, tc.grade, tc.leaves); got != tc.want {
			t.Errorf("MinutesFor(%q, %q, %d) = %d, want %d",
				tc.step, tc.grade, tc.leaves, got, tc.want)
		}
	}
}

func TestMinutesForGrowsWithTheGrade(t *testing.T) {
	light := plan.MinutesFor(model.StepInfill, model.GradeLight, 100)
	medium := plan.MinutesFor(model.StepInfill, model.GradeMedium, 100)
	heavy := plan.MinutesFor(model.StepInfill, model.GradeHeavy, 100)
	if !(light < medium && medium < heavy) {
		t.Fatalf("the booking does not grow with the grade: %d, %d, %d", light, medium, heavy)
	}
}
