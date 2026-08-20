package httpapi

import (
	"net/http"

	"task125-carbonledger/internal/store"
)

// handleReload confirms the recovery path. The store always reads from the DB
// on every call, so a reload is a liveness check: re-opening the DB already
// reconstructed all state (facilities, sources, emission results, allowances,
// compliance years, borrow obligations, offset credits, verifications, audit
// events, net-zero targets). We verify by counting facilities + audit events,
// proving the persisted tables are readable after a restart.
func handleReload(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facilities, err := st.CountFacilities(r.Context())
		if err != nil {
			writeServiceError(w, err)
			return
		}
		audit, err := st.CountAuditEvents(r.Context())
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int64{
			"status":            1, // reloaded (kept as 1 to signal "ok" for JSON clients)
			"facility_count":    facilities,
			"audit_event_count": audit,
		})
	}
}
