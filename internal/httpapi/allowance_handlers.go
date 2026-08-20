package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// AllowanceOps is the bank/borrow/allocate operations injected into the
// handlers. The real allowance.Service satisfies this. Methods take a
// store.DBTX so they run inside the handler's transaction.
type AllowanceOps interface {
	Bank(ctx context.Context, q store.DBTX, f *domain.Facility, fromYear, toYear int, qty int64, priorYearAllocation int64) (banked, forfeit int64, err error)
	Borrow(ctx context.Context, q store.DBTX, f *domain.Facility, year int, qty int64) (int64, error)
	Allocate(ctx context.Context, q store.DBTX, facilityID int64, year int, qty int64, refID int64) (int64, error)
}

// handleBank carries surplus allowance from one year to the next, capped by the
// facility's bank_cap_pct of the prior-year allocation. The over-cap portion
// is forfeit. Rejects if either year is closed.
func handleBank(allow AllowanceOps, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			FromYear int   `json:"from_year"`
			ToYear   int   `json:"to_year"`
			Quantity int64 `json:"quantity"`
			PriorYearAllocation int64 `json:"prior_year_allocation"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		f, err := st.GetFacility(r.Context(), id)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		var banked, forfeit int64
		err = st.InTx(r.Context(), func(q store.DBTX) error {
			var e error
			banked, forfeit, e = allow.Bank(r.Context(), q, f, req.FromYear, req.ToYear, req.Quantity, req.PriorYearAllocation)
			return e
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"banked": banked, "forfeit": forfeit,
			"banked_tons":  domain.FromScaled(banked),
			"forfeit_tons": domain.FromScaled(forfeit),
		})
	}
}

// handleBorrow pulls allowance from a future year into the current year,
// creating a repayment obligation due at year+borrow_term. Rejects if the
// year is closed.
func handleBorrow(allow AllowanceOps, st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			Year     int   `json:"year"`
			Quantity int64 `json:"quantity"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		f, err := st.GetFacility(r.Context(), id)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		err = st.InTx(r.Context(), func(q store.DBTX) error {
			_, e := allow.Borrow(r.Context(), q, f, req.Year, req.Quantity)
			return e
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "borrowed"})
	}
}

// --- offset retirement handler ---

func handleOffsetRetire(svc interface {
	RetireAgainstFacility(ctx context.Context, projectID, facilityID int64, year, qty int64, note string) (int64, int64, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			ProjectID int64  `json:"project_id"`
			Year      int    `json:"year"`
			Quantity  int64  `json:"quantity"`
			Note      string `json:"note"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		retired, rid, err := svc.RetireAgainstFacility(r.Context(), req.ProjectID, facID, int64(req.Year), req.Quantity, req.Note)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"retired": retired, "retirement_id": rid,
			"retired_tons": domain.FromScaled(retired),
		})
	}
}

// --- trade handlers ---

func handleCreateTrade(svc interface {
	Create(ctx context.Context, buyerID, sellerID int64, year int, qty, price int64) (int64, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			BuyerFacilityID  int64 `json:"buyer_facility_id"`
			SellerFacilityID int64 `json:"seller_facility_id"`
			Year             int   `json:"year"`
			Quantity         int64 `json:"quantity"`
			Price            int64 `json:"price"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		id, err := svc.Create(r.Context(), req.BuyerFacilityID, req.SellerFacilityID, req.Year, req.Quantity, req.Price)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func handleListTrades(svc interface {
	List(ctx context.Context, status string) ([]domain.Trade, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := r.URL.Query().Get("status")
		trades, err := svc.List(r.Context(), status)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, trades)
	}
}

func handleSettleTrade(svc interface {
	Settle(ctx context.Context, id int64) error
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		if err := svc.Settle(r.Context(), id); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "settled"})
	}
}

// --- offset project handlers ---

func handleCreateOffsetProject(svc interface {
	CreateProject(ctx context.Context, p *domain.OffsetProject) (int64, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RegistryCode string `json:"registry_code"`
			Name         string `json:"name"`
			Methodology  string `json:"methodology"`
			Country       string `json:"country"`
			VintageYear  int    `json:"vintage_year"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		id, err := svc.CreateProject(r.Context(), &domain.OffsetProject{
			RegistryCode: req.RegistryCode, Name: req.Name, Methodology: req.Methodology,
			Country: req.Country, VintageYear: req.VintageYear, Status: domain.OffsetRegistered,
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	}
}

func handleListOffsetProjects(svc interface {
	ListProjects(ctx context.Context, status string) ([]domain.OffsetProject, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := r.URL.Query().Get("status")
		projects, err := svc.ListProjects(r.Context(), status)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, projects)
	}
}

func handleGetOffsetProject(svc interface {
	GetProject(ctx context.Context, id int64) (*domain.OffsetProject, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		p, err := svc.GetProject(r.Context(), id)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, p)
	}
}

func handleSetOffsetProjectStatus(svc interface {
	SetProjectStatus(ctx context.Context, id int64, status domain.OffsetProjectStatus) error
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct{ Status string `json:"status"` }
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := svc.SetProjectStatus(r.Context(), id, domain.OffsetProjectStatus(req.Status)); err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
	}
}

func handleIssueOffsetCredits(svc interface {
	IssueCredits(ctx context.Context, projectID int64, vintageYear int, qty int64) (int64, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var req struct {
			VintageYear int   `json:"vintage_year"`
			Quantity    int64 `json:"quantity"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		cid, err := svc.IssueCredits(r.Context(), id, req.VintageYear, req.Quantity)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"credit_id": cid})
	}
}

func handleListOffsetCredits(svc interface {
	ListCredits(ctx context.Context, projectID int64) ([]domain.OffsetCredit, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		credits, err := svc.ListCredits(r.Context(), id)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, credits)
	}
}

func handleListOffsetRetirements(svc interface {
	ListRetirements(ctx context.Context, facilityID int64, year int) ([]domain.OffsetRetirement, error)
}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facID, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		year, _ := strconv.Atoi(r.URL.Query().Get("year"))
		retirements, err := svc.ListRetirements(r.Context(), facID, year)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, retirements)
	}
}
