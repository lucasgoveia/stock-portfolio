package engine

import "github.com/shopspring/decimal"

// CAPM constants: the Blume adjustment pulls a raw beta a third of the way to 1.
var (
	blumeWeight = decimal.RequireFromString("0.67")
	blumeAnchor = decimal.RequireFromString("0.33")
)

// CostOfEquityPlaces is the rounding of the rate and the adjusted beta.
const CostOfEquityPlaces = 4

// CostOfEquityResult is a cost of equity with its breakdown.
type CostOfEquityResult struct {
	Rate    decimal.Decimal // annual, as a fraction, rounded to 4 places
	RawBeta decimal.Decimal
	AdjBeta decimal.Decimal // 0.67 x raw + 0.33
	ERP     decimal.Decimal
}

// AdjustBeta applies the Blume adjustment: 0.67 x raw + 0.33.
func AdjustBeta(raw decimal.Decimal) decimal.Decimal {
	return raw.Mul(blumeWeight).Add(blumeAnchor)
}

// CostOfEquity returns adjusted beta x erp. There is deliberately no
// risk-free base and no floor: policy rates (Selic, T-bond) do not move the
// default rate, so a high-rate market does not cut fair values. All values are
// fractions except beta.
func CostOfEquity(beta, erp decimal.Decimal) CostOfEquityResult {
	adj := AdjustBeta(beta)
	return CostOfEquityResult{
		Rate: adj.Mul(erp).Round(CostOfEquityPlaces), RawBeta: beta,
		AdjBeta: adj.Round(CostOfEquityPlaces), ERP: erp,
	}
}
