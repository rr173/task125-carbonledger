package store

import (
	"context"
	"database/sql"
	"fmt"

	"task125-carbonledger/internal/domain"
)

// --- offset projects & credits ---

// CreateOffsetProject inserts an offset project.
func (s *Store) CreateOffsetProject(ctx context.Context, p *domain.OffsetProject) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
INSERT INTO offset_projects(registry_code, name, methodology, country, vintage_year, total_issued, status, created_at)
VALUES(?,?,?,?,?,?,?,?)`,
		p.RegistryCode, p.Name, p.Methodology, p.Country, p.VintageYear,
		p.TotalIssued, string(p.Status), nowStamp())
	if err != nil {
		if isUniqueViolation(err) {
			return 0, fmt.Errorf("%w: registry %s", domain.ErrOffsetProjectNotFound, p.RegistryCode)
		}
		return 0, fmt.Errorf("insert offset project: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// GetOffsetProject returns a project by id.
func (s *Store) GetOffsetProject(ctx context.Context, id int64) (*domain.OffsetProject, error) {
	var p domain.OffsetProject
	var status string
	err := s.db.QueryRowContext(ctx, `
SELECT id, registry_code, name, methodology, country, vintage_year, total_issued, status, created_at
FROM offset_projects WHERE id = ?`, id).Scan(
		&p.ID, &p.RegistryCode, &p.Name, &p.Methodology, &p.Country,
		&p.VintageYear, &p.TotalIssued, &status, &p.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: id %d", domain.ErrOffsetProjectNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("get offset project: %w", err)
	}
	p.Status = domain.OffsetProjectStatus(status)
	return &p, nil
}

// SetOffsetProjectStatus updates a project's status (active/suspended/retired).
func (s *Store) SetOffsetProjectStatus(ctx context.Context, id int64, status domain.OffsetProjectStatus) error {
	_, err := s.db.ExecContext(ctx, `UPDATE offset_projects SET status = ? WHERE id = ?`, string(status), id)
	if err != nil {
		return fmt.Errorf("update offset project status: %w", err)
	}
	return nil
}

// ListOffsetProjects returns all projects, optionally filtered by status.
func (s *Store) ListOffsetProjects(ctx context.Context, status string) ([]domain.OffsetProject, error) {
	q := `SELECT id, registry_code, name, methodology, country, vintage_year, total_issued, status, created_at FROM offset_projects`
	var args []any
	if status != "" {
		q += " WHERE status = ?"
		args = append(args, status)
	}
	q += " ORDER BY registry_code"
	rs, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list offset projects: %w", err)
	}
	defer rs.Close()
	var out []domain.OffsetProject
	for rs.Next() {
		var p domain.OffsetProject
		var st string
		if err := rs.Scan(&p.ID, &p.RegistryCode, &p.Name, &p.Methodology, &p.Country,
			&p.VintageYear, &p.TotalIssued, &st, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.Status = domain.OffsetProjectStatus(st)
		out = append(out, p)
	}
	return out, rs.Err()
}

// CreateOffsetCreditTx inserts a credit vintage and returns its id.
func CreateOffsetCreditTx(ctx context.Context, q DBTX, c *domain.OffsetCredit) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO offset_credits(project_id, vintage_year, quantity, retired, available, created_at)
VALUES(?,?,?,?,?,?)`,
		c.ProjectID, c.VintageYear, c.Quantity, c.Retired, c.Available, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("insert offset credit: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// GetOffsetCredit returns a credit by id.
func (s *Store) GetOffsetCredit(ctx context.Context, id int64) (*domain.OffsetCredit, error) {
	return getOffsetCredit(ctx, s.db, id)
}

// GetOffsetCreditTx returns a credit inside a caller's transaction.
func GetOffsetCreditTx(ctx context.Context, q DBTX, id int64) (*domain.OffsetCredit, error) {
	return getOffsetCredit(ctx, q, id)
}

func getOffsetCredit(ctx context.Context, q DBTX, id int64) (*domain.OffsetCredit, error) {
	var c domain.OffsetCredit
	err := q.QueryRowContext(ctx, `
SELECT id, project_id, vintage_year, quantity, retired, available, created_at
FROM offset_credits WHERE id = ?`, id).Scan(
		&c.ID, &c.ProjectID, &c.VintageYear, &c.Quantity, &c.Retired, &c.Available, &c.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("%w: id %d", domain.ErrOffsetCreditNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("get offset credit: %w", err)
	}
	return &c, nil
}

// ListOffsetCreditsByProject returns all credits for a project.
func (s *Store) ListOffsetCreditsByProject(ctx context.Context, projectID int64) ([]domain.OffsetCredit, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT id, project_id, vintage_year, quantity, retired, available, created_at
FROM offset_credits WHERE project_id = ? ORDER BY vintage_year`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list offset credits: %w", err)
	}
	defer rs.Close()
	var out []domain.OffsetCredit
	for rs.Next() {
		var c domain.OffsetCredit
		if err := rs.Scan(&c.ID, &c.ProjectID, &c.VintageYear, &c.Quantity, &c.Retired, &c.Available, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rs.Err()
}

// RetireOffsetCreditTx retires `qty` from a credit (oldest-vintage-first within
// a project is the caller's responsibility; here a single credit is consumed).
// Returns the actual retired amount (clamped to available).
func RetireOffsetCreditTx(ctx context.Context, q DBTX, id int64, qty int64) (int64, error) {
	if qty <= 0 {
		return 0, nil
	}
	var avail int64
	err := q.QueryRowContext(ctx, `SELECT available FROM offset_credits WHERE id = ?`, id).Scan(&avail)
	if err == sql.ErrNoRows {
		return 0, fmt.Errorf("%w: credit %d", domain.ErrOffsetCreditNotFound, id)
	}
	if err != nil {
		return 0, fmt.Errorf("read offset credit available: %w", err)
	}
	applied := qty
	if applied > avail {
		applied = avail
	}
	if applied <= 0 {
		return 0, nil
	}
	_, err = q.ExecContext(ctx,
		`UPDATE offset_credits SET retired = retired + ?, available = available - ? WHERE id = ?`,
		applied, applied, id)
	if err != nil {
		return 0, fmt.Errorf("retire offset credit: %w", err)
	}
	return applied, nil
}

// CreateOffsetRetirementTx records an offset retirement against a facility/year.
func CreateOffsetRetirementTx(ctx context.Context, q DBTX, r *domain.OffsetRetirement) (int64, error) {
	res, err := q.ExecContext(ctx, `
INSERT INTO offset_retirements(credit_id, facility_id, year, quantity, note, created_at)
VALUES(?,?,?,?,?,?)`,
		r.CreditID, r.FacilityID, r.Year, r.Quantity, r.Note, nowStamp())
	if err != nil {
		return 0, fmt.Errorf("insert offset retirement: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// CreateOffsetRetirementsTx persists one provenance row per credit vintage
// consumed by a retirement request. The first inserted id is returned for API
// compatibility while all rows remain available for audit and reconciliation.
func CreateOffsetRetirementsTx(ctx context.Context, q DBTX, rows []domain.OffsetRetirement) (int64, error) {
	var first int64
	for i := range rows {
		id, err := CreateOffsetRetirementTx(ctx, q, &rows[i])
		if err != nil {
			return 0, err
		}
		if first == 0 {
			first = id
		}
	}
	return first, nil
}

// ListOffsetRetirementsByFacilityYear returns retirements for a facility/year.
func (s *Store) ListOffsetRetirementsByFacilityYear(ctx context.Context, facilityID int64, year int) ([]domain.OffsetRetirement, error) {
	rs, err := s.db.QueryContext(ctx, `
SELECT id, credit_id, facility_id, year, quantity, note, created_at
FROM offset_retirements WHERE facility_id = ? AND year = ? ORDER BY id`, facilityID, year)
	if err != nil {
		return nil, fmt.Errorf("list offset retirements: %w", err)
	}
	defer rs.Close()
	var out []domain.OffsetRetirement
	for rs.Next() {
		var r domain.OffsetRetirement
		if err := rs.Scan(&r.ID, &r.CreditID, &r.FacilityID, &r.Year, &r.Quantity, &r.Note, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

// SumOffsetRetiredByFacilityYear returns total offsets retired against a facility/year.
func SumOffsetRetiredByFacilityYear(ctx context.Context, q DBTX, facilityID int64, year int) (int64, error) {
	var sum sql.NullInt64
	err := q.QueryRowContext(ctx, `
SELECT COALESCE(SUM(quantity), 0) FROM offset_retirements
WHERE facility_id = ? AND year = ?`, facilityID, year).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sum offset retired: %w", err)
	}
	if !sum.Valid {
		return 0, nil
	}
	return sum.Int64, nil
}
