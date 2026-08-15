// This file holds the shapes the HTTP layer hands out.
//
// A list that came back empty is still a list: every builder below starts from a
// slice with room for what it is about to hold, so an empty answer renders as an
// empty JSON array. A nil slice would render as null instead, and a client that
// walks the field would have to special case it.
package api

import (
	"guji/internal/model"
	"guji/internal/paper"
	"guji/internal/plan"
	"guji/internal/store"
)

// VolumeView is the shape the API hands out for one volume.
type VolumeView struct {
	ID      string      `json:"id"`
	Title   string      `json:"title"`
	Dynasty string      `json:"dynasty"`
	Leaves  int         `json:"leaves"`
	Grade   model.Grade `json:"grade"`
	// GradeLabel is the label the worksheet prints.
	GradeLabel string `json:"grade_label"`
	Sealed     bool   `json:"sealed"`
	VaultID    string `json:"vault_id"`
	// Tickets lists the tickets opened for this volume, oldest first.
	Tickets []string `json:"tickets"`
	// InfillSheets is how many sheets the infill step would need.
	InfillSheets int `json:"infill_sheets"`
}

// volumeView builds the view of one volume.
func (s *Server) volumeView(volume model.Volume) VolumeView {
	tickets := make([]string, 0, 2)
	for _, ticket := range s.deps.Store.ListTickets(store.TicketFilter{VolumeID: volume.ID}) {
		tickets = append(tickets, ticket.ID)
	}
	return VolumeView{
		ID:           volume.ID,
		Title:        volume.Title,
		Dynasty:      volume.Dynasty,
		Leaves:       volume.Leaves,
		Grade:        volume.Grade,
		GradeLabel:   model.GradeLabel(volume.Grade),
		Sealed:       volume.Sealed,
		VaultID:      volume.VaultID,
		Tickets:      tickets,
		InfillSheets: plan.SheetsFor(model.StepInfill, volume.Grade, volume.Leaves),
	}
}

// TicketView is the shape the API hands out for one ticket.
type TicketView struct {
	ID       string            `json:"id"`
	VolumeID string            `json:"volume_id"`
	State    model.TicketState `json:"state"`
	// Done lists the steps already walked, in the order they happened.
	Done []model.Step `json:"done"`
	// DoneLabels are the labels of those steps.
	DoneLabels []string `json:"done_labels"`
	// Next is the step the ticket has to walk next, empty when it is through.
	Next model.Step `json:"next,omitempty"`
	// Progress is how far the ticket has come, in whole percent.
	Progress  int    `json:"progress"`
	PaperCode string `json:"paper_code"`
	Note      string `json:"note,omitempty"`
}

// ticketView builds the view of one ticket.
func ticketView(ticket *model.Ticket) TicketView {
	done := make([]model.Step, 0, len(ticket.Done))
	labels := make([]string, 0, len(ticket.Done))
	for _, step := range ticket.Done {
		done = append(done, step)
		labels = append(labels, model.StepLabel(step))
	}
	view := TicketView{
		ID:         ticket.ID,
		VolumeID:   ticket.VolumeID,
		State:      ticket.State,
		Done:       done,
		DoneLabels: labels,
		Progress:   ticket.Progress(),
		PaperCode:  ticket.PaperCode,
		Note:       ticket.Note,
	}
	if next, ok := ticket.NextDue(); ok {
		view.Next = next
	}
	return view
}

// MatchView is the shape the API hands out for the paper candidates of a volume.
type MatchView struct {
	VolumeID string `json:"volume_id"`
	// Fibre is the fibre the leaf is made of.
	Fibre string `json:"fibre"`
	// Grams is the weight of one leaf.
	Grams int `json:"grams"`
	// Thickness is the thickness of one leaf.
	Thickness int `json:"thickness"`
	// Sheets is how many sheets the infill step would need.
	Sheets int `json:"sheets"`
	// Candidates lists every paper that could patch the leaf, the closest first;
	// it is an empty list when nothing fits.
	Candidates []paper.Match `json:"candidates"`
}

// matchView builds the paper candidate view of one volume.
func (s *Server) matchView(volume model.Volume) MatchView {
	leaf := paper.Leaf(volume)
	sheets := plan.SheetsFor(model.StepInfill, volume.Grade, volume.Leaves)
	return MatchView{
		VolumeID:   volume.ID,
		Fibre:      leaf.Fibre,
		Grams:      leaf.Grams,
		Thickness:  leaf.Thickness,
		Sheets:     sheets,
		Candidates: paper.Candidates(s.deps.Store.ListPapers(), leaf),
	}
}

// PlanView is the shape the API hands out for one worksheet.
type PlanView struct {
	TicketID string `json:"ticket_id"`
	VolumeID string `json:"volume_id"`
	// Entries are the lines of the worksheet, an empty list when nothing is left.
	Entries []plan.Entry `json:"entries"`
	Sheets  int          `json:"sheets"`
	Minutes int          `json:"minutes"`
}

// planView builds the view of one worksheet.
func planView(sheet *plan.Plan) PlanView {
	entries := make([]plan.Entry, 0, sheet.Len())
	entries = append(entries, sheet.Entries...)
	return PlanView{
		TicketID: sheet.TicketID,
		VolumeID: sheet.VolumeID,
		Entries:  entries,
		Sheets:   sheet.Sheets(),
		Minutes:  sheet.Minutes(),
	}
}
