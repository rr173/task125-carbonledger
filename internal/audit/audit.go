// Package audit is the append-only event log for the compliance lifecycle.
// Every state transition (assess, reconcile, close, reopen, bank, borrow,
// trade, offset, verify) writes an audit event; the event stream is a
// reconstruction source for the timeline. The package depends on domain +
// store only.
package audit

import (
	"context"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// Service writes and reads audit events.
type Service struct {
	st *store.Store
}

// New returns an audit Service.
func New(st *store.Store) *Service { return &Service{st: st} }

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// Log appends one audit event inside the caller's transaction. The detail is
// a JSON-encoded payload describing the transition. Returns the event id.
func (s *Service) Log(ctx context.Context, q store.DBTX, facilityID int64, year int, actor string, kind domain.AuditKind, detail string) (int64, error) {
	return store.AppendAuditEventTx(ctx, q, &domain.AuditEvent{
		FacilityID: facilityID, Year: year, Actor: actor, Kind: kind, Detail: detail,
	})
}

// LogSimple appends a simple event (used by callers outside a transaction).
func (s *Service) LogSimple(ctx context.Context, facilityID int64, year int, actor string, kind domain.AuditKind, detail string) error {
	return s.st.InTx(ctx, func(q store.DBTX) error {
		_, err := s.Log(ctx, q, facilityID, year, actor, kind, detail)
		return err
	})
}

// List returns audit events for a facility/year (year<=0 means all years).
func (s *Service) List(ctx context.Context, facilityID int64, year int) ([]domain.AuditEvent, error) {
	return s.st.ListAuditEvents(ctx, facilityID, year)
}

// Count returns the total audit event count (recovery check).
func (s *Service) Count(ctx context.Context) (int64, error) {
	return s.st.CountAuditEvents(ctx)
}
