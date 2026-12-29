package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/scurve-accomplishment-billing-statement/internal/scurve"
)

const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin and there is no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("PUT /api/project", s.handlePutProject)
	s.mux.HandleFunc("PUT /api/item", s.handlePutItem)
	s.mux.HandleFunc("DELETE /api/item", s.handleDeleteItem)
	s.mux.HandleFunc("PUT /api/planned", s.handlePutPlanned)
	s.mux.HandleFunc("POST /api/billing", s.handlePostBilling)
	s.mux.HandleFunc("GET /api/swa.csv", s.handleExportSWA)
	s.mux.HandleFunc("GET /api/cover.csv", s.handleExportCover)
}

// ---------- state ----------

type itemView struct {
	scurve.BOQItem
	Amount      scurve.Centavos `json:"amount"`
	WeightBips  int             `json:"weightBips"`
	BilledCount int             `json:"billedCount"`
}

type projectView struct {
	scurve.Project
	GoverningLaw      scurve.GoverningLaw `json:"governingLaw"`
	GoverningLawKnown bool                `json:"governingLawKnown"`
}

type stateResponse struct {
	Today       scurve.Date           `json:"today"`
	DataFile    string                `json:"dataFile"`
	Project     projectView           `json:"project"`
	Items       []itemView            `json:"items"`
	ContractAmt scurve.Centavos       `json:"contractAmount"`
	Schedule    []scurve.BillingView  `json:"schedule"`
	Planned     []scurve.PlannedPoint `json:"planned"`
	Sources     []scurve.RuleSource   `json:"sources"`
	Defaults    defaults              `json:"defaults"`
}

type defaults struct {
	RetentionPct        string `json:"retentionPct"`
	RetentionReleasePct string `json:"retentionReleasePct"`
	AdvanceCeilingPct   string `json:"advanceCeilingPct"`
	RA12009Start        string `json:"ra12009Start"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:    scurve.Today(),
		DataFile: s.store.Path(),
		Items:    []itemView{},
		Schedule: []scurve.BillingView{},
		Planned:  []scurve.PlannedPoint{},
		Sources:  scurve.Sources(),
		Defaults: defaults{
			RetentionPct:        scurve.FormatPercent(scurve.RetentionBips),
			RetentionReleasePct: scurve.FormatPercent(scurve.RetentionReleaseAtBips),
			AdvanceCeilingPct:   scurve.FormatPercent(scurve.AdvancePaymentCeilingBips),
			RA12009Start:        scurve.RA12009StartISO,
		},
	}
	s.store.Read(func(reg *scurve.Register) {
		law, known := reg.GoverningLaw()
		out.Project = projectView{Project: reg.Project, GoverningLaw: law, GoverningLawKnown: known}
		contract := scurve.ContractAmount(reg.Items)
		out.ContractAmt = contract
		for _, it := range reg.Items {
			out.Items = append(out.Items, itemView{
				BOQItem:     it,
				Amount:      it.Amount(),
				WeightBips:  scurve.WeightBips(it.Amount(), contract),
				BilledCount: reg.BillingsUsing(it.ID),
			})
		}
		out.Schedule = reg.ComputeSchedule()
		out.Planned = reg.SortedPlannedCurve()
	})
	writeJSON(w, http.StatusOK, out)
}

// ---------- project ----------

type projectRequest struct {
	Name                string `json:"name"`
	ContractID          string `json:"contractId"`
	Contractor          string `json:"contractor"`
	Agency              string `json:"agency"`
	Government          bool   `json:"government"`
	AdvertisedDate      string `json:"advertisedDate"`
	Currency            string `json:"currency"`
	RetentionPct        string `json:"retentionPct"`
	RetentionReleasePct string `json:"retentionReleasePct"`
	AdvanceAmount       string `json:"advanceAmount"`
	WarrantyPct         string `json:"warrantyPct"`
	Confirmed           bool   `json:"confirmed"`
}

func (s *Server) handlePutProject(w http.ResponseWriter, r *http.Request) {
	var in projectRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	advertised, err := scurve.ParseDate(in.AdvertisedDate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	retention, err := percentOrDefault(in.RetentionPct, scurve.RetentionBips)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("retention: %w", err))
		return
	}
	release, err := percentOrDefault(in.RetentionReleasePct, scurve.RetentionReleaseAtBips)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("retention release point: %w", err))
		return
	}
	advance, err := moneyOrZero(in.AdvanceAmount)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("advance payment: %w", err))
		return
	}
	warranty, err := percentOrDefault(in.WarrantyPct, 0)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("warranty security: %w", err))
		return
	}

	if err := s.store.Write(func(reg *scurve.Register) error {
		p := reg.Project // keep the planned curve, which this form does not touch
		p.Name = strings.TrimSpace(in.Name)
		p.ContractID = strings.TrimSpace(in.ContractID)
		p.Contractor = strings.TrimSpace(in.Contractor)
		p.Agency = strings.TrimSpace(in.Agency)
		p.Government = in.Government
		p.AdvertisedDate = advertised
		p.Currency = strings.TrimSpace(in.Currency)
		p.RetentionBips = retention
		p.RetentionReleaseAtBips = release
		p.AdvanceAmount = advance
		p.WarrantyBips = warranty
		p.Confirmed = in.Confirmed
		return reg.SaveProject(p)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- bill of quantities ----------

type itemRequest struct {
	ID          int    `json:"id"`
	ItemNo      string `json:"itemNo"`
	Description string `json:"description"`
	Unit        string `json:"unit"`
	ContractQty string `json:"contractQty"`
	UnitPrice   string `json:"unitPrice"`
}

type putItemResponse struct {
	Item      scurve.BOQItem `json:"item"`
	LookAlike []string       `json:"lookAlike"`
}

func (s *Server) handlePutItem(w http.ResponseWriter, r *http.Request) {
	var in itemRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	qty, err := scurve.ParseQty(in.ContractQty)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("contract quantity: %w", err))
		return
	}
	price, err := scurve.ParseMoney(in.UnitPrice)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("unit price: %w", err))
		return
	}
	var out putItemResponse
	if err := s.store.Write(func(reg *scurve.Register) error {
		out.LookAlike = reg.LookAlikes(in.ItemNo, in.ID)
		saved, err := reg.PutItem(scurve.BOQItem{
			ID: in.ID, ItemNo: in.ItemNo, Description: in.Description,
			Unit: in.Unit, ContractQty: qty, UnitPrice: price,
		})
		if err != nil {
			return err
		}
		out.Item = saved
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which item? a numeric id is needed"))
		return
	}
	if err := s.store.Write(func(reg *scurve.Register) error { return reg.RemoveItem(id) }); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"removed": id})
}

// ---------- planned S-curve ----------

type plannedRequest struct {
	Points []struct {
		PeriodNo   int    `json:"periodNo"`
		Label      string `json:"label"`
		PlannedPct string `json:"plannedPct"`
	} `json:"points"`
}

func (s *Server) handlePutPlanned(w http.ResponseWriter, r *http.Request) {
	var in plannedRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	points := make([]scurve.PlannedPoint, 0, len(in.Points))
	for _, p := range in.Points {
		bips, err := scurve.ParsePercentBips(p.PlannedPct)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("period %d planned %%: %w", p.PeriodNo, err))
			return
		}
		points = append(points, scurve.PlannedPoint{PeriodNo: p.PeriodNo, Label: strings.TrimSpace(p.Label), PlannedBips: bips})
	}
	if err := s.store.Write(func(reg *scurve.Register) error {
		p := reg.Project
		p.PlannedCurve = points
		return reg.SaveProject(p)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- billings ----------

type billingRequest struct {
	PeriodNo                  int               `json:"periodNo"`
	PeriodEnding              string            `json:"periodEnding"`
	Cumulative                map[string]string `json:"cumulative"` // item id -> quantity, both as strings
	ContinueRetentionBeyond50 bool              `json:"continueRetentionBeyond50"`
	OtherDeductions           string            `json:"otherDeductions"`
	OtherDeductionsNote       string            `json:"otherDeductionsNote"`
	Note                      string            `json:"note"`
	Supersedes                int               `json:"supersedes"`
}

func (s *Server) handlePostBilling(w http.ResponseWriter, r *http.Request) {
	var in billingRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ending, err := scurve.ParseDate(in.PeriodEnding)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("period ending: %w", err))
		return
	}
	other, err := moneyOrZero(in.OtherDeductions)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("other deductions: %w", err))
		return
	}
	cum := map[int]scurve.Milliunits{}
	for idStr, qtyStr := range in.Cumulative {
		id, err := strconv.Atoi(idStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("a cumulative quantity has a bad item id %q", idStr))
			return
		}
		q, err := scurve.ParseQty(qtyStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("cumulative quantity for item id %d: %w", id, err))
			return
		}
		cum[id] = q
	}
	var saved scurve.Billing
	if err := s.store.Write(func(reg *scurve.Register) error {
		b, err := reg.AppendBilling(scurve.BillingInput{
			PeriodNo:                  in.PeriodNo,
			RecordedOn:                scurve.Today(), // taken at the moment of entry, never from the page
			PeriodEnding:              ending,
			Cumulative:                cum,
			ContinueRetentionBeyond50: in.ContinueRetentionBeyond50,
			OtherDeductions:           other,
			OtherDeductionsNote:       strings.TrimSpace(in.OtherDeductionsNote),
			Note:                      strings.TrimSpace(in.Note),
			Supersedes:                in.Supersedes,
		})
		if err != nil {
			return err
		}
		saved = b
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// ---------- exports ----------

func (s *Server) handleExportSWA(w http.ResponseWriter, r *http.Request) {
	s.exportBilling(w, r, "swa", func(out io.Writer, p scurve.Project, v scurve.BillingView) error {
		return scurve.WriteSWACSV(out, p, v)
	})
}

func (s *Server) handleExportCover(w http.ResponseWriter, r *http.Request) {
	s.exportBilling(w, r, "cover", func(out io.Writer, p scurve.Project, v scurve.BillingView) error {
		return scurve.WriteCoverCSV(out, p, v)
	})
}

func (s *Server) exportBilling(w http.ResponseWriter, r *http.Request, kind string, write func(io.Writer, scurve.Project, scurve.BillingView) error) {
	seq, err := strconv.Atoi(r.URL.Query().Get("seq"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which billing? a numeric seq is needed"))
		return
	}
	var project scurve.Project
	var view scurve.BillingView
	var found bool
	s.store.Read(func(reg *scurve.Register) {
		project = reg.Project
		for _, v := range reg.ComputeSchedule() {
			if v.Seq == seq {
				view, found = v, true
				return
			}
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no current billing #%d — it may have been superseded by a correction", seq))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="billing-%d-%s.csv"`, view.PeriodNo, kind))
	_ = write(w, project, view)
}

// ---------- plumbing ----------

func percentOrDefault(raw string, def int) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return def, nil
	}
	return scurve.ParsePercentBips(raw)
}

func moneyOrZero(raw string) (scurve.Centavos, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	return scurve.ParseMoney(raw)
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
