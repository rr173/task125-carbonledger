package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"task125-carbonledger/internal/domain"
)

// writeJSON writes v as JSON with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// writeError writes a JSON error envelope.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// decodeJSON decodes r.Body into v, rejecting unknown fields.
func decodeJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return errors.New("empty body")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// pathID extracts and parses the {id} path parameter.
func pathID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	v := r.PathValue(key)
	if v == "" {
		writeError(w, http.StatusBadRequest, "missing "+key)
		return 0, false
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid "+key)
		return 0, false
	}
	return id, true
}

// pathYear extracts and parses the {year} path parameter.
func pathYear(w http.ResponseWriter, r *http.Request) (int, bool) {
	v := r.PathValue("year")
	y, err := strconv.Atoi(v)
	if err != nil || y <= 0 {
		writeError(w, http.StatusBadRequest, "invalid year")
		return 0, false
	}
	return y, true
}

// rangeQuery parses from/to query params.
func rangeQuery(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	q := r.URL.Query()
	from, err1 := strconv.Atoi(q.Get("from"))
	to, err2 := strconv.Atoi(q.Get("to"))
	if err1 != nil || err2 != nil || from <= 0 || to < from {
		writeError(w, http.StatusBadRequest, "invalid from/to range")
		return 0, 0, false
	}
	return from, to, true
}

// writeServiceError maps a domain error to an HTTP status and writes it.
// Success-expecting helpers should call this so a silent 400 surfaces the
// underlying business error (memory: selfcheck-helper-error-on-non200).
func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrFacilityNotFound),
		errors.Is(err, domain.ErrSourceNotFound),
		errors.Is(err, domain.ErrActivityNotFound),
		errors.Is(err, domain.ErrTradeNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrFacilityExists),
		errors.Is(err, domain.ErrYearClosed),
		errors.Is(err, domain.ErrYearReopenBlocked),
		errors.Is(err, domain.ErrAlreadyReconciled),
		errors.Is(err, domain.ErrCrossSchemeTrade),
		errors.Is(err, domain.ErrTradeAlreadySettled),
		errors.Is(err, domain.ErrSelfTrade),
		errors.Is(err, domain.ErrBorrowTermExceeded):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrGWPVersionMismatch),
		errors.Is(err, domain.ErrBankCapExceeded),
		errors.Is(err, domain.ErrInsufficientAllowance),
		errors.Is(err, domain.ErrInvalidAllocationMethod),
		errors.Is(err, domain.ErrInvalidScheme),
		errors.Is(err, domain.ErrInvalidScope),
		errors.Is(err, domain.ErrInvalidGas),
		errors.Is(err, domain.ErrYearNotClosed),
		errors.Is(err, domain.ErrNotAssessingYet),
		errors.Is(err, domain.ErrInvariantViolation):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
