// Package api exposes the guji use cases over HTTP.
package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"guji/internal/errs"
	"guji/internal/ledger"
	"guji/internal/model"
	"guji/internal/report"
	"guji/internal/store"
	"guji/internal/workflow"
)

// Deps are the services the HTTP layer talks to.
type Deps struct {
	Store    *store.Store
	Ledger   *ledger.Service
	Workflow *workflow.Service
	Report   *report.Service
	Logger   *log.Logger
}

// Server is the guji HTTP handler.
type Server struct {
	deps Deps
	mux  *http.ServeMux
}

// NewServer wires the routes.
func NewServer(deps Deps) *Server {
	s := &Server{deps: deps, mux: http.NewServeMux()}
	s.routes()
	return s
}

// ServeHTTP implements http.Handler and turns panics into 500 responses.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			if s.deps.Logger != nil {
				s.deps.Logger.Printf("panic serving %s %s: %v", r.Method, r.URL.Path, rec)
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"code":   string(errs.CodeBusy),
				"detail": "internal error",
			})
		}
	}()
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)

	s.mux.HandleFunc("GET /api/volumes", s.listVolumes)
	s.mux.HandleFunc("GET /api/volumes/{id}", s.volume)
	s.mux.HandleFunc("GET /api/volumes/{id}/papers", s.volumePapers)
	s.mux.HandleFunc("POST /api/volumes/{id}/tickets", s.openTicket)

	s.mux.HandleFunc("GET /api/papers", s.listPapers)
	s.mux.HandleFunc("GET /api/benches", s.listBenches)
	s.mux.HandleFunc("GET /api/vaults", s.listVaults)

	s.mux.HandleFunc("GET /api/tickets", s.listTickets)
	s.mux.HandleFunc("GET /api/tickets/{id}", s.ticket)
	s.mux.HandleFunc("GET /api/tickets/{id}/plan", s.ticketPlan)
	s.mux.HandleFunc("GET /api/tickets/{id}/draws", s.ticketDraws)
	s.mux.HandleFunc("POST /api/tickets/{id}/advance", s.advance)
	s.mux.HandleFunc("POST /api/tickets/{id}/run", s.runTicket)
	s.mux.HandleFunc("POST /api/tickets/{id}/hold", s.hold)
	s.mux.HandleFunc("POST /api/tickets/{id}/resume", s.resume)
	s.mux.HandleFunc("POST /api/tickets/advance", s.advanceBatch)

	s.mux.HandleFunc("GET /api/ledger/papers", s.ledgerPapers)
	s.mux.HandleFunc("GET /api/ledger/steps", s.ledgerSteps)
	s.mux.HandleFunc("GET /api/ledger/shelves", s.ledgerShelves)

	s.mux.HandleFunc("GET /api/report/overview", s.overview)
	s.mux.HandleFunc("GET /api/report/grades", s.grades)
	s.mux.HandleFunc("GET /api/report/benches", s.benches)
	s.mux.HandleFunc("GET /api/report/vaults", s.vaults)
	s.mux.HandleFunc("GET /api/report/queue", s.queue)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) listVolumes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	volumes := s.deps.Store.ListVolumes(store.VolumeFilter{
		Grade:   model.Grade(q.Get("grade")),
		VaultID: q.Get("vault_id"),
		Dynasty: q.Get("dynasty"),
	})
	items := make([]VolumeView, 0, len(volumes))
	for _, volume := range volumes {
		items = append(items, s.volumeView(volume))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) volume(w http.ResponseWriter, r *http.Request) {
	volume, err := s.deps.Store.Volume(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.volumeView(volume))
}

func (s *Server) volumePapers(w http.ResponseWriter, r *http.Request) {
	volume, err := s.deps.Store.Volume(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.matchView(volume))
}

func (s *Server) openTicket(w http.ResponseWriter, r *http.Request) {
	ticket, err := s.deps.Workflow.Open(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, ticketView(ticket))
}

func (s *Server) listPapers(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Store.ListPapers()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listBenches(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Store.ListBenches()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listVaults(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Store.ListVaults()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) listTickets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tickets := s.deps.Store.ListTickets(store.TicketFilter{
		VolumeID: q.Get("volume_id"),
		State:    model.TicketState(q.Get("state")),
	})
	items := make([]TicketView, 0, len(tickets))
	for _, ticket := range tickets {
		items = append(items, ticketView(ticket))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) ticket(w http.ResponseWriter, r *http.Request) {
	ticket, err := s.deps.Store.Ticket(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ticketView(ticket))
}

func (s *Server) ticketPlan(w http.ResponseWriter, r *http.Request) {
	sheet, err := s.deps.Workflow.Worksheet(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, planView(sheet))
}

func (s *Server) ticketDraws(w http.ResponseWriter, r *http.Request) {
	items := s.deps.Store.Draws(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) advance(w http.ResponseWriter, r *http.Request) {
	ticket, err := s.deps.Workflow.Advance(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ticketView(ticket))
}

func (s *Server) runTicket(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Steps int `json:"steps"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := s.deps.Workflow.Run(r.PathValue("id"), req.Steps)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusOK
	if result.Code != "" {
		status = http.StatusMultiStatus
	}
	writeJSON(w, status, result)
}

func (s *Server) hold(w http.ResponseWriter, r *http.Request) {
	ticket, err := s.deps.Workflow.Hold(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ticketView(ticket))
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request) {
	ticket, err := s.deps.Workflow.Resume(r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ticketView(ticket))
}

func (s *Server) advanceBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tickets []string `json:"tickets"`
	}
	if err := decode(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result := s.deps.Workflow.AdvanceBatch(req.Tickets)
	status := http.StatusOK
	if result.Refused > 0 {
		status = http.StatusMultiStatus
	}
	writeJSON(w, status, result)
}

func (s *Server) ledgerPapers(w http.ResponseWriter, r *http.Request) {
	items := s.deps.Ledger.ByPaper(r.URL.Query().Get("ticket_id"))
	totals := s.deps.Ledger.Sum(r.URL.Query().Get("ticket_id"))
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "count": len(items), "totals": totals,
	})
}

func (s *Server) ledgerSteps(w http.ResponseWriter, r *http.Request) {
	items := s.deps.Ledger.ByStep(r.URL.Query().Get("ticket_id"))
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) ledgerShelves(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Ledger.Shelves()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) overview(w http.ResponseWriter, _ *http.Request) {
	overview := s.deps.Report.Overview()
	writeJSON(w, http.StatusOK, map[string]any{
		"volumes":             overview.Volumes,
		"sealed_volumes":      overview.SealedVolumes,
		"tickets":             overview.Tickets,
		"open_tickets":        overview.OpenTickets,
		"closed_tickets":      overview.ClosedTickets,
		"held_tickets":        overview.HeldTickets,
		"steps_walked":        overview.StepsWalked,
		"benches":             overview.Benches,
		"busy_benches":        overview.BusyBenches,
		"papers":              overview.Papers,
		"sheets_left":         overview.SheetsLeft,
		"sheets_drawn":        overview.SheetsDrawn,
		"vaults":              overview.Vaults,
		"vaults_out_of_range": overview.VaultsOutOfRange,
		"progress":            overview.Progress(),
	})
}

func (s *Server) grades(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Report.Grades()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) benches(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Report.Benches()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) vaults(w http.ResponseWriter, _ *http.Request) {
	items := s.deps.Report.Vaults()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) queue(w http.ResponseWriter, _ *http.Request) {
	tickets := s.deps.Report.Queue()
	items := make([]TicketView, 0, len(tickets))
	for _, ticket := range tickets {
		items = append(items, ticketView(ticket))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func decode(r *http.Request, target any) error {
	if r.Body == nil {
		return errs.New(errs.CodeBadRequest, "decode body: empty body")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return errs.New(errs.CodeBadRequest, "decode body: %v", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, StatusFor(err), map[string]string{
		"code":   string(errs.CodeOf(err)),
		"detail": err.Error(),
	})
}

// StatusFor maps a failure onto an HTTP status code.
//
// A failure is usually wrapped on its way up out of the services, so the
// classification has to look through the whole chain with errors.Is. Comparing
// with == would only ever match a bare package level failure and would send
// everything that really happened to 500.
func StatusFor(err error) int {
	switch {
	case err == nil:
		return http.StatusOK

	case errors.Is(err, errs.VolumeNotFound),
		errors.Is(err, errs.TicketNotFound),
		errors.Is(err, errs.PaperNotFound),
		errors.Is(err, errs.BenchNotFound):
		return http.StatusNotFound

	case errors.Is(err, errs.TicketOpen),
		errors.Is(err, errs.BenchBusy):
		return http.StatusConflict

	case errors.Is(err, errs.VolumeSealed),
		errors.Is(err, errs.TicketClosed),
		errors.Is(err, errs.StepOutOfTurn),
		errors.Is(err, errs.StepUnknown),
		errors.Is(err, errs.PaperShort),
		errors.Is(err, errs.PaperMismatch),
		errors.Is(err, errs.VaultOutOfRange):
		return http.StatusUnprocessableEntity

	case errors.Is(err, errs.BadRequest):
		return http.StatusBadRequest
	case errors.Is(err, errs.Busy):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
