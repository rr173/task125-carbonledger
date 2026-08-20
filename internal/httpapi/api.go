// Package httpapi wires the facility/source/activity/allowance/compliance/
// trade/offset/eflib/scheme/verify/audit/plan/report services to HTTP/JSON
// endpoints. Handlers are plain functions over the services so the same mux
// is shared by the real server, the smoke test and the handler tests.
// Routes use Go 1.22 ServeMux patterns.
package httpapi

import (
	"net/http"
	"strconv"

	"task125-carbonledger/internal/audit"
	"task125-carbonledger/internal/compliance"
	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/eflib"
	"task125-carbonledger/internal/facility"
	"task125-carbonledger/internal/offset"
	"task125-carbonledger/internal/plan"
	"task125-carbonledger/internal/report"
	"task125-carbonledger/internal/scheme"
	"task125-carbonledger/internal/store"
	"task125-carbonledger/internal/trade"
	"task125-carbonledger/internal/verify"
)

// Version is reported by /healthz and /version.
const Version = "task125-carbonledger/v1"

// Services bundles the services the mux wires up.
type Services struct {
	Store      *store.Store
	Facilities *facility.Service
	Compliance *compliance.Service
	Trades     *trade.Service
	Offsets    *offset.Service
	EFs        *eflib.Service
	Schemes    *scheme.Service
	Verifiers  *verify.Service
	Audit      *audit.Service
	Planning   *plan.Service
	Reports    *report.Service
	Allowance  AllowanceOps // bank/borrow operations (real allowance.Service)
}

// NewMux builds the HTTP handler tree over the given services. webFS serves
// the embedded frontend (nil disables static routes).
func NewMux(svc Services, webFS http.FileSystem) http.Handler {
	mux := http.NewServeMux()

	// --- health / version ---
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("GET /version", handleVersion)

	// --- facilities ---
	mux.HandleFunc("POST /api/facilities", handleCreateFacility(svc.Schemes, svc.Facilities))
	mux.HandleFunc("GET /api/facilities", handleListFacilities(svc.Facilities))
	mux.HandleFunc("GET /api/facilities/{id}", handleGetFacility(svc.Facilities))
	mux.HandleFunc("PATCH /api/facilities/{id}", handleUpdateFacility(svc.Facilities))
	mux.HandleFunc("POST /api/facilities/{id}/sources", handleAddSource(svc.Facilities))
	mux.HandleFunc("GET /api/facilities/{id}/sources", handleListSources(svc.Facilities))
	mux.HandleFunc("GET /api/facilities/{id}/emissions", handleFacilityEmissions(svc.Reports))
	mux.HandleFunc("GET /api/facilities/{id}/allowances", handleListAllowances(svc.Facilities))
	mux.HandleFunc("GET /api/facilities/{id}/ledger", handleFacilityLedger(svc.Facilities, svc.Store))

	// --- sources ---
	mux.HandleFunc("POST /api/sources/{id}/activities", handleRecordActivity(svc.Facilities))
	mux.HandleFunc("GET /api/sources/{id}/activities", handleListActivities(svc.Facilities))

	// --- compliance years ---
	mux.HandleFunc("POST /api/years/{year}/assess", handleAssess(svc.Compliance))
	mux.HandleFunc("POST /api/years/{year}/reconcile", handleReconcile(svc.Compliance))
	mux.HandleFunc("POST /api/years/{year}/close", handleCloseYear(svc.Compliance))
	mux.HandleFunc("POST /api/years/{year}/reopen", handleReopenYear(svc.Compliance))
	mux.HandleFunc("GET /api/years", handleListYears(svc.Compliance))
	mux.HandleFunc("GET /api/years/{year}/summary", handleYearSummary(svc.Compliance))

	// --- allowances / bank / borrow ---
	mux.HandleFunc("POST /api/facilities/{id}/bank", handleBank(svc.Allowance, svc.Store))
	mux.HandleFunc("POST /api/facilities/{id}/borrow", handleBorrow(svc.Allowance, svc.Store))
	mux.HandleFunc("POST /api/facilities/{id}/offset-retire", handleOffsetRetire(svc.Offsets))

	// --- trades ---
	mux.HandleFunc("POST /api/trades", handleCreateTrade(svc.Trades))
	mux.HandleFunc("GET /api/trades", handleListTrades(svc.Trades))
	mux.HandleFunc("POST /api/trades/{id}/settle", handleSettleTrade(svc.Trades))

	// --- offset registry ---
	mux.HandleFunc("POST /api/offset-projects", handleCreateOffsetProject(svc.Offsets))
	mux.HandleFunc("GET /api/offset-projects", handleListOffsetProjects(svc.Offsets))
	mux.HandleFunc("GET /api/offset-projects/{id}", handleGetOffsetProject(svc.Offsets))
	mux.HandleFunc("PATCH /api/offset-projects/{id}/status", handleSetOffsetProjectStatus(svc.Offsets))
	mux.HandleFunc("POST /api/offset-projects/{id}/credits", handleIssueOffsetCredits(svc.Offsets))
	mux.HandleFunc("GET /api/offset-projects/{id}/credits", handleListOffsetCredits(svc.Offsets))
	mux.HandleFunc("GET /api/facilities/{id}/offset-retirements", handleListOffsetRetirements(svc.Offsets))

	// --- emission factor library ---
	mux.HandleFunc("POST /api/efs", handleCreateEF(svc.EFs))
	mux.HandleFunc("GET /api/efs", handleListEFs(svc.EFs))
	mux.HandleFunc("GET /api/efs/{name}/{version}", handleGetEF(svc.EFs))
	mux.HandleFunc("POST /api/efs/{name}/revise", handleReviseEF(svc.EFs))

	// --- scheme ---
	mux.HandleFunc("GET /api/schemes", handleListSchemes(svc.Schemes))

	// --- verifiers & verification ---
	mux.HandleFunc("POST /api/verifiers", handleCreateVerifier(svc.Verifiers))
	mux.HandleFunc("GET /api/verifiers", handleListVerifiers(svc.Verifiers))
	mux.HandleFunc("POST /api/verifications", handleVerificationStatement(svc.Verifiers))
	mux.HandleFunc("POST /api/verifications/withdraw", handleWithdrawVerification(svc.Verifiers))
	mux.HandleFunc("GET /api/facilities/{id}/verification", handleGetVerification(svc.Verifiers))

	// --- audit ---
	mux.HandleFunc("GET /api/facilities/{id}/audit", handleListAudit(svc.Audit))

	// --- planning & net-zero ---
	mux.HandleFunc("POST /api/facilities/{id}/forecast", handleForecast(svc.Planning))
	mux.HandleFunc("POST /api/facilities/{id}/netzero-target", handleSetNetZeroTarget(svc.Planning))
	mux.HandleFunc("GET /api/facilities/{id}/netzero-target", handleGetNetZeroTarget(svc.Planning))
	mux.HandleFunc("GET /api/facilities/{id}/trajectory", handleTrajectoryGoal(svc.Planning))

	// --- reports ---
	mux.HandleFunc("GET /api/reports/compliance", handleComplianceReport(svc.Compliance))
	mux.HandleFunc("GET /api/reports/emissions-trend", handleEmissionsTrend(svc.Compliance))
	mux.HandleFunc("GET /api/reports/allowance-ledger", handleAllowanceLedgerReport(svc.Reports))

	// --- admin (reload) ---
	mux.HandleFunc("POST /api/admin/reload", handleReload(svc.Store))

	// --- frontend ---
	if webFS != nil {
		mux.Handle("/", http.FileServer(webFS))
	}
	return mux
}

// --- health / version ---

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": Version})
}

func handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": Version})
}

// --- facility handlers ---

func handleCreateFacility(sc *scheme.Service, svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code             string `json:"code"`
			Name             string `json:"name"`
			Scheme           string `json:"scheme"`
			Sector           string `json:"sector"`
			BaselineEmission int64  `json:"baseline_emission"`
			AllocMethod      string `json:"alloc_method"`
			AllocRate        int    `json:"alloc_rate"`
			BankCapPct       int    `json:"bank_cap_pct"`
			BorrowTerm       int    `json:"borrow_term"`
			GWPVersion       string `json:"gwp_version"`
			PenaltyPerTon    int64  `json:"penalty_per_ton"`
			PenaltyFloor     int64  `json:"penalty_floor"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		f := &domain.Facility{
			Code: req.Code, Name: req.Name, Scheme: domain.Scheme(req.Scheme), Sector: req.Sector,
			BaselineEmission: req.BaselineEmission, AllocMethod: domain.AllocationMethod(req.AllocMethod),
			AllocRate: req.AllocRate, BankCapPct: req.BankCapPct, BorrowTerm: req.BorrowTerm,
			GWPVersion: req.GWPVersion, PenaltyPerTon: req.PenaltyPerTon, PenaltyFloor: req.PenaltyFloor,
		}
		// Apply scheme defaults for any unset scheme-derived fields, then
		// enforce that the declared GWP version matches the scheme's mandate.
		if err := sc.ApplyDefaults(f); err != nil {
			writeServiceError(w, err)
			return
		}
		if err := sc.EnsureSchemeConsistent(f); err != nil {
			writeServiceError(w, err)
			return
		}
		id, err := svc.Create(r.Context(), f)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func handleListFacilities(svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		facs, err := svc.List(r.Context(), q.Get("scheme"), q.Get("sector"))
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, facs)
	}
}

func handleGetFacility(svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		d, err := svc.FacilityDetail(r.Context(), id)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, d)
	}
}

func handleUpdateFacility(svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			Name   string `json:"name"`
			Sector string `json:"sector"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.UpdateMeta(r.Context(), id, req.Name, req.Sector); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
	}
}

func handleAddSource(svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			Scope          int    `json:"scope"`
			Gas            string `json:"gas"`
			ActivityUnit   string `json:"activity_unit"`
			EmissionFactor int64  `json:"emission_factor"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		src := &domain.EmissionSource{
			FacilityID: facID, Scope: domain.Scope(req.Scope), Gas: domain.Gas(req.Gas),
			ActivityUnit: req.ActivityUnit, EmissionFactor: req.EmissionFactor,
		}
		id, err := svc.AddSource(r.Context(), src)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func handleListSources(svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		sources, err := svc.ListSources(r.Context(), facID)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sources)
	}
}

func handleFacilityEmissions(rp *report.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		year, err := strconv.Atoi(r.URL.Query().Get("year"))
		if err != nil || year <= 0 {
			writeError(w, http.StatusBadRequest, "year required")
			return
		}
		er, err := rp.EmissionsByFacilityYear(r.Context(), facID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, er)
	}
}

func handleListAllowances(svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		allowances, err := svc.Store().ListAllowancesByFacility(r.Context(), facID)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, allowances)
	}
}

func handleFacilityLedger(svc *facility.Service, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		year, _ := strconv.Atoi(r.URL.Query().Get("year"))
		if year <= 0 {
			entries, err := st.ListLedgerByFacility(r.Context(), facID)
			if err != nil {
				writeServiceError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, entries)
			return
		}
		entries, err := store.ListLedgerByFacilityYear(r.Context(), st.DB(), facID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, entries)
	}
}

// --- source activity handlers ---

func handleRecordActivity(svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		srcID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			Year          int   `json:"year"`
			ActivityValue int64 `json:"activity_value"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		rec, err := svc.RecordActivity(r.Context(), srcID, req.Year, req.ActivityValue)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, rec)
	}
}

func handleListActivities(svc *facility.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		srcID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		acts, err := svc.ListActivities(r.Context(), srcID)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, acts)
	}
}

// --- compliance year handlers ---

func handleAssess(svc *compliance.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		year, ok := pathYear(w, r)
		if !ok {
			return
		}
		var req struct{ FacilityID int64 `json:"facility_id"` }
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := svc.Assess(r.Context(), req.FacilityID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleReconcile(svc *compliance.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		year, ok := pathYear(w, r)
		if !ok {
			return
		}
		var req struct{ FacilityID int64 `json:"facility_id"` }
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := svc.Reconcile(r.Context(), req.FacilityID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleCloseYear(svc *compliance.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		year, ok := pathYear(w, r)
		if !ok {
			return
		}
		var req struct{ FacilityID int64 `json:"facility_id"` }
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := svc.Close(r.Context(), req.FacilityID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleReopenYear(svc *compliance.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		year, ok := pathYear(w, r)
		if !ok {
			return
		}
		var req struct{ FacilityID int64 `json:"facility_id"` }
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.Reopen(r.Context(), req.FacilityID, year); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "reopened"})
	}
}

func handleListYears(svc *compliance.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		years, err := svc.ListYears(r.Context())
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, years)
	}
}

func handleYearSummary(svc *compliance.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		year, ok := pathYear(w, r)
		if !ok {
			return
		}
		rows, err := svc.YearSummary(r.Context(), year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// --- allowance / bank / borrow ---

// (handleBank / handleBorrow live in allowance_handlers.go; they take an
// AllowanceOps which the real allowance.Service satisfies.)

