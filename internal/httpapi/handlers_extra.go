package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"task125-carbonledger/internal/domain"
)

// --- emission factor library handlers ---

func handleCreateEF(svc interface {
	Create(ctx context.Context, e *domain.EFEntry) (int64, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name          string `json:"name"`
			Fuel          string `json:"fuel"`
			ActivityUnit  string `json:"activity_unit"`
			EmissionFactor int64  `json:"emission_factor"`
			Gas           string `json:"gas"`
			GWPVersion    string `json:"gwp_version"`
			Version       string `json:"version"`
			Scope         int    `json:"scope"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		id, err := svc.Create(r.Context(), &domain.EFEntry{
			Name: req.Name, Fuel: req.Fuel, ActivityUnit: req.ActivityUnit,
			EmissionFactor: req.EmissionFactor, Gas: domain.Gas(req.Gas),
			GWPVersion: req.GWPVersion, Version: req.Version, Scope: domain.Scope(req.Scope),
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func handleListEFs(svc interface {
	List(ctx context.Context, fuel string) ([]domain.EFEntry, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fuel := r.URL.Query().Get("fuel")
		efs, err := svc.List(r.Context(), fuel)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, efs)
	}
}

func handleGetEF(svc interface {
	Get(ctx context.Context, name, version string) (*domain.EFEntry, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		version := r.PathValue("version")
		if name == "" || version == "" {
			writeError(w, http.StatusBadRequest, "name and version required")
			return
		}
		e, err := svc.Get(r.Context(), name, version)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, e)
	}
}

func handleReviseEF(svc interface {
	Revise(ctx context.Context, oldName, newVersion string, newFactor int64) (*domain.EFEntry, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if name == "" {
			writeError(w, http.StatusBadRequest, "name required")
			return
		}
		var req struct {
			Version       string `json:"version"`
			EmissionFactor int64  `json:"emission_factor"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		e, err := svc.Revise(r.Context(), name, req.Version, req.EmissionFactor)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, e)
	}
}

// --- scheme handlers ---

func handleListSchemes(svc interface {
	ListSchemes() []domain.SchemeConfig
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, svc.ListSchemes())
	}
}

// --- verifier handlers ---

func handleCreateVerifier(svc interface {
	CreateVerifier(ctx context.Context, v *domain.Verifier) (int64, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code         string `json:"code"`
			Name         string `json:"name"`
			Accreditation string `json:"accreditation"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		id, err := svc.CreateVerifier(r.Context(), &domain.Verifier{
			Code: req.Code, Name: req.Name, Accreditation: req.Accreditation, Active: true,
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func handleListVerifiers(svc interface {
	ListVerifiers(ctx context.Context, activeOnly bool) ([]domain.Verifier, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		activeOnly, _ := strconv.ParseBool(r.URL.Query().Get("active"))
		vers, err := svc.ListVerifiers(r.Context(), activeOnly)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, vers)
	}
}

func handleVerificationStatement(svc interface {
	Statement(ctx context.Context, vs *domain.VerificationStatement) error
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			FacilityID int64  `json:"facility_id"`
			Year       int    `json:"year"`
			VerifierID int64  `json:"verifier_id"`
			Status     string `json:"status"`
			Opinion    string `json:"opinion"`
			Note       string `json:"note"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		vs := &domain.VerificationStatement{
			FacilityID: req.FacilityID, Year: req.Year, VerifierID: req.VerifierID,
			Status: domain.VerificationStatus(req.Status), Opinion: req.Opinion, Note: req.Note,
		}
		if err := svc.Statement(r.Context(), vs); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
	}
}

func handleWithdrawVerification(svc interface {
	Withdraw(ctx context.Context, facilityID int64, year int, note string) error
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			FacilityID int64  `json:"facility_id"`
			Year       int    `json:"year"`
			Note       string `json:"note"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.Withdraw(r.Context(), req.FacilityID, req.Year, req.Note); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "withdrawn"})
	}
}

func handleGetVerification(svc interface {
	GetStatement(ctx context.Context, facilityID int64, year int) (*domain.VerificationStatement, error)
}) http.HandlerFunc {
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
		vs, err := svc.GetStatement(r.Context(), facID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, vs)
	}
}

// --- audit handlers ---

func handleListAudit(svc interface {
	List(ctx context.Context, facilityID int64, year int) ([]domain.AuditEvent, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		year, _ := strconv.Atoi(r.URL.Query().Get("year"))
		evs, err := svc.List(r.Context(), facID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, evs)
	}
}

// --- planning handlers ---

func handleForecast(svc interface {
	Forecast(ctx context.Context, facilityID int64, baseYear, horizon, growthPct int) (*domain.ForecastResult, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			BaseYear  int `json:"base_year"`
			Horizon   int `json:"horizon"`
			GrowthPct int `json:"growth_pct"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		res, err := svc.Forecast(r.Context(), facID, req.BaseYear, req.Horizon, req.GrowthPct)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleSetNetZeroTarget(svc interface {
	SetNetZeroTarget(ctx context.Context, t *domain.NetZeroTarget) (int64, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			BaseYear       int   `json:"base_year"`
			BaseEmission   int64 `json:"base_emission"`
			TargetYear     int   `json:"target_year"`
			TargetEmission int64 `json:"target_emission"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		id, err := svc.SetNetZeroTarget(r.Context(), &domain.NetZeroTarget{
			FacilityID: facID, BaseYear: req.BaseYear, BaseEmission: req.BaseEmission,
			TargetYear: req.TargetYear, TargetEmission: req.TargetEmission,
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func handleGetNetZeroTarget(svc interface {
	GetNetZeroTarget(ctx context.Context, facilityID int64) (*domain.NetZeroTarget, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		t, err := svc.GetNetZeroTarget(r.Context(), facID)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, t)
	}
}

func handleTrajectoryGoal(svc interface {
	TrajectoryGoal(ctx context.Context, facilityID int64, year int) (goal, actual int64, onTrack bool, err error)
}) http.HandlerFunc {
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
		goal, actual, onTrack, err := svc.TrajectoryGoal(r.Context(), facID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"goal_tons": domain.FromScaled(goal), "actual_tons": domain.FromScaled(actual),
			"on_track": onTrack,
		})
	}
}

// --- report handlers ---

func handleComplianceReport(svc interface {
	ComplianceReport(ctx context.Context, year int) ([]domain.ComplianceReportRow, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		year, err := strconv.Atoi(r.URL.Query().Get("year"))
		if err != nil || year <= 0 {
			writeError(w, http.StatusBadRequest, "year required")
			return
		}
		rows, err := svc.ComplianceReport(r.Context(), year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func handleEmissionsTrend(svc interface {
	EmissionsTrend(ctx context.Context, fromYear, toYear int) ([]domain.EmissionsTrendRow, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		from, to, ok := rangeQuery(w, r)
		if !ok {
			return
		}
		rows, err := svc.EmissionsTrend(r.Context(), from, to)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func handleAllowanceLedgerReport(svc interface {
	AllowanceLedger(ctx context.Context, facilityID int64, year int) ([]domain.AllowanceLedgerRow, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		facID, _ := strconv.ParseInt(q.Get("facility"), 10, 64)
		year, _ := strconv.Atoi(q.Get("year"))
		rows, err := svc.AllowanceLedger(r.Context(), facID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

// --- admin (reload) ---

// handleReload confirms the recovery path: re-opening the DB already
// reconstructed all state, so this counts assets as a liveness check that the
// persisted tables are readable. See reload.go for the real implementation.

