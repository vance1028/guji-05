// Command guji runs the working ledger of a book restoration workshop.
//
// A volume comes in, the desk opens a ticket for it, the ticket walks a fixed run
// of six steps, each step draws infill paper and occupies a bench, and the volume
// goes back into the vault when the ticket is closed.
//
// It ships an HTTP API and a set of subcommands on top of an in-memory store that
// is preloaded with a demo data set.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"guji/internal/api"
	"guji/internal/errs"
	"guji/internal/ledger"
	"guji/internal/model"
	"guji/internal/report"
	"guji/internal/seed"
	"guji/internal/store"
	"guji/internal/workflow"
)

// version is the build identity reported by the version subcommand.
const version = "guji 0.2.0"

const usage = `guji - 古籍修复工作台

usage: guji <command> [flags]

commands:
  serve       run the HTTP API
  overview    print the state of the workshop
  volumes     print the volumes on the books
  papers      print the infill paper in the store room
  benches     print the work benches and their load
  vaults      print the store rooms
  tickets     print the restoration tickets
  plan        print the worksheet of one ticket
  queue       print the open tickets in working order
  ledger      print the paper draw ledger
  version     print the build identity
`

// app bundles everything a subcommand needs.
type app struct {
	store    *store.Store
	ledger   *ledger.Service
	workflow *workflow.Service
	report   *report.Service
	out      io.Writer
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "guji:", err)
		os.Exit(exitCode(err))
	}
}

// exitCode maps a failure onto a process exit code.
func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errs.Busy):
		return 4
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return 3
	case errors.Is(err, errs.BadRequest):
		return 2
	default:
		return 1
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return nil
	}

	command, rest := args[0], args[1:]
	switch command {
	case "version":
		fmt.Fprintln(out, version)
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return nil
	}

	application, err := newApp(out)
	if err != nil {
		return err
	}

	switch command {
	case "serve":
		return application.serve(rest)
	case "overview":
		return application.overviewCmd(rest)
	case "volumes":
		return application.volumesCmd(rest)
	case "papers":
		return application.papersCmd(rest)
	case "benches":
		return application.benchesCmd(rest)
	case "vaults":
		return application.vaultsCmd(rest)
	case "tickets":
		return application.ticketsCmd(rest)
	case "plan":
		return application.planCmd(rest)
	case "queue":
		return application.queueCmd(rest)
	case "ledger":
		return application.ledgerCmd(rest)
	default:
		fmt.Fprint(out, usage)
		return errs.New(errs.CodeBadRequest, "unknown command %q", command)
	}
}

// newApp builds the service graph and loads the demo data set.
func newApp(out io.Writer) (*app, error) {
	st := store.New()
	if err := seed.Load(st); err != nil {
		return nil, err
	}
	led := ledger.New(st)
	flow := workflow.New(st)
	return &app{
		store:    st,
		ledger:   led,
		workflow: flow,
		report:   report.New(st, led, flow),
		out:      out,
	}, nil
}

func (a *app) serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(a.out)
	addr := fs.String("addr", "127.0.0.1:8760", "listen address")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "serve: %v", err)
	}

	logger := log.New(os.Stderr, "guji ", log.LstdFlags)
	handler := api.NewServer(api.Deps{
		Store:    a.store,
		Ledger:   a.ledger,
		Workflow: a.workflow,
		Report:   a.report,
		Logger:   logger,
	})
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Printf("listening on %s", *addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func (a *app) overviewCmd(args []string) error {
	fs := flag.NewFlagSet("overview", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "overview: %v", err)
	}
	overview := a.report.Overview()
	fmt.Fprintf(a.out, "册数 %d（封存 %d），工单 %d（在修 %d，挂起 %d，完成 %d），已走工序 %d 道，进度 %d%%\n",
		overview.Volumes, overview.SealedVolumes, overview.Tickets,
		overview.OpenTickets, overview.HeldTickets, overview.ClosedTickets,
		overview.StepsWalked, overview.Progress())
	fmt.Fprintf(a.out, "工位 %d 个（占用 %d），补纸 %d 种（在库 %d 张，已领 %d 张）\n",
		overview.Benches, overview.BusyBenches,
		overview.Papers, overview.SheetsLeft, overview.SheetsDrawn)
	fmt.Fprintf(a.out, "库房 %d 个（超出温湿度范围 %d）\n",
		overview.Vaults, overview.VaultsOutOfRange)
	return nil
}

func (a *app) volumesCmd(args []string) error {
	fs := flag.NewFlagSet("volumes", flag.ContinueOnError)
	fs.SetOutput(a.out)
	grade := fs.String("grade", "", "narrow to one damage grade: light, medium, heavy")
	vaultID := fs.String("vault", "", "narrow to one store room")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "volumes: %v", err)
	}
	volumes := a.store.ListVolumes(store.VolumeFilter{
		Grade:   model.Grade(*grade),
		VaultID: *vaultID,
	})
	for _, volume := range volumes {
		sealed := "可修"
		if volume.Sealed {
			sealed = "封存"
		}
		fmt.Fprintf(a.out, "%s\t%-4s\t%-4s\t%-4d 叶\t%s\t%s\t%s\n",
			volume.ID, volume.Dynasty, model.GradeLabel(volume.Grade),
			volume.Leaves, volume.VaultID, sealed, volume.Title)
	}
	fmt.Fprintf(a.out, "共 %d 册\n", len(volumes))
	return nil
}

func (a *app) papersCmd(args []string) error {
	fs := flag.NewFlagSet("papers", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "papers: %v", err)
	}
	for _, shelf := range a.report.Shelves() {
		low := ""
		if shelf.Low {
			low = "\t告急"
		}
		fmt.Fprintf(a.out, "%s\t%-6s\t在库 %-4d 张\t已领 %-4d 张%s\n",
			shelf.PaperCode, shelf.Name, shelf.Sheets, shelf.Drawn, low)
	}
	return nil
}

func (a *app) benchesCmd(args []string) error {
	fs := flag.NewFlagSet("benches", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "benches: %v", err)
	}
	for _, row := range a.report.Benches() {
		state := "空闲"
		if row.Busy {
			state = "占用 " + row.Holder
		}
		labels := make([]string, 0, len(row.Steps))
		for _, step := range row.Steps {
			labels = append(labels, model.StepLabel(step))
		}
		fmt.Fprintf(a.out, "%s\t%-6s\t%-12s\t%s\n",
			row.BenchID, row.Name, strings.Join(labels, "/"), state)
	}
	return nil
}

func (a *app) vaultsCmd(args []string) error {
	fs := flag.NewFlagSet("vaults", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "vaults: %v", err)
	}
	for _, row := range a.report.Vaults() {
		state := "达标"
		if !row.InRange {
			state = "超范围"
		}
		fmt.Fprintf(a.out, "%s\t%-4s\t%-8s\t湿度 %d%%\t%s\t藏 %d 册\n",
			row.VaultID, row.Name, row.CelsiusLabel, row.Humidity, state, row.Volumes)
	}
	return nil
}

func (a *app) ticketsCmd(args []string) error {
	fs := flag.NewFlagSet("tickets", flag.ContinueOnError)
	fs.SetOutput(a.out)
	state := fs.String("state", "", "narrow to one state: open, closed, on_hold")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "tickets: %v", err)
	}
	tickets := a.store.ListTickets(store.TicketFilter{State: model.TicketState(*state)})
	for _, ticket := range tickets {
		next := "已完成"
		if step, ok := ticket.NextDue(); ok {
			next = model.StepLabel(step)
		}
		note := ticket.Note
		if note == "" {
			note = "-"
		}
		fmt.Fprintf(a.out, "%s\t%s\t%-8s\t进度 %-3d%%\t下一道 %-4s\t%s\t%s\n",
			ticket.ID, ticket.VolumeID, ticket.State, ticket.Progress(),
			next, ticket.PaperCode, note)
	}
	fmt.Fprintf(a.out, "共 %d 张工单\n", len(tickets))
	return nil
}

func (a *app) planCmd(args []string) error {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(a.out)
	ticketID := fs.String("ticket", seed.OpenTicketID, "ticket to print the worksheet of")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "plan: %v", err)
	}
	sheet, err := a.workflow.Worksheet(*ticketID)
	if err != nil {
		return err
	}
	fmt.Fprint(a.out, sheet.Text())
	return nil
}

func (a *app) queueCmd(args []string) error {
	fs := flag.NewFlagSet("queue", flag.ContinueOnError)
	fs.SetOutput(a.out)
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "queue: %v", err)
	}
	tickets := a.report.Queue()
	for _, ticket := range tickets {
		next := "已完成"
		if step, ok := ticket.NextDue(); ok {
			next = model.StepLabel(step)
		}
		fmt.Fprintf(a.out, "%s\t%s\t已走 %d 道\t下一道 %s\n",
			ticket.ID, ticket.VolumeID, len(ticket.Done), next)
	}
	fmt.Fprintf(a.out, "共 %d 张在修工单\n", len(tickets))
	return nil
}

func (a *app) ledgerCmd(args []string) error {
	fs := flag.NewFlagSet("ledger", flag.ContinueOnError)
	fs.SetOutput(a.out)
	ticketID := fs.String("ticket", "", "narrow to one ticket")
	if err := fs.Parse(args); err != nil {
		return errs.New(errs.CodeBadRequest, "ledger: %v", err)
	}
	for _, row := range a.ledger.ByPaper(*ticketID) {
		fmt.Fprintf(a.out, "%s\t%-6s\t领用 %-3d 次\t%-4d 张\t%-5d 克\t工单 %d 张\n",
			row.PaperCode, row.Name, row.Draws, row.Sheets, row.Grams, row.Tickets)
	}
	for _, row := range a.ledger.ByStep(*ticketID) {
		fmt.Fprintf(a.out, "  %-4s\t领用 %-3d 次\t%d 张\n", row.StepLabel, row.Draws, row.Sheets)
	}
	totals := a.ledger.Sum(*ticketID)
	fmt.Fprintf(a.out, "合计：领用 %d 次，%d 张，%d 克，涉及 %d 种纸、%d 张工单\n",
		totals.Draws, totals.Sheets, totals.Grams, totals.Papers, totals.Tickets)
	return nil
}
