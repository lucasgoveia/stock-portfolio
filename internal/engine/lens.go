package engine

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/shopspring/decimal"
)

// Lens statuses, tracks, results and verdicts.
const (
	LensStatusEvaluated    = "evaluated"
	LensStatusNotEvaluated = "not_evaluated"

	LensTrackCore = "core"
	LensTrackBet  = "bet"

	LensPass  = "pass"
	LensWatch = "watch"
	LensFail  = "fail"
	// LensUnavailable is a valuation result only: the multiple cannot be computed.
	LensUnavailable = "unavailable"

	LensBuyZone = "buy_zone"
	LensHold    = "hold"
	LensAvoid   = "avoid"

	LensValPEG   = "peg"
	LensValFwdPS = "fwd_ps"

	DebtGood = "good"
	DebtBad  = "bad"

	DebtPurposeGrowth    = "growth"
	DebtPurposeBuybacks  = "buybacks"
	DebtPurposeDividends = "dividends"
	DebtPurposeLosses    = "losses"

	// PEG growth sources, best first (see PEGGrowth). GrowthManual is only for
	// a value the investor typed into a PEG fair value.
	GrowthConsensus35Y = "consensus_3_5y"
	GrowthConsensus2Y  = "consensus_2y"
	GrowthHistorical   = "historical"
	GrowthManual       = "manual"
)

// FilingFacts are hard numbers from SEC/CVM filings, never from the LLM.
// Growth rates are fractions. Capex and MaintenanceCapex are positive outflows.
type FilingFacts struct {
	Revenue4QGrowth       decimal.Decimal  `json:"revenue_4q_growth"` // last four quarters vs the prior four
	Revenue2YGrowth       decimal.Decimal  `json:"revenue_2y_growth"` // last two years, annualized
	NetIncomeGAAP         decimal.Decimal  `json:"net_income_gaap"`
	PreTaxIncome          decimal.Decimal  `json:"pre_tax_income"`
	OperatingIncomeGrowth decimal.Decimal  `json:"operating_income_growth"`
	NetIncomeGrowth       decimal.Decimal  `json:"net_income_growth"`
	DilutedShares3YAgo    decimal.Decimal  `json:"diluted_shares_3y_ago"`
	DilutedSharesNow      decimal.Decimal  `json:"diluted_shares_now"`
	Revenue               decimal.Decimal  `json:"revenue"` // trailing twelve months
	TotalDebt             decimal.Decimal  `json:"total_debt"`
	Cash                  decimal.Decimal  `json:"cash"`
	OperatingCashFlow     decimal.Decimal  `json:"operating_cash_flow"`
	Capex                 decimal.Decimal  `json:"capex"`
	DandA                 decimal.Decimal  `json:"d_and_a"`
	MaintenanceCapex      *decimal.Decimal `json:"maintenance_capex,omitempty"` // nil when undisclosed: D&A is used and labelled estimated
	InterestExpense       decimal.Decimal  `json:"interest_expense"`
	PositiveGAAPYears     int              `json:"positive_gaap_years"`
	// EPSGrowthHistorical is the PEG growth of last resort: annualized net
	// income growth from the annual statements (see HistoricalGrowth). Net
	// income stands in for EPS because stored per-share figures and share counts
	// are not split-adjusted across years. nil when the history does not allow it.
	EPSGrowthHistorical *decimal.Decimal `json:"eps_growth_historical,omitempty"`
}

// AnnualNetIncome is the net income of one fiscal year.
type AnnualNetIncome struct {
	End       time.Time
	NetIncome decimal.Decimal
}

// HistoricalGrowth is the annualized net income growth ending at the newest
// fiscal year, over the longest window of up to 5 years and at least 3 (with a
// few weeks of tolerance for 52/53-week fiscal years). It is nil when the
// history is shorter than that or either end of the window is not positive; a
// later, positive start is not searched for, because starting just after a
// loss would inflate the growth. The result may be zero or negative.
func HistoricalGrowth(years []AnnualNetIncome) *decimal.Decimal {
	const yearDays, tolerance, minYears, maxYears = 365.25, 0.1, 3, 5
	if len(years) < 2 {
		return nil
	}
	ys := append([]AnnualNetIncome(nil), years...)
	sort.Slice(ys, func(i, j int) bool { return ys[i].End.Before(ys[j].End) })
	last := ys[len(ys)-1]
	for _, first := range ys {
		span := last.End.Sub(first.End).Hours() / 24 / yearDays
		if span > maxYears+tolerance {
			continue
		}
		if span < minYears-tolerance || !first.NetIncome.IsPositive() || !last.NetIncome.IsPositive() {
			return nil
		}
		ratio := last.NetIncome.Div(first.NetIncome).InexactFloat64()
		g := decimal.NewFromFloat(math.Pow(ratio, 1/math.Round(span)) - 1).Round(10)
		return &g
	}
	return nil
}

// PEGGrowth picks the annual EPS growth (a fraction) behind the PEG ratio and
// the PEG fair value, and names its source: the consensus 3 to 5 year estimate,
// else the consensus 2 year estimate, else historical growth from the filings.
// Only a positive value counts: a missing, zero or negative figure on one tier,
// including a 3 to 5 year estimate of zero, falls through to the next. ok is
// false when no tier has one. Either argument may be nil.
func PEGGrowth(a *AnalystInputs, f *FilingFacts) (growth decimal.Decimal, source string, ok bool) {
	type tier struct {
		v      *decimal.Decimal
		source string
	}
	var tiers []tier
	if a != nil {
		tiers = append(tiers, tier{a.EPSGrowth35Y, GrowthConsensus35Y}, tier{a.EPSGrowth2Y, GrowthConsensus2Y})
	}
	if f != nil {
		tiers = append(tiers, tier{f.EPSGrowthHistorical, GrowthHistorical})
	}
	for _, t := range tiers {
		if t.v != nil && t.v.IsPositive() {
			return *t.v, t.source, true
		}
	}
	return decimal.Decimal{}, "", false
}

// GrowthSourceLabel describes a PEG growth source in words.
func GrowthSourceLabel(source string) string {
	switch source {
	case GrowthConsensus35Y:
		return "consensus 3-5 year EPS growth"
	case GrowthConsensus2Y:
		return "consensus 2-year EPS growth"
	case GrowthHistorical:
		return "historical net income growth"
	case GrowthManual:
		return "manually entered growth"
	}
	return source
}

// LensPeer is one approved competitor.
type LensPeer struct {
	Name     string          `json:"name"`
	Growth4Q decimal.Decimal `json:"growth_4q"`
	Growth2Y decimal.Decimal `json:"growth_2y"`
}

// AnalystInputs are analyst-researched numbers the investor approved. Each
// carries its source. Pointers are nil when the analyst found nothing.
type AnalystInputs struct {
	Peers                []LensPeer       `json:"peers"` // 3 to 5
	NormalizedNetIncome  decimal.Decimal  `json:"normalized_net_income"`
	UnusualItems         decimal.Decimal  `json:"unusual_items"`
	SBC                  decimal.Decimal  `json:"sbc"`
	GrossMargin          decimal.Decimal  `json:"gross_margin"`
	ForwardEPS           decimal.Decimal  `json:"forward_eps"`
	EPSGrowth35Y         *decimal.Decimal `json:"eps_growth_3_5y,omitempty"` // nil: no multi-year estimate
	EPSGrowth2Y          *decimal.Decimal `json:"eps_growth_2y,omitempty"`   // consensus 2 year growth, annualized; nil: none
	ForwardRevenueNTM    *decimal.Decimal `json:"forward_revenue_ntm,omitempty"`
	OrganicGrowth        decimal.Decimal  `json:"organic_growth"`
	AcquiredRevenueShare decimal.Decimal  `json:"acquired_revenue_share"`
	GrowthCapex          *decimal.Decimal `json:"growth_capex,omitempty"` // nil: Capex minus maintenance capex
	DebtPurpose          string           `json:"debt_purpose"`           // DebtPurpose* constants
	Source               string           `json:"source"`
	AsOf                 time.Time        `json:"as_of"`
	PeriodEnd            time.Time        `json:"period_end"` // latest reported quarter the inputs cover
}

// LensInput is everything the lens needs. Price must be in the same currency
// as the analyst estimates (the underlying's price for a BDR).
type LensInput struct {
	Kind                    string // "stock", "bdr" or "etf"
	Sleeve                  string // "core" or "tactical"
	Premium                 bool   // investor flag: PEG limit rises to PEGPremiumLimit
	Price                   decimal.Decimal
	MarketCap               decimal.Decimal
	Facts                   *FilingFacts
	Analyst                 *AnalystInputs
	LatestReportedPeriodEnd time.Time // newest quarter on file
	Now                     time.Time
}

// LensStep is one pass/watch/fail check with a one-line reason.
type LensStep struct {
	Name    string            `json:"name"`
	Result  string            `json:"result"`
	Reason  string            `json:"reason"`
	Numbers map[string]string `json:"numbers,omitempty"`
}

// LensValuation is the market-based valuation check.
type LensValuation struct {
	Kind      string           `json:"kind"` // peg or fwd_ps
	Value     *decimal.Decimal `json:"value,omitempty"`
	Limit     decimal.Decimal  `json:"limit"`
	Result    string           `json:"result"` // pass, fail or unavailable
	Reason    string           `json:"reason"`
	Overshoot *decimal.Decimal `json:"overshoot,omitempty"` // value/limit - 1 when computable
}

// LensHints are suggestions only; the lens never acts on them.
type LensHints struct {
	SuggestTactical     bool `json:"suggest_tactical"`
	QualifiesForPremium bool `json:"qualifies_for_premium"`
}

// LensResult is the lens output.
type LensResult struct {
	Status    string        `json:"status"`
	Reason    string        `json:"reason,omitempty"` // why not evaluated
	Track     string        `json:"track"`
	Steps     []LensStep    `json:"steps"`
	Valuation LensValuation `json:"valuation"`
	Verdict   string        `json:"verdict,omitempty"`
	Stale     bool          `json:"stale"`
	Hints     LensHints     `json:"hints"`

	ReportedFCF               decimal.Decimal  `json:"reported_fcf"`
	OwnerFCF                  decimal.Decimal  `json:"owner_fcf"`
	MaintenanceCapexEstimated bool             `json:"maintenance_capex_estimated"`
	DebtClass                 string           `json:"debt_class,omitempty"`
	ForwardPE                 *decimal.Decimal `json:"forward_pe,omitempty"`
	PEG                       *decimal.Decimal `json:"peg,omitempty"`
	// PEGGrowth and PEGGrowthSource are the growth PEGGrowth resolved. The core
	// track divides by it; the bet track only reports it, for a PEG fair value.
	PEGGrowth       *decimal.Decimal `json:"peg_growth,omitempty"`
	PEGGrowthSource string           `json:"peg_growth_source,omitempty" enum:"consensus_3_5y,consensus_2y,historical"`
}

func lensNotEvaluated(track, reason string) LensResult {
	return LensResult{Status: LensStatusNotEvaluated, Reason: reason, Track: track, Steps: []LensStep{}}
}

// EvaluateLens is the growth-quality lens: a pure function, independent of
// the DCF. Rules:
//
//   - ETFs, missing facts/analyst inputs and stale inputs (older than
//     LensStaleDays, or a newer reported quarter than the inputs cover) are
//     not evaluated. Core needs a positive forward EPS and a growth figure for
//     PEG (see PEGGrowth: consensus 3-5 years, else consensus 2 years, else
//     historical growth from filings); tactical needs next-twelve-month revenue.
//   - Core track: market share, earnings quality, dilution and debt, then PEG.
//     Tactical ("bet") track: market share, bet checks, dilution and debt,
//     then growth-adjusted forward P/S.
//   - Verdict: avoid when two or more steps fail or valuation overshoots its
//     limit by more than LensAvoidMargin; buy_zone when no step fails and the
//     valuation passes (watch steps are allowed); hold otherwise.
func (p Params) EvaluateLens(in LensInput) LensResult {
	track := LensTrackCore
	if in.Sleeve == "tactical" {
		track = LensTrackBet
	}
	if in.Kind == "etf" {
		return lensNotEvaluated(track, "ETFs are excluded")
	}
	if in.Facts == nil || in.Analyst == nil {
		return lensNotEvaluated(track, "no approved analyst inputs")
	}
	f, a := in.Facts, in.Analyst
	if in.Now.After(a.AsOf.AddDate(0, 0, p.LensStaleDays)) ||
		(!in.LatestReportedPeriodEnd.IsZero() && in.LatestReportedPeriodEnd.After(a.PeriodEnd)) {
		r := lensNotEvaluated(track, "stale")
		r.Stale = true
		return r
	}
	growth, source, hasGrowth := PEGGrowth(a, f)
	if track == LensTrackCore {
		if !a.ForwardEPS.IsPositive() {
			return lensNotEvaluated(track, "no forward EPS estimate")
		}
		if !hasGrowth {
			return lensNotEvaluated(track, "no growth estimate")
		}
	} else if a.ForwardRevenueNTM == nil || !a.ForwardRevenueNTM.IsPositive() {
		return lensNotEvaluated(track, "no forward revenue estimate")
	}

	r := LensResult{Status: LensStatusEvaluated, Track: track}
	if hasGrowth {
		r.PEGGrowth, r.PEGGrowthSource = &growth, source
	}
	r.fcf(f)

	r.Steps = append(r.Steps, p.marketShareStep(f, a))
	if track == LensTrackCore {
		r.Steps = append(r.Steps, p.earningsQualityStep(f, a))
	} else {
		r.Steps = append(r.Steps, p.betChecksStep(a))
	}
	r.Steps = append(r.Steps, p.dilutionDebtStep(&r, f, a))

	if track == LensTrackCore {
		p.pegValuation(&r, in)
	} else {
		p.fwdPSValuation(&r, in)
	}

	// Verdict.
	fails := 0
	for _, s := range r.Steps {
		if s.Result == LensFail {
			fails++
		}
	}
	switch {
	case fails >= 2 || (r.Valuation.Overshoot != nil && r.Valuation.Overshoot.GreaterThan(p.LensAvoidMargin)):
		r.Verdict = LensAvoid
	case fails == 0 && r.Valuation.Result == LensPass:
		r.Verdict = LensBuyZone
	default:
		r.Verdict = LensHold
	}

	// Hints.
	if track == LensTrackCore {
		r.Hints.SuggestTactical = f.PositiveGAAPYears < p.LensCoreMinPositiveYears || !f.NetIncomeGAAP.IsPositive()
		// Premium: market share, earnings quality and dilution/debt all pass and
		// PEG sits above the standard limit but within the premium limit.
		if !in.Premium && r.PEG != nil && r.PEG.GreaterThan(p.PEGLimit) && r.PEG.LessThanOrEqual(p.PEGPremiumLimit) {
			all := true
			for _, s := range r.Steps {
				all = all && s.Result == LensPass
			}
			r.Hints.QualifiesForPremium = all
		}
	}
	return r
}

func worst(a, b string) string {
	rank := map[string]int{LensPass: 0, LensWatch: 1, LensFail: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func pct(x decimal.Decimal) string { return x.Mul(decimal.NewFromInt(100)).StringFixed(2) + "%" }

func (r *LensResult) fcf(f *FilingFacts) {
	maint := f.DandA
	r.MaintenanceCapexEstimated = f.MaintenanceCapex == nil
	if f.MaintenanceCapex != nil {
		maint = *f.MaintenanceCapex
	}
	r.ReportedFCF = f.OperatingCashFlow.Sub(f.Capex)
	r.OwnerFCF = f.OperatingCashFlow.Sub(maint)
}

// Market share: the worse of the 4-quarter and 2-year company growth against
// the peer median. diff > 0 pass; -band <= diff <= 0 watch; diff < -band fail.
func (p Params) marketShareStep(f *FilingFacts, a *AnalystInputs) LensStep {
	s := LensStep{Name: "market_share"}
	var g4, g2 []decimal.Decimal
	names := make([]string, 0, len(a.Peers))
	for _, pe := range a.Peers {
		g4 = append(g4, pe.Growth4Q)
		g2 = append(g2, pe.Growth2Y)
		names = append(names, pe.Name)
	}
	m4, m2 := median(g4), median(g2)
	res := func(g, m decimal.Decimal) string {
		diff := g.Sub(m)
		switch {
		case diff.IsPositive():
			return LensPass
		case diff.GreaterThanOrEqual(p.MarketShareWatchBand.Neg()):
			return LensWatch
		}
		return LensFail
	}
	r4, r2 := res(f.Revenue4QGrowth, m4), res(f.Revenue2YGrowth, m2)
	s.Result = worst(r4, r2)
	s.Numbers = map[string]string{
		"company_growth_4q": pct(f.Revenue4QGrowth), "peer_median_4q": pct(m4),
		"company_growth_2y": pct(f.Revenue2YGrowth), "peer_median_2y": pct(m2),
		"peers": fmt.Sprint(names),
	}
	switch s.Result {
	case LensPass:
		s.Reason = fmt.Sprintf("growing faster than the peer median (4Q %s vs %s, 2Y %s vs %s)", pct(f.Revenue4QGrowth), pct(m4), pct(f.Revenue2YGrowth), pct(m2))
	case LensWatch:
		s.Reason = fmt.Sprintf("within %s of the peer median or level with it (4Q %s vs %s, 2Y %s vs %s)", pct(p.MarketShareWatchBand), pct(f.Revenue4QGrowth), pct(m4), pct(f.Revenue2YGrowth), pct(m2))
	default:
		s.Reason = fmt.Sprintf("losing share: growing slower than the peer median (4Q %s vs %s, 2Y %s vs %s)", pct(f.Revenue4QGrowth), pct(m4), pct(f.Revenue2YGrowth), pct(m2))
	}
	return s
}

func median(xs []decimal.Decimal) decimal.Decimal {
	if len(xs) == 0 {
		return zero
	}
	c := append([]decimal.Decimal(nil), xs...)
	sort.Slice(c, func(i, j int) bool { return c[i].LessThan(c[j]) })
	n := len(c)
	if n%2 == 1 {
		return c[n/2]
	}
	return c[n/2-1].Add(c[n/2]).Div(decimal.NewFromInt(2))
}

// ratioOrOne is |num|/|den|, 0 when both are 0 and 1 (100%) when only the
// denominator is 0.
func ratioOrOne(num, den decimal.Decimal) decimal.Decimal {
	if den.IsZero() {
		if num.IsZero() {
			return zero
		}
		return decimal.NewFromInt(1)
	}
	return num.Abs().Div(den.Abs())
}

// Earnings quality (core only): gap = |normalized - GAAP| / |normalized| and
// unusual share = |unusual items| / |pre-tax income|. Both at or under
// EarningsQualityPass pass; at or under EarningsQualityWatch watch; else fail.
// Net income growth against operating income growth is reported, not graded.
func (p Params) earningsQualityStep(f *FilingFacts, a *AnalystInputs) LensStep {
	gap := ratioOrOne(a.NormalizedNetIncome.Sub(f.NetIncomeGAAP), a.NormalizedNetIncome)
	unusual := ratioOrOne(a.UnusualItems, f.PreTaxIncome)
	grade := func(x decimal.Decimal) string {
		switch {
		case x.LessThanOrEqual(p.EarningsQualityPass):
			return LensPass
		case x.LessThanOrEqual(p.EarningsQualityWatch):
			return LensWatch
		}
		return LensFail
	}
	gr, ur := grade(gap), grade(unusual)
	s := LensStep{Name: "earnings_quality", Result: worst(gr, ur), Numbers: map[string]string{
		"gaap_net_income": f.NetIncomeGAAP.String(), "normalized_net_income": a.NormalizedNetIncome.String(),
		"gaap_vs_normalized_gap": pct(gap), "unusual_items_share_of_pretax": pct(unusual),
		"net_income_growth": pct(f.NetIncomeGrowth), "operating_income_growth": pct(f.OperatingIncomeGrowth),
	}}
	switch {
	case s.Result == LensPass:
		s.Reason = fmt.Sprintf("GAAP vs normalized gap %s and unusual items %s of pre-tax income", pct(gap), pct(unusual))
	case gr == s.Result && ur == s.Result:
		s.Reason = fmt.Sprintf("GAAP vs normalized gap %s and unusual items %s of pre-tax income are both over the limit", pct(gap), pct(unusual))
	case gr == s.Result:
		s.Reason = fmt.Sprintf("GAAP vs normalized net income gap is %s", pct(gap))
	default:
		s.Reason = fmt.Sprintf("unusual items are %s of pre-tax income", pct(unusual))
	}
	return s
}

// Bet checks (tactical, in place of earnings quality): fail when organic
// growth is under BetMinOrganicGrowth or gross margin under BetMinGrossMargin;
// otherwise pass. Acquired revenue share is reported.
func (p Params) betChecksStep(a *AnalystInputs) LensStep {
	s := LensStep{Name: "bet_checks", Result: LensPass, Numbers: map[string]string{
		"organic_growth": pct(a.OrganicGrowth), "gross_margin": pct(a.GrossMargin),
		"acquired_revenue_share": pct(a.AcquiredRevenueShare),
	}}
	lowG, lowM := a.OrganicGrowth.LessThan(p.BetMinOrganicGrowth), a.GrossMargin.LessThan(p.BetMinGrossMargin)
	switch {
	case lowG && lowM:
		s.Result = LensFail
		s.Reason = fmt.Sprintf("organic growth %s is under %s and gross margin %s is under %s", pct(a.OrganicGrowth), pct(p.BetMinOrganicGrowth), pct(a.GrossMargin), pct(p.BetMinGrossMargin))
	case lowG:
		s.Result = LensFail
		s.Reason = fmt.Sprintf("organic growth %s is under %s (acquired revenue share %s)", pct(a.OrganicGrowth), pct(p.BetMinOrganicGrowth), pct(a.AcquiredRevenueShare))
	case lowM:
		s.Result = LensFail
		s.Reason = fmt.Sprintf("gross margin %s is under %s", pct(a.GrossMargin), pct(p.BetMinGrossMargin))
	default:
		s.Reason = fmt.Sprintf("organic growth %s, gross margin %s, acquired revenue share %s", pct(a.OrganicGrowth), pct(a.GrossMargin), pct(a.AcquiredRevenueShare))
	}
	return s
}

// Dilution and debt: the worst of (a) annualized diluted share growth over 3
// years ((now/ago)^(1/3)-1; pass <= DilutionPass, watch <= DilutionWatch, else
// fail; watch when the share history is missing), (b) SBC over revenue above
// SBCMaxRevenue (fail), and (c) debt. Debt is good when its purpose is growth,
// owner FCF is positive and covers interest, and total debt is at most
// DebtMaxOwnerFCFMultiple times owner FCF; any debt that is not good fails;
// no debt passes. Owner FCF = operating cash flow minus maintenance capex
// (D&A, flagged estimated, when undisclosed).
func (p Params) dilutionDebtStep(r *LensResult, f *FilingFacts, a *AnalystInputs) LensStep {
	s := LensStep{Name: "dilution_debt", Result: LensPass, Numbers: map[string]string{}}
	var reasons []string
	add := func(res, why string) {
		if res != LensPass {
			reasons = append(reasons, why)
		}
		s.Result = worst(s.Result, res)
	}

	// (a) dilution.
	if f.DilutedShares3YAgo.IsPositive() && f.DilutedSharesNow.IsPositive() {
		ratio, _ := f.DilutedSharesNow.Div(f.DilutedShares3YAgo).Float64()
		g := decimal.NewFromFloat(math.Pow(ratio, 1.0/3.0) - 1).Round(10)
		s.Numbers["annual_share_growth_3y"] = pct(g)
		switch {
		case g.LessThanOrEqual(p.DilutionPass):
			add(LensPass, "")
		case g.LessThanOrEqual(p.DilutionWatch):
			add(LensWatch, fmt.Sprintf("diluted shares grow %s a year", pct(g)))
		default:
			add(LensFail, fmt.Sprintf("diluted shares grow %s a year", pct(g)))
		}
	} else {
		s.Numbers["annual_share_growth_3y"] = "unavailable"
		add(LensWatch, "no diluted share history")
	}

	// (b) SBC.
	sbc := zero
	if f.Revenue.IsPositive() {
		sbc = a.SBC.Div(f.Revenue)
	}
	s.Numbers["sbc_share_of_revenue"] = pct(sbc)
	if sbc.GreaterThan(p.SBCMaxRevenue) {
		add(LensFail, fmt.Sprintf("stock-based compensation is %s of revenue", pct(sbc)))
	}

	// (c) debt.
	fcfLabel := "owner_fcf"
	if r.MaintenanceCapexEstimated {
		fcfLabel = "owner_fcf (estimated maintenance capex)"
	}
	s.Numbers["cash"], s.Numbers["total_debt"] = f.Cash.String(), f.TotalDebt.String()
	s.Numbers["reported_fcf"], s.Numbers[fcfLabel] = r.ReportedFCF.String(), r.OwnerFCF.String()
	growthCapex := a.GrowthCapex
	if growthCapex == nil {
		maint := f.OperatingCashFlow.Sub(r.OwnerFCF)
		g := decimal.Max(zero, f.Capex.Sub(maint))
		growthCapex = &g
	}
	s.Numbers["growth_capex"] = growthCapex.String()
	good := a.DebtPurpose == DebtPurposeGrowth && r.OwnerFCF.IsPositive() &&
		r.OwnerFCF.GreaterThanOrEqual(f.InterestExpense) &&
		f.TotalDebt.LessThanOrEqual(r.OwnerFCF.Mul(p.DebtMaxOwnerFCFMultiple))
	r.DebtClass = DebtBad
	if good || !f.TotalDebt.IsPositive() {
		r.DebtClass = DebtGood
	}
	s.Numbers["debt_class"] = r.DebtClass
	if f.TotalDebt.IsPositive() && !good {
		add(LensFail, fmt.Sprintf("bad debt: %s against cash %s (purpose %q, owner FCF %s)", f.TotalDebt, f.Cash, a.DebtPurpose, r.OwnerFCF))
	}

	switch {
	case len(reasons) == 0 && !f.TotalDebt.IsPositive():
		s.Reason = fmt.Sprintf("share dilution and compensation in range, no debt (cash %s)", f.Cash)
	case len(reasons) == 0:
		s.Reason = fmt.Sprintf("share dilution and compensation in range, good debt %s against cash %s", f.TotalDebt, f.Cash)
	default:
		s.Reason = joinReasons(reasons)
	}
	return s
}

func joinReasons(rs []string) string {
	out := ""
	for i, x := range rs {
		if i > 0 {
			out += "; "
		}
		out += x
	}
	return out
}

func overshoot(value, limit decimal.Decimal) *decimal.Decimal {
	o := value.Div(limit).Sub(decimal.NewFromInt(1))
	return &o
}

// pegValuation: forward P/E = price / forward EPS; PEG = P/E divided by the
// growth PEGGrowth resolved (r.PEGGrowth), in percent (growth 0.20 and P/E 20
// give PEG 1.0). Passes at or under the limit (PEGLimit, PEGPremiumLimit with
// Premium).
func (p Params) pegValuation(r *LensResult, in LensInput) {
	a := in.Analyst
	limit := p.PEGLimit
	if in.Premium {
		limit = p.PEGPremiumLimit
	}
	pe := in.Price.Div(a.ForwardEPS)
	peg := pe.Div(r.PEGGrowth.Mul(decimal.NewFromInt(100)))
	basis := fmt.Sprintf("forward P/E %s, %s %s", pe.StringFixed(1), GrowthSourceLabel(r.PEGGrowthSource), pct(*r.PEGGrowth))
	r.ForwardPE, r.PEG = &pe, &peg
	v := LensValuation{Kind: LensValPEG, Value: &peg, Limit: limit, Overshoot: overshoot(peg, limit)}
	if peg.LessThanOrEqual(limit) {
		v.Result = LensPass
		v.Reason = fmt.Sprintf("PEG %s is within the %s limit (%s)", peg.StringFixed(2), limit, basis)
	} else {
		v.Result = LensFail
		v.Reason = fmt.Sprintf("PEG %s is above the %s limit (%s)", peg.StringFixed(2), limit, basis)
	}
	r.Valuation = v
}

// fwdPSValuation: forward P/S = market cap / next-twelve-month revenue; the
// ratio is forward P/S divided by organic growth in percent and must be at or
// under BetMaxFwdPSPerGrowth. Organic growth at or under zero fails.
func (p Params) fwdPSValuation(r *LensResult, in LensInput) {
	a := in.Analyst
	ps := in.MarketCap.Div(*a.ForwardRevenueNTM)
	if a.ForwardEPS.IsPositive() {
		pe := in.Price.Div(a.ForwardEPS)
		r.ForwardPE = &pe
	}
	v := LensValuation{Kind: LensValFwdPS, Limit: p.BetMaxFwdPSPerGrowth}
	if !a.OrganicGrowth.IsPositive() {
		v.Result = LensFail
		v.Reason = fmt.Sprintf("forward P/S %s cannot be tied to growth: organic growth is not positive", ps.StringFixed(2))
		r.Valuation = v
		return
	}
	ratio := ps.Div(a.OrganicGrowth.Mul(decimal.NewFromInt(100)))
	v.Value, v.Overshoot = &ratio, overshoot(ratio, p.BetMaxFwdPSPerGrowth)
	if ratio.LessThanOrEqual(p.BetMaxFwdPSPerGrowth) {
		v.Result = LensPass
		v.Reason = fmt.Sprintf("forward P/S %s per point of organic growth is %s, within %s", ps.StringFixed(2), ratio.StringFixed(2), p.BetMaxFwdPSPerGrowth)
	} else {
		v.Result = LensFail
		v.Reason = fmt.Sprintf("forward P/S %s per point of organic growth is %s, above %s", ps.StringFixed(2), ratio.StringFixed(2), p.BetMaxFwdPSPerGrowth)
	}
	r.Valuation = v
}

// LensNotEvaluated builds a not-evaluated result for callers that cannot
// assemble the lens input (for example, filings lack a needed figure).
func LensNotEvaluated(sleeve, reason string) LensResult {
	track := LensTrackCore
	if sleeve == "tactical" {
		track = LensTrackBet
	}
	return lensNotEvaluated(track, reason)
}
