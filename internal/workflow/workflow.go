// Package workflow walks the tickets through the run of steps.
//
// A step is done at a bench, and a bench holds one volume at a time. Occupying a
// bench hands back a release, and that release has to run before the next volume
// is picked up: a release that only runs when the whole batch is finished keeps
// every bench busy for the rest of the batch, and the workshop runs out of
// benches after the first few volumes.
package workflow

import (
	"sort"
	"sync"

	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/paper"
	"guji/internal/plan"
	"guji/internal/store"
)

// Service walks the tickets.
type Service struct {
	store *store.Store

	mu sync.Mutex
	// held maps a bench to the ticket that is on it.
	held map[string]string
	// peak is the largest number of benches that were busy at the same time.
	peak int
}

// New builds a workflow service.
func New(st *store.Store) *Service {
	return &Service{store: st, held: map[string]string{}}
}

// Busy returns how many benches are busy right now.
func (s *Service) Busy() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.held)
}

// Peak returns the largest number of benches that were busy at the same time
// since the mark was last reset.
func (s *Service) Peak() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peak
}

// resetPeak starts a fresh high water mark at whatever is busy right now, so a
// batch or a run can report the most benches it held at once.
func (s *Service) resetPeak() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.peak = len(s.held)
}

// Holder returns the ticket that is on a bench, or the empty string when the
// bench is free.
func (s *Service) Holder(benchID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.held[benchID]
}

// occupy puts a ticket on a bench and hands back the release.
//
// The release is idempotent, so calling it twice is harmless.
func (s *Service) occupy(benchID, ticketID string) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if holder, busy := s.held[benchID]; busy {
		return nil, errs.New(errs.CodeBenchBusy,
			"bench %s already holds ticket %s", benchID, holder)
	}
	s.held[benchID] = ticketID
	if len(s.held) > s.peak {
		s.peak = len(s.held)
	}

	released := false
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if released {
			return
		}
		released = true
		if s.held[benchID] == ticketID {
			delete(s.held, benchID)
		}
	}, nil
}

// benchFor picks a free bench that is fitted for a step.
func (s *Service) benchFor(step model.Step) (model.Bench, error) {
	for _, bench := range s.store.ListBenches() {
		if !bench.Fits(step) {
			continue
		}
		if s.Holder(bench.ID) == "" {
			return bench, nil
		}
	}
	return model.Bench{}, errs.New(errs.CodeBenchBusy,
		"every bench fitted for %s is busy", step)
}

// Open opens a ticket for a volume.
func (s *Service) Open(volumeID string) (*model.Ticket, error) {
	volume, err := s.store.Volume(volumeID)
	if err != nil {
		return nil, err
	}
	if volume.Sealed {
		return nil, errs.New(errs.CodeVolumeSealed,
			"volume %s is sealed and must not be worked on", volume.ID)
	}
	for _, ticket := range s.store.ListTickets(store.TicketFilter{VolumeID: volumeID}) {
		if ticket.Open() {
			return nil, errs.New(errs.CodeTicketOpen,
				"volume %s already has the open ticket %s", volumeID, ticket.ID)
		}
	}

	leaf := paper.Leaf(volume)
	sheets := plan.SheetsFor(model.StepInfill, volume.Grade, volume.Leaves)
	match, err := paper.Pick(s.store.ListPapers(), leaf, sheets)
	if err != nil {
		return nil, err
	}

	ticket := &model.Ticket{
		ID:        s.store.NextTicketID(),
		VolumeID:  volume.ID,
		State:     model.TicketOpen,
		Done:      make([]model.Step, 0, len(model.Steps())),
		PaperCode: match.PaperCode,
	}
	if err := s.store.PutTicket(ticket); err != nil {
		return nil, err
	}
	return ticket.Clone(), nil
}

// Worksheet builds the worksheet of one ticket.
func (s *Service) Worksheet(ticketID string) (*plan.Plan, error) {
	ticket, err := s.store.Ticket(ticketID)
	if err != nil {
		return nil, err
	}
	volume, err := s.store.Volume(ticket.VolumeID)
	if err != nil {
		return nil, err
	}

	sheet := plan.New(ticket.ID, volume.ID)
	for _, step := range model.Steps() {
		if ticket.Walked(step) {
			continue
		}
		benchID := ""
		if bench, err := s.benchFor(step); err == nil {
			benchID = bench.ID
		}
		if err := sheet.Add(step,
			benchID,
			plan.SheetsFor(step, volume.Grade, volume.Leaves),
			plan.MinutesFor(step, volume.Grade, volume.Leaves)); err != nil {
			return nil, err
		}
	}
	return sheet, nil
}

// walkOne walks one step of one ticket.
//
// The bench is taken for this one step and let go before the function returns, so
// a caller that walks several steps in a row never holds two benches at once.
func (s *Service) walkOne(ticket *model.Ticket, volume model.Volume, step model.Step) error {
	bench, err := s.benchFor(step)
	if err != nil {
		return err
	}
	release, err := s.occupy(bench.ID, ticket.ID)
	if err != nil {
		return err
	}
	defer release()

	if sheets := plan.SheetsFor(step, volume.Grade, volume.Leaves); sheets > 0 {
		if err := s.store.TakeSheets(ticket.PaperCode, sheets); err != nil {
			return err
		}
		s.store.AppendDraw(model.Draw{
			TicketID:  ticket.ID,
			Step:      step,
			PaperCode: ticket.PaperCode,
			Sheets:    sheets,
		})
	}

	ticket.Done = append(ticket.Done, step)
	if _, more := ticket.NextDue(); !more {
		ticket.State = model.TicketClosed
	}
	return s.store.PutTicket(ticket)
}

// due works out the step a ticket has to walk next, refusing a ticket that
// cannot take work.
func (s *Service) due(ticketID string) (*model.Ticket, model.Volume, model.Step, error) {
	ticket, err := s.store.Ticket(ticketID)
	if err != nil {
		return nil, model.Volume{}, "", err
	}
	if !ticket.Open() {
		return nil, model.Volume{}, "", errs.New(errs.CodeTicketClosed,
			"ticket %s is %s", ticket.ID, ticket.State)
	}
	step, ok := ticket.NextDue()
	if !ok {
		return nil, model.Volume{}, "", errs.New(errs.CodeStepOutOfTurn,
			"ticket %s has walked every step", ticket.ID)
	}
	volume, err := s.store.Volume(ticket.VolumeID)
	if err != nil {
		return nil, model.Volume{}, "", err
	}
	return ticket, volume, step, nil
}

// Advance walks one ticket one step forward.
func (s *Service) Advance(ticketID string) (*model.Ticket, error) {
	ticket, volume, step, err := s.due(ticketID)
	if err != nil {
		return nil, err
	}
	if err := s.walkOne(ticket, volume, step); err != nil {
		return nil, err
	}
	return ticket.Clone(), nil
}

// RunResult is what one multi step run produced.
type RunResult struct {
	TicketID string `json:"ticket_id"`
	// Asked is how many steps the caller asked for.
	Asked int `json:"asked"`
	// Walked is how many steps were really walked.
	Walked int `json:"walked"`
	// Steps lists the steps that were walked, in order.
	Steps []model.Step `json:"steps"`
	// Done reports whether the ticket is finished.
	Done bool `json:"done"`
	// PeakBenches is the largest number of benches the run held at once.
	PeakBenches int `json:"peak_benches"`
	// Code is the code of the failure that stopped the run, empty when it went
	// through.
	Code errs.Code `json:"code,omitempty"`
	// Detail is the human readable part of that failure.
	Detail string `json:"detail,omitempty"`
}

// Run walks one ticket forward by up to steps steps.
//
// Every step lets its bench go before the next one is picked up, so a run of any
// length only ever needs one bench at a time. The run stops at the first step it
// cannot walk and reports how far it came.
func (s *Service) Run(ticketID string, steps int) (RunResult, error) {
	result := RunResult{TicketID: ticketID, Asked: steps, Steps: make([]model.Step, 0)}
	if steps <= 0 {
		return result, errs.New(errs.CodeBadRequest, "run: steps must be positive")
	}

	s.resetPeak()
	for i := 0; i < steps; i++ {
		ticket, volume, step, err := s.due(ticketID)
		if err != nil {
			result.Code = errs.CodeOf(err)
			result.Detail = errs.DetailOf(err)
			if i == 0 {
				result.PeakBenches = s.Peak()
				return result, err
			}
			break
		}
		if err := s.walkOne(ticket, volume, step); err != nil {
			result.Code = errs.CodeOf(err)
			result.Detail = errs.DetailOf(err)
			break
		}
		result.Walked++
		result.Steps = append(result.Steps, step)
	}

	result.PeakBenches = s.Peak()
	if ticket, err := s.store.Ticket(ticketID); err == nil {
		result.Done = ticket.State == model.TicketClosed
	}
	return result, nil
}

// Outcome is what happened to one ticket of a batch.
type Outcome struct {
	TicketID string `json:"ticket_id"`
	VolumeID string `json:"volume_id"`
	// Step is the step that was walked, empty when nothing was walked.
	Step model.Step `json:"step,omitempty"`
	// BenchID is the bench the step was done at.
	BenchID string `json:"bench_id,omitempty"`
	// Code is the code of the failure, empty when the step was walked.
	Code errs.Code `json:"code,omitempty"`
	// Detail is the human readable part of the failure.
	Detail string `json:"detail,omitempty"`
}

// Walked reports whether the ticket moved forward.
func (o Outcome) Walked() bool {
	return o.Step != "" && o.Code == ""
}

// BatchResult is the outcome of one batch.
type BatchResult struct {
	Submitted int       `json:"submitted"`
	Walked    int       `json:"walked"`
	Refused   int       `json:"refused"`
	Outcomes  []Outcome `json:"outcomes"`
	// PeakBenches is the largest number of benches that were busy at once while
	// the batch ran.
	PeakBenches int `json:"peak_benches"`
}

// AdvanceBatch walks a whole list of tickets one step forward each.
//
// The tickets are walked one after another and each one lets its bench go before
// the next one is picked up, so a batch never needs more than one bench at a
// time however long it is.
func (s *Service) AdvanceBatch(ticketIDs []string) BatchResult {
	result := BatchResult{Submitted: len(ticketIDs), Outcomes: make([]Outcome, 0, len(ticketIDs))}
	s.resetPeak()
	for _, ticketID := range ticketIDs {
		outcome := Outcome{TicketID: ticketID}
		if ticket, err := s.store.Ticket(ticketID); err == nil {
			outcome.VolumeID = ticket.VolumeID
			if step, ok := ticket.NextDue(); ok {
				outcome.Step = step
			}
		}

		ticket, err := s.Advance(ticketID)
		if err != nil {
			outcome.Step = ""
			outcome.Code = errs.CodeOf(err)
			outcome.Detail = errs.DetailOf(err)
			result.Refused++
			result.Outcomes = append(result.Outcomes, outcome)
			continue
		}
		if len(ticket.Done) > 0 {
			outcome.Step = ticket.Done[len(ticket.Done)-1]
		}
		result.Walked++
		result.Outcomes = append(result.Outcomes, outcome)
	}
	result.PeakBenches = s.Peak()
	return result
}

// Hold puts a ticket on hold.
func (s *Service) Hold(ticketID string) (*model.Ticket, error) {
	ticket, err := s.store.Ticket(ticketID)
	if err != nil {
		return nil, err
	}
	if !ticket.Open() {
		return nil, errs.New(errs.CodeTicketClosed, "ticket %s is %s", ticket.ID, ticket.State)
	}
	ticket.State = model.TicketOnHold
	if err := s.store.PutTicket(ticket); err != nil {
		return nil, err
	}
	return ticket.Clone(), nil
}

// Resume takes a ticket off hold.
func (s *Service) Resume(ticketID string) (*model.Ticket, error) {
	ticket, err := s.store.Ticket(ticketID)
	if err != nil {
		return nil, err
	}
	if ticket.State != model.TicketOnHold {
		return nil, errs.New(errs.CodeBadRequest, "ticket %s is %s", ticket.ID, ticket.State)
	}
	ticket.State = model.TicketOpen
	if err := s.store.PutTicket(ticket); err != nil {
		return nil, err
	}
	return ticket.Clone(), nil
}

// Queue returns the open tickets in the order the desk works them.
func (s *Service) Queue() []*model.Ticket {
	tickets := s.store.ListTickets(store.TicketFilter{State: model.TicketOpen})
	sort.SliceStable(tickets, func(i, j int) bool {
		return len(tickets[i].Done) > len(tickets[j].Done)
	})
	return tickets
}
