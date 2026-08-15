package plan_test

import (
	"testing"

	"guji/internal/model"
	"guji/internal/plan"
)

// The tests in this file pin that a line put on a worksheet stays on it.
//
// Plan 是一个小值类型，往它上面加一行的方法必须作用在调用方那份 Plan 上，
// 而不是它的一份副本上：副本在方法返回时就没了，调用方手里的工序单还是空的。

func TestWorksheetEntriesSurviveOneAdd(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if err := sheet.Add(model.StepDeacid, "B-02", 0, 40); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	if sheet.Len() != 1 {
		t.Fatalf("Len = %d, want 1: the line has to end up on the caller's worksheet", sheet.Len())
	}
	if len(sheet.Entries) != 1 {
		t.Fatalf("Entries holds %d line(s), want 1", len(sheet.Entries))
	}
	if sheet.Entries[0].Step != model.StepDeacid {
		t.Fatalf("the line is %+v", sheet.Entries[0])
	}
}

func TestWorksheetEntriesSurviveTheWholeRun(t *testing.T) {
	sheet := plan.New("TK-0009", "V-0004")
	for i, step := range model.Steps() {
		if err := sheet.Add(step, "B-01", i, 10*(i+1)); err != nil {
			t.Fatalf("Add(%q) returned %v", step, err)
		}
		if sheet.Len() != i+1 {
			t.Fatalf("after adding %d line(s) Len = %d", i+1, sheet.Len())
		}
	}
	if sheet.Len() != len(model.Steps()) {
		t.Fatalf("Len = %d, want %d", sheet.Len(), len(model.Steps()))
	}
	// 0+1+2+3+4+5 sheets and 10+20+30+40+50+60 minutes.
	if got := sheet.Sheets(); got != 15 {
		t.Errorf("Sheets = %d, want 15", got)
	}
	if got := sheet.Minutes(); got != 210 {
		t.Errorf("Minutes = %d, want 210", got)
	}
}

func TestWorksheetEntriesAreVisibleThroughEveryReader(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if err := sheet.Add(model.StepInfill, "B-03", 10, 70); err != nil {
		t.Fatalf("Add returned %v", err)
	}

	if !sheet.Holds(model.StepInfill) {
		t.Error("Holds does not see the line")
	}
	steps := sheet.Steps()
	if len(steps) != 1 || steps[0] != model.StepInfill {
		t.Errorf("Steps = %v", steps)
	}
	if sheet.Sheets() != 10 {
		t.Errorf("Sheets = %d, want 10", sheet.Sheets())
	}
	if sheet.Minutes() != 70 {
		t.Errorf("Minutes = %d, want 70", sheet.Minutes())
	}
	if len(sheet.Entries) != 1 {
		t.Errorf("Entries holds %d line(s), want 1", len(sheet.Entries))
	}
}

func TestWorksheetEntriesShowUpInTheRenderedText(t *testing.T) {
	sheet := plan.New("TK-0002", "V-0003")
	steps := []model.Step{model.StepClean, model.StepDeacid, model.StepInfill}
	for _, step := range steps {
		if err := sheet.Add(step, "B-01", 0, 30); err != nil {
			t.Fatalf("Add(%q) returned %v", step, err)
		}
	}
	text := sheet.Text()
	rows := 0
	for _, line := range splitLines(text) {
		if line != "" {
			rows++
		}
	}
	if rows != len(steps)+1 {
		t.Fatalf("the worksheet renders %d row(s), want a heading and %d step(s):\n%s",
			rows, len(steps), text)
	}
	for _, step := range steps {
		if !contains(text, model.StepLabel(step)) {
			t.Errorf("the worksheet never prints %q:\n%s", model.StepLabel(step), text)
		}
	}
}

func TestWorksheetEntriesGrowOneAtATime(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	for want := 1; want <= 4; want++ {
		if err := sheet.Add(model.StepClean, "B-01", 1, 10); err != nil {
			t.Fatalf("Add returned %v", err)
		}
		if sheet.Len() != want {
			t.Fatalf("after %d Add(s) Len = %d, want %d", want, sheet.Len(), want)
		}
		if sheet.Sheets() != want {
			t.Fatalf("after %d Add(s) Sheets = %d, want %d", want, sheet.Sheets(), want)
		}
	}
}

func TestWorksheetEntriesOfAWorksheetPassedAround(t *testing.T) {
	// A worksheet is handed to a helper that puts more lines on it; the caller has
	// to see those lines afterwards.
	sheet := plan.New("TK-0001", "V-0001")
	fill := func(target *plan.Plan) error {
		for _, step := range []model.Step{model.StepFlatten, model.StepBind} {
			if err := target.Add(step, "B-04", 0, 25); err != nil {
				return err
			}
		}
		return nil
	}
	if err := fill(sheet); err != nil {
		t.Fatalf("fill returned %v", err)
	}
	if sheet.Len() != 2 {
		t.Fatalf("Len = %d, want 2: the helper's lines have to be on the caller's worksheet",
			sheet.Len())
	}
	if !sheet.Holds(model.StepFlatten) || !sheet.Holds(model.StepBind) {
		t.Fatalf("the worksheet holds %v", sheet.Steps())
	}
}

func TestWorksheetEntriesAreNotAddedWhenAddRefuses(t *testing.T) {
	sheet := plan.New("TK-0001", "V-0001")
	if err := sheet.Add(model.StepClean, "B-01", 0, 10); err != nil {
		t.Fatalf("Add returned %v", err)
	}
	if err := sheet.Add(model.Step("varnish"), "B-01", 0, 10); err == nil {
		t.Fatal("Add of an unknown step reported success")
	}
	if err := sheet.Add(model.StepClean, "B-01", -1, 10); err == nil {
		t.Fatal("Add of negative sheets reported success")
	}
	if sheet.Len() != 1 {
		t.Fatalf("Len = %d, want 1: only the one good line belongs on the worksheet", sheet.Len())
	}
}

func splitLines(text string) []string {
	out := make([]string, 0, 8)
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			out = append(out, text[start:i])
			start = i + 1
		}
	}
	if start < len(text) {
		out = append(out, text[start:])
	}
	return out
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
