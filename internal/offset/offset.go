// Package offset manages the carbon-offset credit registry: projects,
// credit vintages, and credit retirement against a facility's emissions
// shortfall. Offsets are an alternative compliance instrument to allowances:
// at close, retired offsets reduce a facility's shortfall before the penalty
// is computed. The package depends on domain + store only.
package offset

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// Service manages offset projects, credits, and retirements.
type Service struct {
	st *store.Store
}

// New returns an offset Service.
func New(st *store.Store) *Service { return &Service{st: st} }

// Store exposes the underlying store.
func (s *Service) Store() *store.Store { return s.st }

// CreateProject registers an offset project.
func (s *Service) CreateProject(ctx context.Context, p *domain.OffsetProject) (int64, error) {
	if err := validateProject(p); err != nil {
		return 0, err
	}
	return s.st.CreateOffsetProject(ctx, p)
}

// GetProject returns an offset project by id.
func (s *Service) GetProject(ctx context.Context, id int64) (*domain.OffsetProject, error) {
	return s.st.GetOffsetProject(ctx, id)
}

// ListProjects returns projects, optionally filtered by status.
func (s *Service) ListProjects(ctx context.Context, status string) ([]domain.OffsetProject, error) {
	return s.st.ListOffsetProjects(ctx, status)
}

// SetProjectStatus updates a project's lifecycle status.
func (s *Service) SetProjectStatus(ctx context.Context, id int64, status domain.OffsetProjectStatus) error {
	if !status.IsValid() {
		return fmt.Errorf("%w: status %s", domain.ErrInvariantViolation, status)
	}
	return s.st.SetOffsetProjectStatus(ctx, id, status)
}

// IssueCredits adds a vintage credit batch to a project. The project's
// total_issued is increased by the issued quantity. The project must be
// active (not suspended) to issue new credits.
func (s *Service) IssueCredits(ctx context.Context, projectID int64, vintageYear int, qty int64) (int64, error) {
	if qty <= 0 {
		return 0, fmt.Errorf("%w: issue qty must be positive", domain.ErrInvariantViolation)
	}
	if vintageYear <= 0 {
		return 0, fmt.Errorf("%w: vintage year required", domain.ErrInvariantViolation)
	}
	var id int64
	err := s.st.InTx(ctx, func(q store.DBTX) error {
		// Read project inside the tx (single-conn safety).
		var status string
		err := q.QueryRowContext(ctx,
			`SELECT status FROM offset_projects WHERE id = ?`, projectID).Scan(&status)
		if err != nil {
			return fmt.Errorf("%w: project %d", domain.ErrOffsetProjectNotFound, projectID)
		}
		if status != string(domain.OffsetActive) {
			return fmt.Errorf("%w: project %d status %s", domain.ErrOffsetSuspended, projectID, status)
		}
		id, err = store.CreateOffsetCreditTx(ctx, q, &domain.OffsetCredit{
			ProjectID: projectID, VintageYear: vintageYear,
			Quantity: qty, Available: qty,
		})
		if err != nil {
			return err
		}
		_, err = q.ExecContext(ctx,
			`UPDATE offset_projects SET total_issued = total_issued + ? WHERE id = ?`,
			qty, projectID)
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// ListCredits returns all credit vintages for a project.
func (s *Service) ListCredits(ctx context.Context, projectID int64) ([]domain.OffsetCredit, error) {
	return s.st.ListOffsetCreditsByProject(ctx, projectID)
}

// RetireAgainstFacility retires `qty` credits (oldest-vintage-first within a
// project) against a facility/year shortfall. The project must be active.
// Returns the actual retired quantity (clamped to available) and the
// retirement record id. The compliance close step uses SumOffsetRetired to
// reduce the shortfall before computing the penalty.
func (s *Service) RetireAgainstFacility(ctx context.Context, projectID, facilityID int64, year, qty int64, note string) (int64, int64, error) {
	if qty <= 0 {
		return 0, 0, fmt.Errorf("%w: retire qty must be positive", domain.ErrInvariantViolation)
	}
	if year <= 0 {
		return 0, 0, fmt.Errorf("%w: year required", domain.ErrInvariantViolation)
	}
	var (
		retired    int64
		retirementID int64
	)
	err := s.st.InTx(ctx, func(q store.DBTX) error {
		closed, err := store.IsYearClosedTx(ctx, q, facilityID, int(year))
		if err != nil {
			return err
		}
		if closed {
			return fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, facilityID, year)
		}
		var status string
		err = q.QueryRowContext(ctx,
			`SELECT status FROM offset_projects WHERE id = ?`, projectID).Scan(&status)
		if err != nil {
			return fmt.Errorf("%w: project %d", domain.ErrOffsetProjectNotFound, projectID)
		}
		if status == string(domain.OffsetSuspended) {
			return fmt.Errorf("%w: project %d", domain.ErrOffsetSuspended, projectID)
		}
		// Pick credit vintages oldest-first until qty is satisfied.
		rs, err := q.QueryContext(ctx, `
SELECT id, available FROM offset_credits
WHERE project_id = ? AND available > 0 ORDER BY vintage_year ASC, id ASC`, projectID)
		if err != nil {
			return fmt.Errorf("list credits: %w", err)
		}
		type cred struct {
			id  int64
			avail int64
		}
		var credits []cred
		for rs.Next() {
			var c cred
			if err := rs.Scan(&c.id, &c.avail); err != nil {
				rs.Close()
				return err
			}
			credits = append(credits, c)
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return err
		}
		remaining := qty
		var totalRetired int64
		for _, c := range credits {
			if remaining <= 0 {
				break
			}
			applied, err := store.RetireOffsetCreditTx(ctx, q, c.id, remaining)
			if err != nil {
				return err
			}
			remaining -= applied
			totalRetired += applied
		}
		if totalRetired < qty {
			return fmt.Errorf("%w: project %d has no available credits", domain.ErrOffsetInsufficient, projectID)
		}
		retired = totalRetired
		rid, err := store.CreateOffsetRetirementTx(ctx, q, &domain.OffsetRetirement{
			CreditID: credits[0].id, // first credit's id as the ref
			FacilityID: facilityID, Year: int(year), Quantity: totalRetired, Note: note,
		})
		if err != nil {
			return err
		}
		retirementID = rid
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return retired, retirementID, nil
}

// SumRetired returns the total offsets retired against a facility/year.
func (s *Service) SumRetired(ctx context.Context, facilityID int64, year int) (int64, error) {
	return store.SumOffsetRetiredByFacilityYear(ctx, s.st.DB(), facilityID, year)
}

// SumRetiredTx returns the total offsets retired against a facility/year
// using the caller's transaction handle. Compliance.Close uses this form so
// it does not try to acquire the store's single database connection again
// while its close transaction is active.
func (s *Service) SumRetiredTx(ctx context.Context, q store.DBTX, facilityID int64, year int) (int64, error) {
	return store.SumOffsetRetiredByFacilityYear(ctx, q, facilityID, year)
}

// ListRetirements returns offset retirements for a facility/year.
func (s *Service) ListRetirements(ctx context.Context, facilityID int64, year int) ([]domain.OffsetRetirement, error) {
	return s.st.ListOffsetRetirementsByFacilityYear(ctx, facilityID, year)
}

// validateProject checks the fields required at creation.
func validateProject(p *domain.OffsetProject) error {
	if p.RegistryCode == "" {
		return fmt.Errorf("%w: registry_code required", domain.ErrInvariantViolation)
	}
	if p.Name == "" {
		return fmt.Errorf("%w: name required", domain.ErrInvariantViolation)
	}
	if p.VintageYear <= 0 {
		return fmt.Errorf("%w: vintage_year required", domain.ErrInvariantViolation)
	}
	if !p.Status.IsValid() {
		p.Status = domain.OffsetRegistered // default for new projects
	}
	return nil
}
