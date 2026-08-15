package model_test

import (
	"testing"

	"guji/internal/model"
)

func TestGradesAndLabels(t *testing.T) {
	grades := model.Grades()
	if len(grades) != 3 {
		t.Fatalf("the desk uses %d grade(s), want 3", len(grades))
	}
	want := []model.Grade{model.GradeLight, model.GradeMedium, model.GradeHeavy}
	labels := []string{"轻度", "中度", "重度"}
	for i := range want {
		if grades[i] != want[i] {
			t.Errorf("grade %d = %q, want %q", i, grades[i], want[i])
		}
		if got := model.GradeLabel(want[i]); got != labels[i] {
			t.Errorf("GradeLabel(%q) = %q, want %q", want[i], got, labels[i])
		}
		if !model.KnownGrade(want[i]) {
			t.Errorf("KnownGrade(%q) = false", want[i])
		}
	}
	if model.KnownGrade(model.Grade("ruined")) || model.KnownGrade(model.Grade("")) {
		t.Error("KnownGrade accepted a grade the desk does not use")
	}
	if got := model.GradeLabel(model.Grade("x")); got != "x" {
		t.Errorf("GradeLabel of an unknown grade = %q", got)
	}
}

func TestStepsRunInOrder(t *testing.T) {
	steps := model.Steps()
	want := []model.Step{
		model.StepSurvey, model.StepClean, model.StepDeacid,
		model.StepInfill, model.StepFlatten, model.StepBind,
	}
	if len(steps) != len(want) {
		t.Fatalf("the run holds %d step(s), want %d", len(steps), len(want))
	}
	labels := []string{"检视", "清理", "脱酸", "补纸", "压平", "装帧"}
	for i := range want {
		if steps[i] != want[i] {
			t.Errorf("step %d = %q, want %q", i, steps[i], want[i])
		}
		if got := model.StepIndex(want[i]); got != i {
			t.Errorf("StepIndex(%q) = %d, want %d", want[i], got, i)
		}
		if got := model.StepLabel(want[i]); got != labels[i] {
			t.Errorf("StepLabel(%q) = %q, want %q", want[i], got, labels[i])
		}
		if !model.KnownStep(want[i]) {
			t.Errorf("KnownStep(%q) = false", want[i])
		}
	}
	if model.KnownStep(model.Step("varnish")) || model.KnownStep(model.Step("")) {
		t.Error("KnownStep accepted a step the run does not hold")
	}
	if got := model.StepIndex(model.Step("varnish")); got != -1 {
		t.Errorf("StepIndex of an unknown step = %d, want -1", got)
	}
}

func TestNextStep(t *testing.T) {
	cases := []struct {
		step model.Step
		next model.Step
		ok   bool
	}{
		{model.StepSurvey, model.StepClean, true},
		{model.StepClean, model.StepDeacid, true},
		{model.StepDeacid, model.StepInfill, true},
		{model.StepInfill, model.StepFlatten, true},
		{model.StepFlatten, model.StepBind, true},
		{model.StepBind, "", false},
		{model.Step("varnish"), "", false},
	}
	for _, tc := range cases {
		next, ok := model.NextStep(tc.step)
		if ok != tc.ok || next != tc.next {
			t.Errorf("NextStep(%q) = (%q, %v), want (%q, %v)", tc.step, next, ok, tc.next, tc.ok)
		}
	}
}

func TestTicketWalkedAndNextDue(t *testing.T) {
	ticket := model.Ticket{
		ID: "TK-0001", State: model.TicketOpen,
		Done: []model.Step{model.StepSurvey, model.StepClean},
	}
	if !ticket.Walked(model.StepSurvey) || !ticket.Walked(model.StepClean) {
		t.Error("a walked step was not reported as walked")
	}
	if ticket.Walked(model.StepDeacid) {
		t.Error("a step that has not been walked was reported as walked")
	}
	next, ok := ticket.NextDue()
	if !ok || next != model.StepDeacid {
		t.Fatalf("NextDue = (%q, %v), want deacid", next, ok)
	}
	if got := ticket.Progress(); got != 33 {
		t.Errorf("Progress = %d, want 33", got)
	}
}

func TestTicketNextDueOfAFinishedTicket(t *testing.T) {
	ticket := model.Ticket{ID: "TK-0003", State: model.TicketClosed, Done: model.Steps()}
	if _, ok := ticket.NextDue(); ok {
		t.Error("a finished ticket still has a step due")
	}
	if got := ticket.Progress(); got != 100 {
		t.Errorf("Progress = %d, want 100", got)
	}
}

func TestTicketNextDueOfAFreshTicket(t *testing.T) {
	ticket := model.Ticket{ID: "TK-0009", State: model.TicketOpen}
	next, ok := ticket.NextDue()
	if !ok || next != model.StepSurvey {
		t.Fatalf("NextDue = (%q, %v), want survey", next, ok)
	}
	if got := ticket.Progress(); got != 0 {
		t.Errorf("Progress = %d, want 0", got)
	}
}

func TestTicketNextDueSkipsAHoleInTheRun(t *testing.T) {
	// The desk sometimes writes down a later step first; the next one due is still
	// the earliest one that is missing.
	ticket := model.Ticket{
		ID: "TK-0009", Done: []model.Step{model.StepSurvey, model.StepDeacid},
	}
	next, ok := ticket.NextDue()
	if !ok || next != model.StepClean {
		t.Fatalf("NextDue = (%q, %v), want clean", next, ok)
	}
}

func TestTicketOpenAndClone(t *testing.T) {
	cases := map[model.TicketState]bool{
		model.TicketOpen:   true,
		model.TicketClosed: false,
		model.TicketOnHold: false,
	}
	for state, want := range cases {
		ticket := model.Ticket{State: state}
		if got := ticket.Open(); got != want {
			t.Errorf("a %s ticket is open = %v, want %v", state, got, want)
		}
	}

	ticket := &model.Ticket{ID: "TK-0001", Done: []model.Step{model.StepSurvey}}
	copied := ticket.Clone()
	copied.Done[0] = model.StepBind
	copied.Done = append(copied.Done, model.StepClean)
	if ticket.Done[0] != model.StepSurvey || len(ticket.Done) != 1 {
		t.Fatalf("the clone shares its step list: %v", ticket.Done)
	}
	var nilTicket *model.Ticket
	if nilTicket.Clone() != nil {
		t.Error("cloning nothing produced something")
	}
	if got := (&model.Ticket{ID: "TK-X"}).Clone(); got.Done != nil {
		t.Errorf("cloning a ticket without steps produced %v", got.Done)
	}
}

func TestBenchFitsAndClone(t *testing.T) {
	bench := model.Bench{ID: "B-01", Steps: []model.Step{model.StepSurvey, model.StepClean}}
	if !bench.Fits(model.StepSurvey) || !bench.Fits(model.StepClean) {
		t.Error("a bench refused a step it is fitted for")
	}
	if bench.Fits(model.StepBind) {
		t.Error("a bench accepted a step it is not fitted for")
	}

	copied := bench.Clone()
	copied.Steps[0] = model.StepBind
	if bench.Steps[0] != model.StepSurvey {
		t.Fatalf("the clone shares its step list: %v", bench.Steps)
	}
	if got := (model.Bench{ID: "B-X"}).Clone(); got.Steps != nil {
		t.Errorf("cloning a bench without steps produced %v", got.Steps)
	}
}

func TestVaultInRange(t *testing.T) {
	cases := []struct {
		name     string
		celsius  int
		humidity int
		want     bool
	}{
		{"middle", 190, 52, true},
		{"cold edge", model.MinCelsius, 50, true},
		{"warm edge", model.MaxCelsius, 50, true},
		{"dry edge", 190, model.MinHumidity, true},
		{"damp edge", 190, model.MaxHumidity, true},
		{"too cold", model.MinCelsius - 1, 50, false},
		{"too warm", model.MaxCelsius + 1, 50, false},
		{"too dry", 190, model.MinHumidity - 1, false},
		{"too damp", 190, model.MaxHumidity + 1, false},
		{"both wrong", 235, 67, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vault := model.Vault{Celsius: tc.celsius, Humidity: tc.humidity}
			if got := vault.InRange(); got != tc.want {
				t.Fatalf("InRange = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestVaultCelsiusLabel(t *testing.T) {
	cases := map[int]string{185: "18.5℃", 195: "19.5℃", 235: "23.5℃", 200: "20.0℃"}
	for celsius, want := range cases {
		vault := model.Vault{Celsius: celsius}
		if got := vault.CelsiusLabel(); got != want {
			t.Errorf("CelsiusLabel(%d) = %q, want %q", celsius, got, want)
		}
	}
}

func TestDrawKey(t *testing.T) {
	draw := model.Draw{TicketID: "TK-0003", Step: model.StepInfill, PaperCode: "P-MA-08", Sheets: 12}
	if got := draw.Key(); got != "TK-0003|infill" {
		t.Fatalf("Key = %q", got)
	}
	other := draw
	other.PaperCode = "P-MA-12"
	other.Sheets = 1
	if other.Key() != draw.Key() {
		t.Error("the key changed with something that is not part of it")
	}
	other.Step = model.StepClean
	if other.Key() == draw.Key() {
		t.Error("the key did not change with the step")
	}
}

func TestSortSteps(t *testing.T) {
	steps := []model.Step{model.StepBind, model.StepSurvey, model.StepInfill, model.StepClean}
	model.SortSteps(steps)
	want := []model.Step{model.StepSurvey, model.StepClean, model.StepInfill, model.StepBind}
	for i := range want {
		if steps[i] != want[i] {
			t.Fatalf("step %d = %q, want %q", i, steps[i], want[i])
		}
	}
}
