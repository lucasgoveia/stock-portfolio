// Package capm derives the per-asset cost of equity used as the default
// discount rate: adjusted beta x equity risk premium (editable settings). There
// is no risk-free base and no floor, so Selic and T-bond never move it.
package capm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/lucasgoveia/stock-portfolio/internal/assets"
	"github.com/lucasgoveia/stock-portfolio/internal/engine"
	"github.com/lucasgoveia/stock-portfolio/internal/money"
	"github.com/lucasgoveia/stock-portfolio/internal/settings"
	"github.com/lucasgoveia/stock-portfolio/internal/store/db"
)

// CostOfEquity is a cost of equity with its inputs.
type CostOfEquity struct {
	Rate      money.Decimal `json:"rate" doc:"Cost of equity, annual fraction"`
	RawBeta   money.Decimal `json:"raw_beta"`
	AdjBeta   money.Decimal `json:"adj_beta" doc:"0.67 x raw beta + 0.33"`
	BetaDate  string        `json:"beta_date" doc:"Day the beta was computed"`
	BetaIndex string        `json:"beta_index" doc:"Benchmark the beta was computed against"`
	ERP       money.Decimal `json:"erp" doc:"Equity risk premium"`
}

// Params supplies the editable ERP.
type Params interface {
	Valuation(ctx context.Context) (settings.CAPMInputs, error)
}

// Service computes the cost of equity of assets.
type Service struct {
	q  *db.Queries
	ps Params
}

// New builds a Service.
func New(conn db.DBTX, ps Params) *Service { return &Service{q: db.New(conn), ps: ps} }

// ForAsset returns the asset's cost of equity. ok is false (and err nil) when
// the asset has no stored beta.
func (s *Service) ForAsset(ctx context.Context, a db.Asset) (b CostOfEquity, ok bool, err error) {
	beta, err := s.q.GetAssetBeta(ctx, a.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return b, false, nil
	}
	if err != nil {
		return b, false, fmt.Errorf("asset beta: %w", err)
	}
	bv, err := decimal.NewFromString(beta.Beta)
	if err != nil {
		return b, false, nil
	}
	v, err := s.ps.Valuation(ctx)
	if err != nil {
		return b, false, err
	}
	erp := v.ERPB3.Decimal
	if a.Market == assets.MarketUS {
		erp = v.ERPUS.Decimal
	}
	r := engine.CostOfEquity(bv, erp)
	return CostOfEquity{
		Rate: money.New(r.Rate), RawBeta: money.New(r.RawBeta), AdjBeta: money.New(r.AdjBeta),
		BetaDate: beta.ComputedOn, BetaIndex: beta.IndexCode, ERP: money.New(r.ERP),
	}, true, nil
}
