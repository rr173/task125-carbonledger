package store

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// --- audit log ---

// AppendAuditEventTx writes one append-only audit event. The audit log is the
// reconstruction source for the compliance timeline; events are never deleted.
func AppendAuditEventTx(ctx context.Context, q DBTX, e *domain.AuditEvent) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO audit_events(facility_id, year, actor, kind, detail, created_at)
VALUES(?,?,?,?,?,?)`,
		e.FacilityID, e.Year, e.Actor, string(e.Kind), e.Detail, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("append audit event: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// AppendAudit is a convenience helper for a simple event.
func AppendAudit(ctx context.Context, q DBTX, facilityID int64, year int, actor, kind, detail string) error {
	_, err := AppendAuditEventTx(ctx, q, &domain.AuditEvent{
		FacilityID: facilityID, Year: year, Actor: actor,
		Kind: domain.AuditKind(kind), Detail: detail,
	})
	return err
}

// ListAuditEvents returns audit events for a facility/year, or all years if year<=0.
func (s *Store) ListAuditEvents(ctx context.Context, facilityID int64, year int) ([]domain.AuditEvent, error) {
	q := `SELECT id, facility_id, year, actor, kind, detail, created_at FROM audit_events WHERE facility_id = ?`
	var args []any
	args = append(args, facilityID)
	if year > 0 {
		q += " AND year = ?"
		args = append(args, year)
	}
	q += " ORDER BY id"
	rs, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	defer rs.Close()
	var out []domain.AuditEvent
	for rs.Next() {
		var e domain.AuditEvent
		var kind string
		if err := rs.Scan(&e.ID, &e.FacilityID, &e.Year, &e.Actor, &kind, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Kind = domain.AuditKind(kind)
		out = append(out, e)
	}
	return out, rs.Err()
}

// CountAuditEvents returns the total audit event count (for recovery checks).
func (s *Store) CountAuditEvents(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events`).Scan(&n)
	return n, err
}

// --- net-zero targets ---

// CreateNetZeroTarget inserts or replaces a facility's net-zero target.
func (s *Store) CreateNetZeroTarget(ctx context.Context, t *domain.NetZeroTarget) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
INSERT INTO netzero_targets(facility_id, base_year, base_emission, target_year, target_emission, linear_annual_reduction, created_at)
VALUES(?,?,?,?,?,?,?)
ON CONFLICT(facility_id) DO UPDATE SET
  base_year = excluded.base_year,
  base_emission = excluded.base_emission,
  target_year = excluded.target_year,
  target_emission = excluded.target_emission,
  linear_annual_reduction = excluded.linear_annual_reduction,
  created_at = excluded.created_at`,
		t.FacilityID, t.BaseYear, t.BaseEmission, t.TargetYear, t.TargetEmission,
		t.LinearAnnualReduction, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("upsert netzero target: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// GetNetZeroTarget returns a facility's net-zero target.
func (s *Store) GetNetZeroTarget(ctx context.Context, facilityID int64) (*domain.NetZeroTarget, error) {
	var t domain.NetZeroTarget
	err := s.db.QueryRowContext(ctx, `
SELECT id, facility_id, base_year, base_emission, target_year, target_emission, linear_annual_reduction, created_at
FROM netzero_targets WHERE facility_id = ?`, facilityID).Scan(
		&t.ID, &t.FacilityID, &t.BaseYear, &t.BaseEmission, &t.TargetYear,
		&t.TargetEmission, &t.LinearAnnualReduction, &t.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("%w: facility %d", domain.ErrTargetNotFound, facilityID)
	}
	return &t, nil
}
