// Package store is the in-memory persistence layer of guji.
//
// Reads hand out copies so callers cannot mutate stored records by accident;
// writes take the store lock for the whole operation.
package store

import (
	"sort"
	"sync"

	"guji/internal/errs"
	"guji/internal/model"
)

// Store keeps every guji record in memory.
type Store struct {
	mu      sync.RWMutex
	volumes map[string]model.Volume
	papers  map[string]model.Paper
	tickets map[string]*model.Ticket
	benches map[string]model.Bench
	vaults  map[string]model.Vault
	draws   []model.Draw

	ticketSeq int
}

// New returns an empty store.
func New() *Store {
	return &Store{
		volumes: map[string]model.Volume{},
		papers:  map[string]model.Paper{},
		tickets: map[string]*model.Ticket{},
		benches: map[string]model.Bench{},
		vaults:  map[string]model.Vault{},
		draws:   []model.Draw{},
	}
}

// NextTicketID hands out the next ticket number.
func (s *Store) NextTicketID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ticketSeq++
	return sequence("TK", s.ticketSeq)
}

func sequence(prefix string, n int) string {
	digits := []byte("0000")
	for i := len(digits) - 1; i >= 0 && n > 0; i-- {
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return prefix + "-" + string(digits)
}

// PutVolume stores a volume.
func (s *Store) PutVolume(volume model.Volume) error {
	if volume.ID == "" {
		return errs.New(errs.CodeBadRequest, "put volume: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volumes[volume.ID] = volume
	return nil
}

// Volume returns one volume.
func (s *Store) Volume(id string) (model.Volume, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	volume, ok := s.volumes[id]
	if !ok {
		return model.Volume{}, errs.New(errs.CodeVolumeNotFound, "volume %s", id)
	}
	return volume, nil
}

// VolumeFilter narrows a volume listing.
type VolumeFilter struct {
	Grade   model.Grade
	VaultID string
	Dynasty string
}

func (f VolumeFilter) matches(volume model.Volume) bool {
	if f.Grade != "" && volume.Grade != f.Grade {
		return false
	}
	if f.VaultID != "" && volume.VaultID != f.VaultID {
		return false
	}
	if f.Dynasty != "" && volume.Dynasty != f.Dynasty {
		return false
	}
	return true
}

// ListVolumes returns matching volumes sorted by identifier.
func (s *Store) ListVolumes(filter VolumeFilter) []model.Volume {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Volume, 0, len(s.volumes))
	for _, volume := range s.volumes {
		if filter.matches(volume) {
			out = append(out, volume)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutPaper stores one kind of paper.
func (s *Store) PutPaper(paper model.Paper) error {
	if paper.Code == "" {
		return errs.New(errs.CodeBadRequest, "put paper: code is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.papers[paper.Code] = paper
	return nil
}

// Paper returns one kind of paper.
func (s *Store) Paper(code string) (model.Paper, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	paper, ok := s.papers[code]
	if !ok {
		return model.Paper{}, errs.New(errs.CodePaperNotFound, "paper %s", code)
	}
	return paper, nil
}

// ListPapers returns every kind of paper sorted by code.
func (s *Store) ListPapers() []model.Paper {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Paper, 0, len(s.papers))
	for _, paper := range s.papers {
		out = append(out, paper)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// TakeSheets takes sheets of one paper off the shelf.
func (s *Store) TakeSheets(code string, sheets int) error {
	if sheets <= 0 {
		return errs.New(errs.CodeBadRequest, "take sheets: sheets must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	paper, ok := s.papers[code]
	if !ok {
		return errs.New(errs.CodePaperNotFound, "paper %s", code)
	}
	if paper.Sheets < sheets {
		return errs.New(errs.CodePaperShort,
			"paper %s has %d sheet(s) but %d were asked for", code, paper.Sheets, sheets)
	}
	paper.Sheets -= sheets
	s.papers[code] = paper
	return nil
}

// PutTicket stores a ticket.
func (s *Store) PutTicket(ticket *model.Ticket) error {
	if ticket == nil || ticket.ID == "" {
		return errs.New(errs.CodeBadRequest, "put ticket: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tickets[ticket.ID] = ticket.Clone()
	return nil
}

// Ticket returns a copy of one ticket.
func (s *Store) Ticket(id string) (*model.Ticket, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ticket, ok := s.tickets[id]
	if !ok {
		return nil, errs.New(errs.CodeTicketNotFound, "ticket %s", id)
	}
	return ticket.Clone(), nil
}

// TicketFilter narrows a ticket listing.
type TicketFilter struct {
	VolumeID string
	State    model.TicketState
}

func (f TicketFilter) matches(ticket *model.Ticket) bool {
	if f.VolumeID != "" && ticket.VolumeID != f.VolumeID {
		return false
	}
	if f.State != "" && ticket.State != f.State {
		return false
	}
	return true
}

// ListTickets returns matching tickets sorted by identifier.
func (s *Store) ListTickets(filter TicketFilter) []*model.Ticket {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*model.Ticket, 0, len(s.tickets))
	for _, ticket := range s.tickets {
		if filter.matches(ticket) {
			out = append(out, ticket.Clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutBench stores a work bench.
func (s *Store) PutBench(bench model.Bench) error {
	if bench.ID == "" {
		return errs.New(errs.CodeBadRequest, "put bench: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.benches[bench.ID] = bench.Clone()
	return nil
}

// Bench returns one work bench.
func (s *Store) Bench(id string) (model.Bench, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	bench, ok := s.benches[id]
	if !ok {
		return model.Bench{}, errs.New(errs.CodeBenchNotFound, "bench %s", id)
	}
	return bench.Clone(), nil
}

// ListBenches returns every work bench sorted by identifier.
func (s *Store) ListBenches() []model.Bench {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Bench, 0, len(s.benches))
	for _, bench := range s.benches {
		out = append(out, bench.Clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutVault stores a store room.
func (s *Store) PutVault(vault model.Vault) error {
	if vault.ID == "" {
		return errs.New(errs.CodeBadRequest, "put vault: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vaults[vault.ID] = vault
	return nil
}

// Vault returns one store room.
func (s *Store) Vault(id string) (model.Vault, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	vault, ok := s.vaults[id]
	if !ok {
		return model.Vault{}, errs.New(errs.CodeBadRequest, "vault %s", id)
	}
	return vault, nil
}

// ListVaults returns every store room sorted by identifier.
func (s *Store) ListVaults() []model.Vault {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Vault, 0, len(s.vaults))
	for _, vault := range s.vaults {
		out = append(out, vault)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AppendDraw writes down one draw of paper.
func (s *Store) AppendDraw(draw model.Draw) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.draws = append(s.draws, draw)
}

// Draws returns the draws of one ticket, or of every ticket when ticketID is
// empty, in the order they were written.
func (s *Store) Draws(ticketID string) []model.Draw {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Draw, 0, len(s.draws))
	for _, draw := range s.draws {
		if ticketID != "" && draw.TicketID != ticketID {
			continue
		}
		out = append(out, draw)
	}
	return out
}
