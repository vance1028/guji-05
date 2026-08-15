// Package report joins the volumes, the tickets and the store room into the
// views the desk looks at.
package report

import (
	"sort"

	"guji/internal/ledger"
	"guji/internal/model"
	"guji/internal/store"
	"guji/internal/workflow"
)

// Service builds the reports.
type Service struct {
	store    *store.Store
	ledger   *ledger.Service
	workflow *workflow.Service
}

// New builds a report service.
func New(st *store.Store, led *ledger.Service, flow *workflow.Service) *Service {
	return &Service{store: st, ledger: led, workflow: flow}
}

// Overview is the front page of the desk dashboard.
type Overview struct {
	// Volumes counts the volumes on the books.
	Volumes int `json:"volumes"`
	// SealedVolumes counts the ones that must not be worked on.
	SealedVolumes int `json:"sealed_volumes"`
	// Tickets counts the restoration jobs.
	Tickets int `json:"tickets"`
	// OpenTickets counts the ones that still take work.
	OpenTickets int `json:"open_tickets"`
	// ClosedTickets counts the finished ones.
	ClosedTickets int `json:"closed_tickets"`
	// HeldTickets counts the ones on hold.
	HeldTickets int `json:"held_tickets"`
	// StepsWalked counts the steps the whole workshop has walked.
	StepsWalked int `json:"steps_walked"`
	// Benches counts the work benches.
	Benches int `json:"benches"`
	// BusyBenches counts the ones that are busy right now.
	BusyBenches int `json:"busy_benches"`
	// Papers counts the kinds of paper in the store room.
	Papers int `json:"papers"`
	// SheetsLeft counts the sheets still on the shelf.
	SheetsLeft int `json:"sheets_left"`
	// SheetsDrawn counts the sheets that have gone out.
	SheetsDrawn int `json:"sheets_drawn"`
	// Vaults counts the store rooms.
	Vaults int `json:"vaults"`
	// VaultsOutOfRange counts the ones outside the range they have to keep.
	VaultsOutOfRange int `json:"vaults_out_of_range"`
}

// Progress returns how far the workshop has come through its tickets, in whole
// percent of the steps that would finish every ticket.
func (o Overview) Progress() int {
	if o.Tickets == 0 {
		return 0
	}
	return o.StepsWalked * 100 / (o.Tickets * len(model.Steps()))
}

// Overview computes the front page of the dashboard.
func (s *Service) Overview() Overview {
	overview := Overview{}

	volumes := s.store.ListVolumes(store.VolumeFilter{})
	overview.Volumes = len(volumes)
	for _, volume := range volumes {
		if volume.Sealed {
			overview.SealedVolumes++
		}
	}

	tickets := s.store.ListTickets(store.TicketFilter{})
	overview.Tickets = len(tickets)
	for _, ticket := range tickets {
		switch ticket.State {
		case model.TicketOpen:
			overview.OpenTickets++
		case model.TicketClosed:
			overview.ClosedTickets++
		case model.TicketOnHold:
			overview.HeldTickets++
		}
		overview.StepsWalked += len(ticket.Done)
	}

	overview.Benches = len(s.store.ListBenches())
	overview.BusyBenches = s.workflow.Busy()

	for _, shelf := range s.ledger.Shelves() {
		overview.Papers++
		overview.SheetsLeft += shelf.Sheets
		overview.SheetsDrawn += shelf.Drawn
	}

	vaults := s.store.ListVaults()
	overview.Vaults = len(vaults)
	for _, vault := range vaults {
		if !vault.InRange() {
			overview.VaultsOutOfRange++
		}
	}
	return overview
}

// GradeRow is one damage grade's share of the books.
type GradeRow struct {
	Grade model.Grade `json:"grade"`
	// GradeLabel is the label the worksheet prints.
	GradeLabel string `json:"grade_label"`
	// Volumes counts the volumes of this grade.
	Volumes int `json:"volumes"`
	// Leaves counts their leaves.
	Leaves int `json:"leaves"`
	// Tickets counts the tickets opened for them.
	Tickets int `json:"tickets"`
}

// Grades breaks the books down by damage grade, from lightest to heaviest.
func (s *Service) Grades() []GradeRow {
	rows := map[model.Grade]GradeRow{}
	for _, grade := range model.Grades() {
		rows[grade] = GradeRow{Grade: grade, GradeLabel: model.GradeLabel(grade)}
	}
	for _, volume := range s.store.ListVolumes(store.VolumeFilter{}) {
		row, ok := rows[volume.Grade]
		if !ok {
			continue
		}
		row.Volumes++
		row.Leaves += volume.Leaves
		row.Tickets += len(s.store.ListTickets(store.TicketFilter{VolumeID: volume.ID}))
		rows[volume.Grade] = row
	}

	out := make([]GradeRow, 0, len(rows))
	for _, grade := range model.Grades() {
		out = append(out, rows[grade])
	}
	return out
}

// BenchRow is one bench's load.
type BenchRow struct {
	BenchID string `json:"bench_id"`
	Name    string `json:"name"`
	// Steps lists the steps the bench is fitted for.
	Steps []model.Step `json:"steps"`
	// Holder is the ticket on the bench, empty when it is free.
	Holder string `json:"holder,omitempty"`
	// Busy reports whether the bench is busy right now.
	Busy bool `json:"busy"`
}

// Benches breaks the workshop down by bench, sorted by identifier.
func (s *Service) Benches() []BenchRow {
	benches := s.store.ListBenches()
	out := make([]BenchRow, 0, len(benches))
	for _, bench := range benches {
		holder := s.workflow.Holder(bench.ID)
		steps := make([]model.Step, len(bench.Steps))
		copy(steps, bench.Steps)
		out = append(out, BenchRow{
			BenchID: bench.ID,
			Name:    bench.Name,
			Steps:   steps,
			Holder:  holder,
			Busy:    holder != "",
		})
	}
	return out
}

// Queue exposes the open tickets in working order.
func (s *Service) Queue() []*model.Ticket {
	return s.workflow.Queue()
}

// Shelves exposes the store room shelf report.
func (s *Service) Shelves() []ledger.Shelf {
	return s.ledger.Shelves()
}

// PaperUse exposes the per paper ledger.
func (s *Service) PaperUse() []ledger.PaperUse {
	return s.ledger.ByPaper("")
}

// StepUse exposes the per step ledger.
func (s *Service) StepUse() []ledger.StepUse {
	return s.ledger.ByStep("")
}

// VaultRow is one store room's standing.
type VaultRow struct {
	VaultID string `json:"vault_id"`
	Name    string `json:"name"`
	// CelsiusLabel is the temperature the log prints.
	CelsiusLabel string `json:"celsius_label"`
	Humidity     int    `json:"humidity"`
	// InRange reports whether the store room is inside its range.
	InRange bool `json:"in_range"`
	// Volumes counts the volumes kept there.
	Volumes int `json:"volumes"`
}

// Vaults breaks the store rooms down, the ones out of range first.
func (s *Service) Vaults() []VaultRow {
	vaults := s.store.ListVaults()
	out := make([]VaultRow, 0, len(vaults))
	for _, vault := range vaults {
		out = append(out, VaultRow{
			VaultID:      vault.ID,
			Name:         vault.Name,
			CelsiusLabel: vault.CelsiusLabel(),
			Humidity:     vault.Humidity,
			InRange:      vault.InRange(),
			Volumes:      len(s.store.ListVolumes(store.VolumeFilter{VaultID: vault.ID})),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].InRange != out[j].InRange {
			return !out[i].InRange
		}
		return out[i].VaultID < out[j].VaultID
	})
	return out
}
