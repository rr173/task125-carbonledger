package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// UpsertActivity inserts or replaces an activity record for (source, year).
// The computed_emission must be supplied by the caller (the emission engine
// computes CO2e). Returns ErrYearClosed indirectly via the service layer's
// pre-check; here the store only persists.
func (s *Store) UpsertActivity(ctx context.Context, a *domain.ActivityRecord) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
INSERT INTO activity_records(source_id, facility_id, year, activity_value, computed_emission, recorded_at)
VALUES(?,?,?,?,?,?)
ON CONFLICT(source_id, year) DO UPDATE SET
  activity_value = excluded.activity_value,
  computed_emission = excluded.computed_emission,
  recorded_at = excluded.recorded_at`,
		a.SourceID, a.FacilityID, a.Year, a.ActivityValue, a.ComputedEmission, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("upsert activity: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// UpsertActivityTx upserts an activity record inside a caller's transaction.
func UpsertActivityTx(ctx context.Context, q DBTX, a *domain.ActivityRecord) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO activity_records(source_id, facility_id, year, activity_value, computed_emission, recorded_at)
VALUES(?,?,?,?,?,?)
ON CONFLICT(source_id, year) DO UPDATE SET
  activity_value = excluded.activity_value,
  computed_emission = excluded.computed_emission,
  recorded_at = excluded.recorded_at`,
		a.SourceID, a.FacilityID, a.Year, a.ActivityValue, a.ComputedEmission, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("upsert activity: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// ListActivitiesBySource returns all activity records for a source.
func (s *Store) ListActivitiesBySource(ctx context.Context, sourceID int64) ([]domain.ActivityRecord, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT id, source_id, facility_id, year, activity_value, computed_emission, recorded_at
FROM activity_records WHERE source_id = ? ORDER BY year`, sourceID)
	if err != nil {
		return nil, fmt.Errorf("list activities: %w", err)
	}
	defer rs.Close()
	var out []domain.ActivityRecord
	for rs.Next() {
		var a domain.ActivityRecord
		if err := rs.Scan(&a.ID, &a.SourceID, &a.FacilityID, &a.Year,
			&a.ActivityValue, &a.ComputedEmission, &a.RecordedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rs.Err()
}

// ListActivitiesByFacilityYear returns all activity records for a facility/year.
func ListActivitiesByFacilityYear(ctx context.Context, q DBTX, facilityID int64, year int) ([]domain.ActivityRecord, error) {
	rs, err := q.QueryContext(ctx, `
SELECT id, source_id, facility_id, year, activity_value, computed_emission, recorded_at
FROM activity_records WHERE facility_id = ? AND year = ? ORDER BY source_id`, facilityID, year)
	if err != nil {
		return nil, fmt.Errorf("list activities by facility/year: %w", err)
	}
	defer rs.Close()
	var out []domain.ActivityRecord
	for rs.Next() {
		var a domain.ActivityRecord
		if err := rs.Scan(&a.ID, &a.SourceID, &a.FacilityID, &a.Year,
			&a.ActivityValue, &a.ComputedEmission, &a.RecordedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rs.Err()
}

// GetActivityBySourceYear returns a single activity record.
func (s *Store) GetActivityBySourceYear(ctx context.Context, sourceID int64, year int) (*domain.ActivityRecord, error) {
	var a domain.ActivityRecord
	err := s.db.QueryRowContext(ctx, `
SELECT id, source_id, facility_id, year, activity_value, computed_emission, recorded_at
FROM activity_records WHERE source_id = ? AND year = ?`, sourceID, year).Scan(
		&a.ID, &a.SourceID, &a.FacilityID, &a.Year,
		&a.ActivityValue, &a.ComputedEmission, &a.RecordedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: source %d year %d", domain.ErrActivityNotFound, sourceID, year)
	}
	if err != nil {
		return nil, fmt.Errorf("get activity: %w", err)
	}
	return &a, nil
}

// DeleteActivitiesByFacilityYear removes all activity records for a facility/year.
// Used when reopening/invalidating an uncomputed year.
func DeleteActivitiesByFacilityYearTx(ctx context.Context, q DBTX, facilityID int64, year int) error {
	_, err := q.ExecContext(ctx,
		`DELETE FROM activity_records WHERE facility_id = ? AND year = ?`, facilityID, year)
	if err != nil {
		return fmt.Errorf("delete activities: %w", err)
	}
	return nil
}
