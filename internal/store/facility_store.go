package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"task125-carbonledger/internal/domain"
)

// CreateFacility inserts a facility. Returns ErrFacilityExists if the code is taken.
func (s *Store) CreateFacility(ctx context.Context, f *domain.Facility) (int64, error) {
	if err := validateNonNeg(f.BaselineEmission, "baseline_emission"); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `
INSERT INTO facilities(code, name, scheme, sector, baseline_emission, alloc_method, alloc_rate,
  bank_cap_pct, borrow_term, gwp_version, penalty_per_ton, penalty_floor, created_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.Code, f.Name, string(f.Scheme), f.Sector, f.BaselineEmission,
		string(f.AllocMethod), f.AllocRate, f.BankCapPct, f.BorrowTerm,
		f.GWPVersion, f.PenaltyPerTon, f.PenaltyFloor, nowStamp())
	if err != nil {
		if isUniqueViolation(err) {
			return 0, fmt.Errorf("%w: code %s", domain.ErrFacilityExists, f.Code)
		}
		return 0, fmt.Errorf("insert facility: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// CreateFacilityTx inserts a facility inside a caller's transaction.
func CreateFacilityTx(ctx context.Context, q DBTX, f *domain.Facility) (int64, error) {
	if err := validateNonNeg(f.BaselineEmission, "baseline_emission"); err != nil {
		return 0, err
	}
	res, err := q.ExecContext(ctx, `
INSERT INTO facilities(code, name, scheme, sector, baseline_emission, alloc_method, alloc_rate,
  bank_cap_pct, borrow_term, gwp_version, penalty_per_ton, penalty_floor, created_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f.Code, f.Name, string(f.Scheme), f.Sector, f.BaselineEmission,
		string(f.AllocMethod), f.AllocRate, f.BankCapPct, f.BorrowTerm,
		f.GWPVersion, f.PenaltyPerTon, f.PenaltyFloor, nowStamp())
	if err != nil {
		if isUniqueViolation(err) {
			return 0, fmt.Errorf("%w: code %s", domain.ErrFacilityExists, f.Code)
		}
		return 0, fmt.Errorf("insert facility: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// GetFacility returns a facility by id, or ErrFacilityNotFound.
func (s *Store) GetFacility(ctx context.Context, id int64) (*domain.Facility, error) {
	return getFacility(ctx, s.db, id)
}

// GetFacilityTx returns a facility inside a caller's transaction.
func GetFacilityTx(ctx context.Context, q DBTX, id int64) (*domain.Facility, error) {
	return getFacility(ctx, q, id)
}

func getFacility(ctx context.Context, q DBTX, id int64) (*domain.Facility, error) {
	var f domain.Facility
	var scheme, method string
	err := q.QueryRowContext(ctx, `
SELECT id, code, name, scheme, sector, baseline_emission, alloc_method, alloc_rate,
  bank_cap_pct, borrow_term, gwp_version, penalty_per_ton, penalty_floor, created_at
FROM facilities WHERE id = ?`, id).Scan(
		&f.ID, &f.Code, &f.Name, &scheme, &f.Sector, &f.BaselineEmission, &method,
		&f.AllocRate, &f.BankCapPct, &f.BorrowTerm, &f.GWPVersion,
		&f.PenaltyPerTon, &f.PenaltyFloor, &f.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: id %d", domain.ErrFacilityNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("get facility: %w", err)
	}
	f.Scheme = domain.Scheme(scheme)
	f.AllocMethod = domain.AllocationMethod(method)
	return &f, nil
}

// GetFacilityByCode returns a facility by its unique code.
func (s *Store) GetFacilityByCode(ctx context.Context, code string) (*domain.Facility, error) {
	var f domain.Facility
	var scheme, method string
	err := s.db.QueryRowContext(ctx, `
SELECT id, code, name, scheme, sector, baseline_emission, alloc_method, alloc_rate,
  bank_cap_pct, borrow_term, gwp_version, penalty_per_ton, penalty_floor, created_at
FROM facilities WHERE code = ?`, code).Scan(
		&f.ID, &f.Code, &f.Name, &scheme, &f.Sector, &f.BaselineEmission, &method,
		&f.AllocRate, &f.BankCapPct, &f.BorrowTerm, &f.GWPVersion,
		&f.PenaltyPerTon, &f.PenaltyFloor, &f.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: code %s", domain.ErrFacilityNotFound, code)
	}
	if err != nil {
		return nil, fmt.Errorf("get facility by code: %w", err)
	}
	f.Scheme = domain.Scheme(scheme)
	f.AllocMethod = domain.AllocationMethod(method)
	return &f, nil
}

// UpdateFacilityMeta updates the mutable metadata fields only.
func (s *Store) UpdateFacilityMeta(ctx context.Context, id int64, name, sector string) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE facilities SET name = ?, sector = ? WHERE id = ?`, name, sector, id)
	if err != nil {
		return fmt.Errorf("update facility: %w", err)
	}
	return nil
}

// ListFacilities returns all facilities, optionally filtered by scheme/sector.
func (s *Store) ListFacilities(ctx context.Context, scheme, sector string) ([]domain.Facility, error) {
	q := `SELECT id, code, name, scheme, sector, baseline_emission, alloc_method, alloc_rate,
  bank_cap_pct, borrow_term, gwp_version, penalty_per_ton, penalty_floor, created_at FROM facilities`
	var (
		args []any
		pred string
	)
	if scheme != "" {
		pred += "scheme = ?"
		args = append(args, scheme)
	}
	if sector != "" {
		if pred != "" {
			pred += " AND "
		}
		pred += "sector = ?"
		args = append(args, sector)
	}
	if pred != "" {
		q += " WHERE " + pred
	}
	q += " ORDER BY code"
	rs, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list facilities: %w", err)
	}
	defer rs.Close()
	var out []domain.Facility
	for rs.Next() {
		var f domain.Facility
		var sc, m string
		if err := rs.Scan(&f.ID, &f.Code, &f.Name, &sc, &f.Sector, &f.BaselineEmission,
			&m, &f.AllocRate, &f.BankCapPct, &f.BorrowTerm, &f.GWPVersion,
			&f.PenaltyPerTon, &f.PenaltyFloor, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.Scheme = domain.Scheme(sc)
		f.AllocMethod = domain.AllocationMethod(m)
		out = append(out, f)
	}
	return out, rs.Err()
}

// CountFacilities returns the total facility count.
func (s *Store) CountFacilities(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM facilities`).Scan(&n)
	return n, err
}

// nowStamp returns an RFC3339 timestamp. time.Now is the only wall-clock
// dependency; it is used solely for created_at audit fields, which do not
// affect determinism of the business math.
func nowStamp() string { return time.Now().UTC().Format("2006-01-02T15:04:05Z") }

// NowStamp is the exported timestamp helper for sibling packages that need a
// shared audit stamp (e.g. compliance closed_at).
func NowStamp() string { return nowStamp() }
