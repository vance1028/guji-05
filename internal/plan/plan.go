// Package plan builds the worksheet a restorer takes to the bench.
//
// A Plan is a small value type that carries a growing list of entries. Anything
// that has to change the plan takes a pointer receiver: a method on a value
// receiver works on a copy, so whatever it appends is thrown away when the method
// returns and the caller never sees it.
package plan

import (
	"fmt"
	"strings"

	"guji/internal/errs"
	"guji/internal/model"
)

// Entry is one line of the worksheet.
type Entry struct {
	Step model.Step `json:"step"`
	// StepLabel is the label the worksheet prints.
	StepLabel string `json:"step_label"`
	// BenchID is the bench the step is done at.
	BenchID string `json:"bench_id"`
	// Sheets is how many sheets of infill paper the step needs.
	Sheets int `json:"sheets"`
	// Minutes is how long the step is booked for.
	Minutes int `json:"minutes"`
}

// Plan is the worksheet of one ticket.
type Plan struct {
	TicketID string `json:"ticket_id"`
	VolumeID string `json:"volume_id"`
	// Entries are the lines of the worksheet, in the order they are worked.
	Entries []Entry `json:"entries"`
}

// New starts an empty worksheet.
func New(ticketID, volumeID string) *Plan {
	return &Plan{TicketID: ticketID, VolumeID: volumeID, Entries: make([]Entry, 0, len(model.Steps()))}
}

// Add puts one line on the worksheet.
//
// The receiver is a pointer because the line has to end up on the caller's plan,
// not on a copy of it.
func (p *Plan) Add(step model.Step, benchID string, sheets, minutes int) error {
	if p == nil {
		return errs.New(errs.CodeBadRequest, "add: no plan")
	}
	if !model.KnownStep(step) {
		return errs.New(errs.CodeStepUnknown, "step %q", step)
	}
	if sheets < 0 || minutes < 0 {
		return errs.New(errs.CodeBadRequest, "add: sheets and minutes must not be negative")
	}
	p.Entries = append(p.Entries, Entry{
		Step:      step,
		StepLabel: model.StepLabel(step),
		BenchID:   benchID,
		Sheets:    sheets,
		Minutes:   minutes,
	})
	return nil
}

// Steps returns the steps on the worksheet, in worksheet order.
func (p *Plan) Steps() []model.Step {
	if p == nil {
		return nil
	}
	out := make([]model.Step, 0, len(p.Entries))
	for _, entry := range p.Entries {
		out = append(out, entry.Step)
	}
	return out
}

// Sheets returns how many sheets the whole worksheet needs.
func (p *Plan) Sheets() int {
	if p == nil {
		return 0
	}
	total := 0
	for _, entry := range p.Entries {
		total += entry.Sheets
	}
	return total
}

// Minutes returns how long the whole worksheet is booked for.
func (p *Plan) Minutes() int {
	if p == nil {
		return 0
	}
	total := 0
	for _, entry := range p.Entries {
		total += entry.Minutes
	}
	return total
}

// Len returns how many lines the worksheet holds.
func (p *Plan) Len() int {
	if p == nil {
		return 0
	}
	return len(p.Entries)
}

// Holds reports whether a step is on the worksheet.
func (p *Plan) Holds(step model.Step) bool {
	if p == nil {
		return false
	}
	for _, entry := range p.Entries {
		if entry.Step == step {
			return true
		}
	}
	return false
}

// Text renders the worksheet the way the bench reads it.
func (p *Plan) Text() string {
	if p == nil {
		return ""
	}
	lines := make([]string, 0, len(p.Entries)+1)
	lines = append(lines, fmt.Sprintf("# %s %s  工序 %d 道  用纸 %d 张  工时 %d 分钟",
		p.TicketID, p.VolumeID, p.Len(), p.Sheets(), p.Minutes()))
	for i, entry := range p.Entries {
		lines = append(lines, fmt.Sprintf("%d. %-6s %-8s 用纸 %-3d 工时 %d 分钟",
			i+1, entry.StepLabel, entry.BenchID, entry.Sheets, entry.Minutes))
	}
	return strings.Join(lines, "\n") + "\n"
}

// SheetsFor returns how many sheets of infill paper one step of one volume needs.
//
// Only the infill step uses paper; how much depends on how badly the volume is
// damaged and how many leaves it holds.
func SheetsFor(step model.Step, grade model.Grade, leaves int) int {
	if step != model.StepInfill || leaves <= 0 {
		return 0
	}
	switch grade {
	case model.GradeLight:
		return (leaves + 9) / 10
	case model.GradeMedium:
		return (leaves + 4) / 5
	case model.GradeHeavy:
		return (leaves + 1) / 2
	default:
		return 0
	}
}

// MinutesFor returns how long one step of one volume is booked for.
func MinutesFor(step model.Step, grade model.Grade, leaves int) int {
	base := map[model.Step]int{
		model.StepSurvey:  20,
		model.StepClean:   40,
		model.StepDeacid:  30,
		model.StepInfill:  60,
		model.StepFlatten: 25,
		model.StepBind:    50,
	}[step]
	if base == 0 {
		return 0
	}
	weight := 1
	switch grade {
	case model.GradeMedium:
		weight = 2
	case model.GradeHeavy:
		weight = 3
	}
	return base + weight*((leaves+49)/50)*5
}
