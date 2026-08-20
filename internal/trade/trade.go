// Package trade manages allowance transfers between facilities. A trade is
// created pending; settlement (via allowance.TradeSettle) moves available
// allowance from seller to buyer, marks the trade settled, and records ledger
// entries on both sides. Cross-scheme trades and insufficient-allowance
// trades are rejected at settle time.
package trade

import (
	"context"
	"fmt"

	"task125-carbonledger/internal/domain"
	"task125-carbonledger/internal/store"
)

// Service creates and settles trades.
type Service struct {
	st *store.Store
	// settleFn is injected so trade settlement can run inside the same
	// transaction as trade creation; it delegates to allowance.TradeSettle.
	settleFn func(ctx context.Context, q store.DBTX, buyer, seller *domain.Facility, year int, qty int64, tradeID int64) error
}

// New returns a trade Service. settleFn must be provided by the composition
// root (httpapi wires it to allowance.TradeSettle).
func New(st *store.Store, settleFn func(ctx context.Context, q store.DBTX, buyer, seller *domain.Facility, year int, qty int64, tradeID int64) error) *Service {
	return &Service{st: st, settleFn: settleFn}
}

// Create validates and inserts a pending trade. The buyer and seller must
// differ and (optionally) be in the same scheme; settle enforces the scheme.
func (s *Service) Create(ctx context.Context, buyerID, sellerID int64, year int, qty, price int64) (int64, error) {
	if buyerID == sellerID {
		return 0, domain.ErrSelfTrade
	}
	if qty <= 0 {
		return 0, fmt.Errorf("%w: trade qty must be positive", domain.ErrInvariantViolation)
	}
	if price < 0 {
		return 0, fmt.Errorf("%w: price must be non-negative", domain.ErrInvariantViolation)
	}
	if year <= 0 {
		return 0, fmt.Errorf("%w: year must be positive", domain.ErrInvariantViolation)
	}
	var id int64
	err := s.st.InTx(ctx, func(q store.DBTX) error {
		buyer, err := store.GetFacilityTx(ctx, q, buyerID)
		if err != nil {
			return err
		}
		seller, err := store.GetFacilityTx(ctx, q, sellerID)
		if err != nil {
			return err
		}
		if buyer.Scheme != seller.Scheme {
			return domain.ErrCrossSchemeTrade
		}
		for _, facilityID := range []int64{buyerID, sellerID} {
			closed, err := store.IsYearClosedTx(ctx, q, facilityID, year)
			if err != nil {
				return err
			}
			if closed {
				return fmt.Errorf("%w: facility %d year %d", domain.ErrYearClosed, facilityID, year)
			}
		}
		id, err = store.CreateTradeTx(ctx, q, &domain.Trade{
			BuyerFacilityID: buyerID, SellerFacilityID: sellerID, Year: year,
			Quantity: qty, Price: price, Status: domain.TradePending,
		})
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// Settle settles a pending trade via the injected settleFn (allowance.TradeSettle).
func (s *Service) Settle(ctx context.Context, id int64) error {
	return s.st.InTx(ctx, func(q store.DBTX) error {
		t, err := store.GetTradeTx(ctx, q, id)
		if err != nil {
			return err
		}
		if t.Status != domain.TradePending {
			return fmt.Errorf("%w: id %d", domain.ErrTradeAlreadySettled, id)
		}
		buyer, err := store.GetFacilityTx(ctx, q, t.BuyerFacilityID)
		if err != nil {
			return err
		}
		seller, err := store.GetFacilityTx(ctx, q, t.SellerFacilityID)
		if err != nil {
			return err
		}
		return s.settleFn(ctx, q, buyer, seller, t.Year, t.Quantity, t.ID)
	})
}

// Get returns a trade by id.
func (s *Service) Get(ctx context.Context, id int64) (*domain.Trade, error) {
	return s.st.GetTrade(ctx, id)
}

// List returns trades filtered by status.
func (s *Service) List(ctx context.Context, status string) ([]domain.Trade, error) {
	return s.st.ListTrades(ctx, status)
}
