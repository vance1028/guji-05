// Package ledger adds the paper draws up.
//
// The store room wants two views of the same draws: one line per kind of paper,
// and one line per step of the run. Both are built by walking the draws once and
// accumulating into a map keyed by paper code or step.
//
// A map value of struct type is not addressable, so an accumulator has to be
// read out, changed, and written back under the same key. Reading it out and
// changing the copy without writing it back leaves the map untouched.
package ledger

import (
	"sort"

	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/store"
)

// Service adds the draws up.
type Service struct {
	store *store.Store
}

// New builds a ledger service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// PaperUse is how much of one kind of paper the workshop drew.
type PaperUse struct {
	PaperCode string `json:"paper_code"`
	Name      string `json:"name"`
	// Draws is how many draws took this paper.
	Draws int `json:"draws"`
	// Sheets is how many sheets went out in total.
	Sheets int `json:"sheets"`
	// Grams is the weight of those sheets.
	Grams int `json:"grams"`
	// Tickets is how many different tickets drew this paper.
	Tickets int `json:"tickets"`
}

// ByPaper adds the draws up per kind of paper, the heaviest use first.
func (s *Service) ByPaper(ticketID string) []PaperUse {
	rows := map[string]PaperUse{}
	seen := map[string]map[string]struct{}{}

	for _, draw := range s.store.Draws(ticketID) {
		row, ok := rows[draw.PaperCode]
		if !ok {
			row = PaperUse{PaperCode: draw.PaperCode}
			if paper, err := s.store.Paper(draw.PaperCode); err == nil {
				row.Name = paper.Name
			}
			seen[draw.PaperCode] = map[string]struct{}{}
		}
		row.Draws++
		row.Sheets += draw.Sheets
		if paper, err := s.store.Paper(draw.PaperCode); err == nil {
			row.Grams += draw.Sheets * paper.GramsPerSheet
		}
		if _, held := seen[draw.PaperCode][draw.TicketID]; !held {
			seen[draw.PaperCode][draw.TicketID] = struct{}{}
			row.Tickets++
		}
		// The map holds values, not pointers, so the changed copy has to go back
		// under the same key or none of the counting above sticks.
		rows[draw.PaperCode] = row
	}

	out := make([]PaperUse, 0, len(rows))
	for _, row := range rows {
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sheets != out[j].Sheets {
			return out[i].Sheets > out[j].Sheets
		}
		return out[i].PaperCode < out[j].PaperCode
	})
	return out
}

// StepUse is how much paper one step of the run drew.
type StepUse struct {
	Step model.Step `json:"step"`
	// StepLabel is the label the worksheet prints.
	StepLabel string `json:"step_label"`
	// Draws is how many draws this step took.
	Draws int `json:"draws"`
	// Sheets is how many sheets went out.
	Sheets int `json:"sheets"`
}

// ByStep adds the draws up per step of the run, in the order of the run.
func (s *Service) ByStep(ticketID string) []StepUse {
	rows := map[model.Step]StepUse{}
	for _, draw := range s.store.Draws(ticketID) {
		row, ok := rows[draw.Step]
		if !ok {
			row = StepUse{Step: draw.Step, StepLabel: model.StepLabel(draw.Step)}
		}
		row.Draws++
		row.Sheets += draw.Sheets
		rows[draw.Step] = row
	}

	out := make([]StepUse, 0, len(rows))
	for _, step := range model.Steps() {
		if row, ok := rows[step]; ok {
			out = append(out, row)
		}
	}
	return out
}

// Totals is what the whole ledger adds up to.
type Totals struct {
	// Draws is how many draws are on the books.
	Draws int `json:"draws"`
	// Sheets is how many sheets went out.
	Sheets int `json:"sheets"`
	// Grams is the weight of those sheets.
	Grams int `json:"grams"`
	// Papers is how many kinds of paper were drawn.
	Papers int `json:"papers"`
	// Tickets is how many tickets drew anything.
	Tickets int `json:"tickets"`
}

// Sum adds the whole ledger up.
func (s *Service) Sum(ticketID string) Totals {
	totals := Totals{}
	tickets := map[string]struct{}{}
	for _, row := range s.ByPaper(ticketID) {
		totals.Papers++
		totals.Draws += row.Draws
		totals.Sheets += row.Sheets
		totals.Grams += row.Grams
	}
	for _, draw := range s.store.Draws(ticketID) {
		tickets[draw.TicketID] = struct{}{}
	}
	totals.Tickets = len(tickets)
	return totals
}

// Shelf is one line of the store room shelf report.
type Shelf struct {
	PaperCode string `json:"paper_code"`
	Name      string `json:"name"`
	// Sheets is how many sheets are left on the shelf.
	Sheets int `json:"sheets"`
	// Drawn is how many sheets have gone out.
	Drawn int `json:"drawn"`
	// Low reports whether the shelf is down to its last sheets.
	Low bool `json:"low"`
}

// LowWater is how few sheets count as running low.
const LowWater = 20

// Shelves reports what is left on the shelf next to what has gone out.
func (s *Service) Shelves() []Shelf {
	drawn := map[string]int{}
	for _, row := range s.ByPaper("") {
		drawn[row.PaperCode] = row.Sheets
	}

	papers := s.store.ListPapers()
	out := make([]Shelf, 0, len(papers))
	for _, paper := range papers {
		out = append(out, Shelf{
			PaperCode: paper.Code,
			Name:      paper.Name,
			Sheets:    paper.Sheets,
			Drawn:     drawn[paper.Code],
			Low:       paper.Sheets <= LowWater,
		})
	}
	return out
}

// Use returns the ledger line of one kind of paper.
func (s *Service) Use(paperCode string) (PaperUse, error) {
	if _, err := s.store.Paper(paperCode); err != nil {
		return PaperUse{}, err
	}
	for _, row := range s.ByPaper("") {
		if row.PaperCode == paperCode {
			return row, nil
		}
	}
	return PaperUse{}, errs.New(errs.CodePaperNotFound,
		"paper %s has no draws on the books", paperCode)
}
