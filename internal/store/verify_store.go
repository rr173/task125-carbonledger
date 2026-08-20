package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// --- verifiers & verification statements ---

// CreateVerifier inserts a verifier.
func (s *Store) CreateVerifier(ctx context.Context, v *domain.Verifier) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
INSERT INTO verifiers(code, name, accreditation, active, created_at)
VALUES(?,?,?,?,?)`,
		v.Code, v.Name, v.Accreditation, btoi(v.Active), nowStamp())
	if err != nil {
		if isUniqueViolation(err) {
			return 0, fmt.Errorf("%w: code %s", domain.ErrVerifierNotFound, v.Code)
		}
		return 0, fmt.Errorf("insert verifier: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// GetVerifier returns a verifier by id.
func (s *Store) GetVerifier(ctx context.Context, id int64) (*domain.Verifier, error) {
	return getVerifier(ctx, s.db, id)
}

// GetVerifierTx returns a verifier inside a caller's transaction.
func GetVerifierTx(ctx context.Context, q DBTX, id int64) (*domain.Verifier, error) {
	return getVerifier(ctx, q, id)
}

func getVerifier(ctx context.Context, q DBTX, id int64) (*domain.Verifier, error) {
	var v domain.Verifier
	var act int
	err := q.QueryRowContext(ctx, `
SELECT id, code, name, accreditation, active, created_at
FROM verifiers WHERE id = ?`, id).Scan(
		&v.ID, &v.Code, &v.Name, &v.Accreditation, &act, &v.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: id %d", domain.ErrVerifierNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("get verifier: %w", err)
	}
	v.Active = act != 0
	return &v, nil
}

// ListVerifiers returns all verifiers, optionally filtered by active.
func (s *Store) ListVerifiers(ctx context.Context, activeOnly bool) ([]domain.Verifier, error) {
	q := `SELECT id, code, name, accreditation, active, created_at FROM verifiers`
	var args []any
	if activeOnly {
		q += " WHERE active = 1"
	}
	q += " ORDER BY code"
	rs, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list verifiers: %w", err)
	}
	defer rs.Close()
	var out []domain.Verifier
	for rs.Next() {
		var v domain.Verifier
		var act int
		if err := rs.Scan(&v.ID, &v.Code, &v.Name, &v.Accreditation, &act, &v.CreatedAt); err != nil {
			return nil, err
		}
		v.Active = act != 0
		out = append(out, v)
	}
	return out, rs.Err()
}

// UpsertVerificationStatement stores a verification statement for a
// facility/year. Idempotent: re-verifying overwrites (unless locked).
func UpsertVerificationStatementTx(ctx context.Context, q DBTX, vs *domain.VerificationStatement) error {
	_, err := q.ExecContext(ctx, `
INSERT INTO verification_statements(facility_id, year, verifier_id, status, opinion, note, created_at)
VALUES(?,?,?,?,?,?,?)
ON CONFLICT(facility_id, year) DO UPDATE SET
  verifier_id = excluded.verifier_id,
  status = excluded.status,
  opinion = excluded.opinion,
  note = excluded.note,
  created_at = excluded.created_at`,
		vs.FacilityID, vs.Year, vs.VerifierID, string(vs.Status),
		vs.Opinion, vs.Note, nowStamp())
	if err != nil {
		return fmt.Errorf("upsert verification: %w", err)
	}
	return nil
}

// GetVerificationStatement returns the statement for a facility/year, or nil.
func (s *Store) GetVerificationStatement(ctx context.Context, facilityID int64, year int) (*domain.VerificationStatement, error) {
	return getVerificationStatement(ctx, s.db, facilityID, year)
}

// GetVerificationStatementTx returns a statement inside a caller's transaction.
func GetVerificationStatementTx(ctx context.Context, q DBTX, facilityID int64, year int) (*domain.VerificationStatement, error) {
	return getVerificationStatement(ctx, q, facilityID, year)
}

// IsVerificationLockedTx reports whether a verified statement currently locks
// the emission result for a facility/year.
func IsVerificationLockedTx(ctx context.Context, q DBTX, facilityID int64, year int) (bool, error) {
	var status string
	err := q.QueryRowContext(ctx, `
SELECT status FROM verification_statements WHERE facility_id = ? AND year = ?`, facilityID, year).Scan(&status)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check verification lock: %w", err)
	}
	return domain.VerificationStatus(status).IsLocking(), nil
}

func getVerificationStatement(ctx context.Context, q DBTX, facilityID int64, year int) (*domain.VerificationStatement, error) {
	var vs domain.VerificationStatement
	var status string
	err := q.QueryRowContext(ctx, `
SELECT id, facility_id, year, verifier_id, status, opinion, note, created_at
FROM verification_statements WHERE facility_id = ? AND year = ?`, facilityID, year).Scan(
		&vs.ID, &vs.FacilityID, &vs.Year, &vs.VerifierID, &status, &vs.Opinion, &vs.Note, &vs.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get verification: %w", err)
	}
	vs.Status = domain.VerificationStatus(status)
	return &vs, nil
}
