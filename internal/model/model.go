// Package model holds the guji domain types.
//
// The workshop restores old bound volumes. A volume comes in, the desk opens a
// ticket for it, the ticket walks a fixed run of steps, each step draws paper and
// occupies a bench, and the volume goes back into the vault when the ticket is
// closed.
package model

import (
	"fmt"
	"sort"
	"strings"
)

// Grade is how badly damaged a volume is.
type Grade string

// The damage grades the desk uses.
const (
	GradeLight  Grade = "light"
	GradeMedium Grade = "medium"
	GradeHeavy  Grade = "heavy"
)

// Grades returns every grade, from lightest to heaviest.
func Grades() []Grade {
	return []Grade{GradeLight, GradeMedium, GradeHeavy}
}

// KnownGrade reports whether value names a grade the desk uses.
func KnownGrade(value Grade) bool {
	for _, grade := range Grades() {
		if grade == value {
			return true
		}
	}
	return false
}

// GradeLabel renders the grade the way the worksheet prints it.
func GradeLabel(grade Grade) string {
	switch grade {
	case GradeLight:
		return "轻度"
	case GradeMedium:
		return "中度"
	case GradeHeavy:
		return "重度"
	default:
		return string(grade)
	}
}

// Step is one stage of the restoration run.
type Step string

// The steps a ticket walks, in order.
const (
	StepSurvey  Step = "survey"
	StepClean   Step = "clean"
	StepDeacid  Step = "deacid"
	StepInfill  Step = "infill"
	StepFlatten Step = "flatten"
	StepBind    Step = "bind"
)

// Steps returns the run of steps in the order they have to be walked.
func Steps() []Step {
	return []Step{StepSurvey, StepClean, StepDeacid, StepInfill, StepFlatten, StepBind}
}

// KnownStep reports whether value names a step of the run.
func KnownStep(value Step) bool {
	for _, step := range Steps() {
		if step == value {
			return true
		}
	}
	return false
}

// StepIndex returns the position of a step in the run, or -1 when it is not a
// step of the run.
func StepIndex(value Step) int {
	for i, step := range Steps() {
		if step == value {
			return i
		}
	}
	return -1
}

// StepLabel renders the step the way the worksheet prints it.
func StepLabel(step Step) string {
	switch step {
	case StepSurvey:
		return "检视"
	case StepClean:
		return "清理"
	case StepDeacid:
		return "脱酸"
	case StepInfill:
		return "补纸"
	case StepFlatten:
		return "压平"
	case StepBind:
		return "装帧"
	default:
		return string(step)
	}
}

// NextStep returns the step that follows one step, and whether there is one.
func NextStep(step Step) (Step, bool) {
	index := StepIndex(step)
	if index < 0 || index+1 >= len(Steps()) {
		return "", false
	}
	return Steps()[index+1], true
}

// Volume is one bound volume on the books.
type Volume struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Dynasty is the period the volume is catalogued under.
	Dynasty string `json:"dynasty"`
	// Leaves is how many leaves the volume holds.
	Leaves int   `json:"leaves"`
	Grade  Grade `json:"grade"`
	// Sealed reports whether the volume may not be worked on at all.
	Sealed bool `json:"sealed"`
	// VaultID is the vault the volume is kept in.
	VaultID string `json:"vault_id"`
}

// Paper is one kind of infill paper in the store room.
type Paper struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Fibre is what the paper is made of.
	Fibre string `json:"fibre"`
	// GramsPerSheet is the weight of one sheet.
	GramsPerSheet int `json:"grams_per_sheet"`
	// Thickness is the thickness in hundredths of a millimetre.
	Thickness int `json:"thickness"`
	// Sheets is how many sheets are on the shelf.
	Sheets int `json:"sheets"`
}

// TicketState is where a restoration ticket stands.
type TicketState string

// Ticket states.
const (
	TicketOpen   TicketState = "open"
	TicketClosed TicketState = "closed"
	TicketOnHold TicketState = "on_hold"
)

// Ticket is one restoration job.
type Ticket struct {
	ID       string      `json:"id"`
	VolumeID string      `json:"volume_id"`
	State    TicketState `json:"state"`
	// Done lists the steps that are already walked, in the order they happened.
	Done []Step `json:"done"`
	// PaperCode is the infill paper the desk picked for this ticket.
	PaperCode string `json:"paper_code"`
	// Note carries what the restorer wrote down.
	Note string `json:"note,omitempty"`
}

// Open reports whether the ticket still takes work.
func (t Ticket) Open() bool {
	return t.State == TicketOpen
}

// Walked reports whether a step is already behind this ticket.
func (t Ticket) Walked(step Step) bool {
	for _, done := range t.Done {
		if done == step {
			return true
		}
	}
	return false
}

// NextDue returns the step this ticket has to walk next, and whether there is
// one left.
func (t Ticket) NextDue() (Step, bool) {
	for _, step := range Steps() {
		if !t.Walked(step) {
			return step, true
		}
	}
	return "", false
}

// Progress returns how far the ticket has come, in whole percent.
func (t Ticket) Progress() int {
	return len(t.Done) * 100 / len(Steps())
}

// Clone copies the ticket value, including its step list.
func (t *Ticket) Clone() *Ticket {
	if t == nil {
		return nil
	}
	out := *t
	if t.Done != nil {
		out.Done = make([]Step, len(t.Done))
		copy(out.Done, t.Done)
	}
	return &out
}

// Bench is one work bench of the workshop.
type Bench struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Steps lists the steps this bench is fitted for.
	Steps []Step `json:"steps"`
}

// Fits reports whether the bench is fitted for a step.
func (b Bench) Fits(step Step) bool {
	for _, own := range b.Steps {
		if own == step {
			return true
		}
	}
	return false
}

// Clone copies the bench value, including its step list.
func (b Bench) Clone() Bench {
	out := b
	if b.Steps != nil {
		out.Steps = make([]Step, len(b.Steps))
		copy(out.Steps, b.Steps)
	}
	return out
}

// Vault is one store room the volumes are kept in.
type Vault struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Celsius is the measured temperature in tenths of a degree.
	Celsius int `json:"celsius"`
	// Humidity is the measured relative humidity in whole percent.
	Humidity int `json:"humidity"`
}

// The range a vault has to stay inside.
const (
	MinCelsius  = 160
	MaxCelsius  = 220
	MinHumidity = 45
	MaxHumidity = 60
)

// InRange reports whether the vault is inside the range it has to keep.
func (v Vault) InRange() bool {
	return v.Celsius >= MinCelsius && v.Celsius <= MaxCelsius &&
		v.Humidity >= MinHumidity && v.Humidity <= MaxHumidity
}

// CelsiusLabel renders the temperature the way the log prints it.
func (v Vault) CelsiusLabel() string {
	return fmt.Sprintf("%d.%d℃", v.Celsius/10, v.Celsius%10)
}

// Draw is one draw of paper from the store room.
type Draw struct {
	TicketID  string `json:"ticket_id"`
	Step      Step   `json:"step"`
	PaperCode string `json:"paper_code"`
	// Sheets is how many sheets the draw took.
	Sheets int `json:"sheets"`
}

// Key identifies the draw of one step of one ticket.
func (d Draw) Key() string {
	return strings.Join([]string{d.TicketID, string(d.Step)}, "|")
}

// SortSteps orders steps by their place in the run, in place.
func SortSteps(steps []Step) {
	sort.Slice(steps, func(i, j int) bool {
		return StepIndex(steps[i]) < StepIndex(steps[j])
	})
}
