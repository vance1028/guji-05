// Package seed loads the demo data set so the HTTP API and the CLI are usable
// without an external database.
package seed

import (
	"guji/internal/errs"
	"guji/internal/model"
	"guji/internal/store"
)

// Facts the whole service reports.
const (
	// OpenTicketID is the ticket the data set leaves half walked.
	OpenTicketID = "TK-0001"
	// HeldTicketID is the ticket the data set leaves on hold.
	HeldTicketID = "TK-0002"
	// ClosedTicketID is the ticket the data set leaves finished.
	ClosedTicketID = "TK-0003"
	// SealedVolumeID is the volume that must not be worked on.
	SealedVolumeID = "V-0007"
)

// Vaults returns the store rooms of the workshop.
func Vaults() []model.Vault {
	return []model.Vault{
		{ID: "VA-A", Name: "甲库", Celsius: 185, Humidity: 52},
		{ID: "VA-B", Name: "乙库", Celsius: 195, Humidity: 58},
		{ID: "VA-C", Name: "丙库", Celsius: 235, Humidity: 67},
	}
}

// Papers returns the infill paper in the store room.
func Papers() []model.Paper {
	return []model.Paper{
		{Code: "P-MA-08", Name: "薄麻纸", Fibre: "麻", GramsPerSheet: 9, Thickness: 6, Sheets: 400},
		{Code: "P-MA-12", Name: "中麻纸", Fibre: "麻", GramsPerSheet: 12, Thickness: 8, Sheets: 260},
		{Code: "P-MA-16", Name: "厚麻纸", Fibre: "麻", GramsPerSheet: 16, Thickness: 11, Sheets: 120},
		{Code: "P-PI-10", Name: "薄皮纸", Fibre: "皮", GramsPerSheet: 10, Thickness: 7, Sheets: 300},
		{Code: "P-PI-14", Name: "中皮纸", Fibre: "皮", GramsPerSheet: 14, Thickness: 9, Sheets: 180},
		{Code: "P-ZH-11", Name: "薄竹纸", Fibre: "竹", GramsPerSheet: 11, Thickness: 7, Sheets: 220},
		{Code: "P-ZH-15", Name: "厚竹纸", Fibre: "竹", GramsPerSheet: 15, Thickness: 10, Sheets: 16},
	}
}

// Benches returns the work benches of the workshop.
func Benches() []model.Bench {
	return []model.Bench{
		{ID: "B-01", Name: "检视台", Steps: []model.Step{model.StepSurvey, model.StepClean}},
		{ID: "B-02", Name: "脱酸台", Steps: []model.Step{model.StepDeacid}},
		{ID: "B-03", Name: "补纸台", Steps: []model.Step{model.StepInfill}},
		{ID: "B-04", Name: "压平台", Steps: []model.Step{model.StepFlatten, model.StepBind}},
	}
}

// Volumes returns the volumes on the books.
func Volumes() []model.Volume {
	return []model.Volume{
		{ID: "V-0001", Title: "淳化阁帖残卷", Dynasty: "宋", Leaves: 48,
			Grade: model.GradeMedium, VaultID: "VA-A"},
		{ID: "V-0002", Title: "农桑辑要", Dynasty: "元", Leaves: 120,
			Grade: model.GradeLight, VaultID: "VA-A"},
		{ID: "V-0003", Title: "永乐大典零本", Dynasty: "明", Leaves: 36,
			Grade: model.GradeHeavy, VaultID: "VA-B"},
		{ID: "V-0004", Title: "天工开物", Dynasty: "明", Leaves: 200,
			Grade: model.GradeLight, VaultID: "VA-B"},
		{ID: "V-0005", Title: "四库全书抄本", Dynasty: "清", Leaves: 150,
			Grade: model.GradeMedium, VaultID: "VA-C"},
		{ID: "V-0006", Title: "县志稿本", Dynasty: "清", Leaves: 90,
			Grade: model.GradeLight, VaultID: "VA-C"},
		{ID: SealedVolumeID, Title: "敦煌写经残片", Dynasty: "唐", Leaves: 12,
			Grade: model.GradeHeavy, VaultID: "VA-A", Sealed: true},
	}
}

// ticketRow is one seeded ticket.
type ticketRow struct {
	id        string
	volumeID  string
	state     model.TicketState
	done      []model.Step
	paperCode string
	note      string
}

// ticketRows returns the tickets the desk already opened.
func ticketRows() []ticketRow {
	return []ticketRow{
		{
			id: OpenTicketID, volumeID: "V-0001", state: model.TicketOpen,
			done:      []model.Step{model.StepSurvey, model.StepClean},
			paperCode: "P-MA-12", note: "书口脆化，清理后待脱酸",
		},
		{
			id: HeldTicketID, volumeID: "V-0003", state: model.TicketOnHold,
			done:      []model.Step{model.StepSurvey},
			paperCode: "P-PI-14", note: "等待皮纸到货",
		},
		{
			id: ClosedTicketID, volumeID: "V-0002", state: model.TicketClosed,
			done: []model.Step{
				model.StepSurvey, model.StepClean, model.StepDeacid,
				model.StepInfill, model.StepFlatten, model.StepBind,
			},
			paperCode: "P-MA-08",
		},
	}
}

// drawRow is one seeded draw of paper.
type drawRow struct {
	ticketID  string
	step      model.Step
	paperCode string
	sheets    int
}

// drawRows returns the draws the finished ticket left behind.
func drawRows() []drawRow {
	return []drawRow{
		{ClosedTicketID, model.StepInfill, "P-MA-08", 12},
	}
}

// Load writes the demo data set into the store.
func Load(st *store.Store) error {
	for _, vault := range Vaults() {
		if err := st.PutVault(vault); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed vault %s", vault.ID)
		}
	}
	for _, paper := range Papers() {
		if err := st.PutPaper(paper); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed paper %s", paper.Code)
		}
	}
	for _, bench := range Benches() {
		if err := st.PutBench(bench); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed bench %s", bench.ID)
		}
	}
	for _, volume := range Volumes() {
		if err := st.PutVolume(volume); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed volume %s", volume.ID)
		}
	}
	for _, row := range ticketRows() {
		// Take the identifier off the store rather than trusting the row, so the
		// sequence moves along with the data set and a ticket opened later can
		// never be handed an identifier the demo data set already uses.
		if id := st.NextTicketID(); id != row.id {
			return errs.New(errs.CodeBadRequest,
				"seed ticket %s: the store handed out %s", row.id, id)
		}
		done := make([]model.Step, len(row.done))
		copy(done, row.done)
		if err := st.PutTicket(&model.Ticket{
			ID:        row.id,
			VolumeID:  row.volumeID,
			State:     row.state,
			Done:      done,
			PaperCode: row.paperCode,
			Note:      row.note,
		}); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed ticket %s", row.id)
		}
	}
	for _, row := range drawRows() {
		if err := st.TakeSheets(row.paperCode, row.sheets); err != nil {
			return errs.Wrap(errs.CodeBadRequest, err, "seed draw %s", row.ticketID)
		}
		st.AppendDraw(model.Draw{
			TicketID:  row.ticketID,
			Step:      row.step,
			PaperCode: row.paperCode,
			Sheets:    row.sheets,
		})
	}
	return nil
}
