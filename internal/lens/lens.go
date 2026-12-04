// Package lens stores the growth-quality lens inputs the investor approved,
// assembles the filing facts from the fundamentals tables and runs the pure
// engine evaluator (issue #71). It never touches the DCF or fair values.
package lens

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/lucasgoveia/stock-portfolio/internal/assets"
	"github.com/lucasgoveia/stock-portfolio/internal/engine"
	"github.com/lucasgoveia/stock-portfolio/internal/marketdata"
	"github.com/lucasgoveia/stock-portfolio/internal/store/db"
)

// Errors returned by Service.
var (
	ErrNotFound   = errors.New("lens record not found")
	ErrValidation = errors.New("lens validation error")
)

func validationf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, args...))
}

// Input statuses.
const (
	StatusDraft     = "draft"
	StatusApproved  = "approved"
	StatusDiscarded = "discarded"
)

const (
	dateLayout = "2006-01-02"
	tsLayout   = "2006-01-02T15:04:05Z"
)

// InputsVersion is one versioned set of analyst-sourced lens inputs.
type InputsVersion struct {
	ID         int64                `json:"id"`
	AssetID    int64                `json:"asset_id"`
	Version    int64                `json:"version"`
	Status     string               `json:"status" enum:"draft,approved,discarded"`
	Inputs     engine.AnalystInputs `json:"inputs"`
	CreatedAt  string               `json:"created_at"`
	ApprovedAt string               `json:"approved_at,omitempty"`
}

// Evaluation is the lens result of one asset with where it came from.
type Evaluation struct {
	AssetID int64 `json:"asset_id"`
	// SourceAssetID is the asset whose filings, estimates and price were used:
	// the underlying for a linked BDR, else the asset itself.
	SourceAssetID int64             `json:"source_asset_id"`
	EvaluatedAt   string            `json:"evaluated_at"`
	InputsID      *int64            `json:"inputs_id,omitempty"`
	InputsVersion int64             `json:"inputs_version,omitempty"`
	Premium       bool              `json:"premium"`
	Result        engine.LensResult `json:"result"`
}

// Service evaluates the lens.
type Service struct {
	q      *db.Queries
	assets *assets.Service
	params func(ctx context.Context) (engine.Params, error)
	now    func() time.Time
}

// NewService builds the service. params supplies the engine thresholds.
func NewService(conn db.DBTX, a *assets.Service, params func(ctx context.Context) (engine.Params, error), clock func() time.Time) *Service {
	if clock == nil {
		clock = time.Now
	}
	return &Service{q: db.New(conn), assets: a, params: params, now: clock}
}

// ValidateInputs checks analyst inputs before they are stored as a draft.
func ValidateInputs(in engine.AnalystInputs) error {
	if n := len(in.Peers); n != 0 && (n < 3 || n > 5) {
		return validationf("peers must be 3 to 5 competitors (got %d)", n)
	}
	switch in.DebtPurpose {
	case engine.DebtPurposeGrowth, engine.DebtPurposeBuybacks, engine.DebtPurposeDividends, engine.DebtPurposeLosses:
	default:
		return validationf("debt_purpose must be growth, buybacks, dividends or losses")
	}
	if strings.TrimSpace(in.Source) == "" {
		return validationf("source is required: every analyst number needs its source")
	}
	if in.AsOf.IsZero() || in.PeriodEnd.IsZero() {
		return validationf("as_of and period_end are required")
	}
	if in.EPSGrowth35Y != nil && in.EPSGrowth35Y.IsNegative() {
		return validationf("eps_growth_3_5y cannot be negative; leave it out when there is no estimate")
	}
	if in.EPSGrowth2Y != nil && in.EPSGrowth2Y.IsNegative() {
		return validationf("eps_growth_2y cannot be negative; leave it out when there is no estimate")
	}
	return nil
}

func toInputs(r db.LensInput) (InputsVersion, error) {
	out := InputsVersion{ID: r.ID, AssetID: r.AssetID, Version: r.Version, Status: r.Status, CreatedAt: r.CreatedAt, ApprovedAt: r.ApprovedAt}
	if err := json.Unmarshal([]byte(r.Inputs), &out.Inputs); err != nil {
		return InputsVersion{}, fmt.Errorf("decode lens inputs %d: %w", r.ID, err)
	}
	return out, nil
}

// CreateDraft stores a new draft version. Nothing uses it until it is approved.
func (s *Service) CreateDraft(ctx context.Context, assetID int64, in engine.AnalystInputs) (InputsVersion, error) {
	a, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return InputsVersion{}, err
	}
	if a.Kind == assets.KindETF {
		return InputsVersion{}, validationf("ETFs are excluded from the growth-quality lens")
	}
	if err := ValidateInputs(in); err != nil {
		return InputsVersion{}, err
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return InputsVersion{}, err
	}
	v, err := s.q.NextLensInputsVersion(ctx, assetID)
	if err != nil {
		return InputsVersion{}, fmt.Errorf("next lens version: %w", err)
	}
	row, err := s.q.CreateLensInputs(ctx, db.CreateLensInputsParams{
		AssetID: assetID, Version: v, Inputs: string(raw), CreatedAt: s.now().UTC().Format(tsLayout),
	})
	if err != nil {
		return InputsVersion{}, fmt.Errorf("create lens inputs: %w", err)
	}
	return toInputs(row)
}

func (s *Service) setStatus(ctx context.Context, id int64, to string) (InputsVersion, error) {
	cur, err := s.q.GetLensInputs(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return InputsVersion{}, ErrNotFound
	}
	if err != nil {
		return InputsVersion{}, err
	}
	if cur.Status != StatusDraft {
		return InputsVersion{}, validationf("only a draft can be %s (this one is %s)", to, cur.Status)
	}
	approvedAt := ""
	if to == StatusApproved {
		approvedAt = s.now().UTC().Format(tsLayout)
	}
	row, err := s.q.SetLensInputsStatus(ctx, db.SetLensInputsStatusParams{Status: to, ApprovedAt: approvedAt, ID: id})
	if err != nil {
		return InputsVersion{}, err
	}
	return toInputs(row)
}

// Approve marks a draft as the inputs the lens uses.
func (s *Service) Approve(ctx context.Context, id int64) (InputsVersion, error) {
	return s.setStatus(ctx, id, StatusApproved)
}

// Discard rejects a draft.
func (s *Service) Discard(ctx context.Context, id int64) (InputsVersion, error) {
	return s.setStatus(ctx, id, StatusDiscarded)
}

// ListInputs returns every version of an asset's inputs, newest first.
func (s *Service) ListInputs(ctx context.Context, assetID int64) ([]InputsVersion, error) {
	if _, err := s.assets.Get(ctx, assetID); err != nil {
		return nil, err
	}
	rows, err := s.q.ListLensInputsByAsset(ctx, assetID)
	if err != nil {
		return nil, err
	}
	out := make([]InputsVersion, 0, len(rows))
	for _, r := range rows {
		x, err := toInputs(r)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// Current evaluates the lens now without recording it.
func (s *Service) Current(ctx context.Context, assetID int64) (Evaluation, error) {
	return s.evaluate(ctx, assetID, false, "")
}

// CurrentAs evaluates the lens as if the asset were on the given sleeve, for
// example core before promoting a tactical asset. Nothing is recorded.
func (s *Service) CurrentAs(ctx context.Context, assetID int64, sleeve string) (Evaluation, error) {
	return s.evaluate(ctx, assetID, false, sleeve)
}

// Record evaluates the lens now and keeps the result in the asset's history.
func (s *Service) Record(ctx context.Context, assetID int64) (Evaluation, error) {
	return s.evaluate(ctx, assetID, true, "")
}

// History returns the recorded evaluations, newest first.
func (s *Service) History(ctx context.Context, assetID int64) ([]Evaluation, error) {
	a, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListLensResultsByAsset(ctx, assetID)
	if err != nil {
		return nil, err
	}
	out := make([]Evaluation, 0, len(rows))
	for _, r := range rows {
		e := Evaluation{AssetID: assetID, SourceAssetID: assetID, EvaluatedAt: r.EvaluatedAt, Premium: a.Premium != 0}
		if r.InputsID.Valid {
			id := r.InputsID.Int64
			e.InputsID = &id
		}
		if err := json.Unmarshal([]byte(r.Result), &e.Result); err != nil {
			return nil, fmt.Errorf("decode lens result %d: %w", r.ID, err)
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *Service) evaluate(ctx context.Context, assetID int64, record bool, sleeve string) (Evaluation, error) {
	a, err := s.assets.Get(ctx, assetID)
	if err != nil {
		return Evaluation{}, err
	}
	if sleeve != "" {
		a.Sleeve = sleeve
	}
	p, err := s.params(ctx)
	if err != nil {
		return Evaluation{}, err
	}
	now := s.now().UTC()
	// A BDR is judged on its underlying: the company's filings, estimates and
	// USD price. The BDR's BRL price would be off by FX and the BDR ratio.
	src := a.ID
	if a.UnderlyingAssetID.Valid {
		src = a.UnderlyingAssetID.Int64
	}
	ev := Evaluation{AssetID: a.ID, SourceAssetID: src, EvaluatedAt: now.Format(tsLayout), Premium: a.Premium != 0}
	ev.Result = s.run(ctx, p, a, src, now, &ev)
	if record {
		raw, err := json.Marshal(ev.Result)
		if err != nil {
			return Evaluation{}, err
		}
		params := db.CreateLensResultParams{AssetID: a.ID, EvaluatedAt: ev.EvaluatedAt, Status: ev.Result.Status, Verdict: ev.Result.Verdict, Result: string(raw)}
		if ev.InputsID != nil {
			params.InputsID = sql.NullInt64{Int64: *ev.InputsID, Valid: true}
		}
		if _, err := s.q.CreateLensResult(ctx, params); err != nil {
			return Evaluation{}, fmt.Errorf("record lens result: %w", err)
		}
	}
	return ev, nil
}

func (s *Service) run(ctx context.Context, p engine.Params, a db.Asset, src int64, now time.Time, ev *Evaluation) engine.LensResult {
	if a.Kind == assets.KindETF {
		return engine.LensNotEvaluated(a.Sleeve, "ETFs are excluded")
	}
	row, err := s.q.LatestApprovedLensInputs(ctx, a.ID)
	if errors.Is(err, sql.ErrNoRows) && src != a.ID {
		// Inputs of a BDR may live on the underlying.
		row, err = s.q.LatestApprovedLensInputs(ctx, src)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return engine.LensNotEvaluated(a.Sleeve, "no approved analyst inputs")
	}
	if err != nil {
		return engine.LensNotEvaluated(a.Sleeve, "lens inputs unavailable: "+err.Error())
	}
	in, err := toInputs(row)
	if err != nil {
		return engine.LensNotEvaluated(a.Sleeve, err.Error())
	}
	id := in.ID
	ev.InputsID, ev.InputsVersion = &id, in.Version

	facts, latest, shares, missing := s.filingFacts(ctx, src)
	if len(missing) > 0 {
		return engine.LensNotEvaluated(a.Sleeve, "filings lack "+strings.Join(missing, ", "))
	}
	px, err := s.q.LatestAssetPrice(ctx, src)
	if err != nil {
		return engine.LensNotEvaluated(a.Sleeve, "no price for the company")
	}
	price, err := decimal.NewFromString(px.Close)
	if err != nil || !price.IsPositive() {
		return engine.LensNotEvaluated(a.Sleeve, "no price for the company")
	}
	return p.EvaluateLens(engine.LensInput{
		Kind: a.Kind, Sleeve: a.Sleeve, Premium: a.Premium != 0, Price: price, MarketCap: price.Mul(shares),
		Facts: &facts, Analyst: &in.Inputs, LatestReportedPeriodEnd: latest, Now: now,
	})
}

// filingFacts assembles the hard numbers from the stored filings. missing
// lists the figures the lens needs but the filings do not have.
func (s *Service) filingFacts(ctx context.Context, assetID int64) (f engine.FilingFacts, latest time.Time, shares decimal.Decimal, missing []string) {
	rows, err := s.q.ListFundamentalFacts(ctx, assetID)
	if err != nil {
		return f, latest, shares, []string{"stored fundamentals"}
	}
	byPeriod := map[string]map[string]decimal.Decimal{}
	var ends []string
	for _, r := range rows {
		if r.PeriodType != marketdata.PeriodAnnual {
			continue
		}
		v, err := decimal.NewFromString(r.Value)
		if err != nil {
			continue
		}
		m, ok := byPeriod[r.PeriodEnd]
		if !ok {
			m = map[string]decimal.Decimal{}
			byPeriod[r.PeriodEnd] = m
			ends = append(ends, r.PeriodEnd)
		}
		m[r.Concept] = v
	}
	sortDesc(ends)
	if len(ends) == 0 {
		return f, latest, shares, []string{"annual statements"}
	}
	cur := byPeriod[ends[0]]
	at := func(i int, concept string) (decimal.Decimal, bool) {
		if i >= len(ends) {
			return decimal.Zero, false
		}
		v, ok := byPeriod[ends[i]][concept]
		return v, ok
	}
	need := func(concept, label string) decimal.Decimal {
		v, ok := cur[concept]
		if !ok {
			missing = append(missing, label)
		}
		return v
	}
	f.NetIncomeGAAP = need(marketdata.ConceptNetIncome, "net income")
	f.PreTaxIncome = need(marketdata.ConceptPretaxIncome, "pre-tax income")
	f.OperatingCashFlow = need(marketdata.ConceptOCF, "operating cash flow")
	f.Capex = need(marketdata.ConceptCapex, "capex")
	f.DandA = need(marketdata.ConceptDA, "depreciation and amortization")
	f.Cash = cur[marketdata.ConceptCash]
	f.TotalDebt = cur[marketdata.ConceptDebt]
	f.InterestExpense = cur[marketdata.ConceptInterest]
	f.Revenue = need(marketdata.ConceptRevenue, "revenue")

	if n, ok := cur[marketdata.ConceptSharesDilAvg]; ok {
		f.DilutedSharesNow = n
		shares = n
	} else if n, ok := cur[marketdata.ConceptShares]; ok {
		f.DilutedSharesNow, shares = n, n
	} else {
		missing = append(missing, "share count")
	}
	if n, ok := at(3, marketdata.ConceptSharesDilAvg); ok {
		f.DilutedShares3YAgo = n
	} else if n, ok := at(3, marketdata.ConceptShares); ok {
		f.DilutedShares3YAgo = n
	}

	growth := func(concept string) decimal.Decimal {
		now, ok1 := at(0, concept)
		prev, ok2 := at(1, concept)
		if !ok1 || !ok2 || !prev.IsPositive() {
			return decimal.Zero
		}
		return now.Div(prev).Sub(decimal.NewFromInt(1))
	}
	f.OperatingIncomeGrowth = growth(marketdata.ConceptEBIT)
	f.NetIncomeGrowth = growth(marketdata.ConceptNetIncome)

	if r0, ok := at(0, marketdata.ConceptRevenue); ok {
		if r2, ok := at(2, marketdata.ConceptRevenue); ok && r2.IsPositive() && r0.IsPositive() {
			g := math.Sqrt(r0.Div(r2).InexactFloat64()) - 1
			f.Revenue2YGrowth = decimal.NewFromFloat(g).Round(10)
		} else {
			missing = append(missing, "two years of annual revenue")
		}
	}
	for i := range ends {
		ni, ok := at(i, marketdata.ConceptNetIncome)
		if !ok || !ni.IsPositive() {
			break
		}
		f.PositiveGAAPYears++
	}
	if t, err := time.Parse(dateLayout, ends[0]); err == nil {
		latest = t
	}
	// Optional: only the last PEG growth fallback, so never listed as missing.
	f.EPSGrowthHistorical = historicalGrowth(rows)

	// Quarterly: trailing four quarters against the four before, and the
	// newest quarter on file.
	qs, err := s.q.ListFundamentalQuarters(ctx, assetID)
	if err == nil && len(qs) > 0 {
		if t, err := time.Parse(dateLayout, qs[len(qs)-1].PeriodEnd); err == nil && t.After(latest) {
			latest = t
		}
		if len(qs) >= 8 {
			var cur4, prev4 decimal.Decimal
			okAll := true
			for i, q := range qs[len(qs)-8:] {
				v, err := decimal.NewFromString(q.Revenue)
				if err != nil {
					okAll = false
					break
				}
				if i < 4 {
					prev4 = prev4.Add(v)
				} else {
					cur4 = cur4.Add(v)
				}
			}
			if okAll && prev4.IsPositive() {
				f.Revenue4QGrowth = cur4.Div(prev4).Sub(decimal.NewFromInt(1))
				f.Revenue = cur4
			} else {
				missing = append(missing, "eight quarters of revenue")
			}
		} else {
			missing = append(missing, "eight quarters of revenue")
		}
	} else {
		missing = append(missing, "quarterly revenue")
	}
	return f, latest, shares, missing
}

// historicalGrowth feeds the annual net income of the stored facts to
// engine.HistoricalGrowth.
func historicalGrowth(rows []db.FundamentalFact) *decimal.Decimal {
	var years []engine.AnnualNetIncome
	for _, r := range rows {
		if r.PeriodType != marketdata.PeriodAnnual || r.Concept != marketdata.ConceptNetIncome {
			continue
		}
		end, err1 := time.Parse(dateLayout, r.PeriodEnd)
		v, err2 := decimal.NewFromString(r.Value)
		if err1 != nil || err2 != nil {
			continue
		}
		years = append(years, engine.AnnualNetIncome{End: end, NetIncome: v})
	}
	return engine.HistoricalGrowth(years)
}

// HistoricalGrowth is the PEG growth fallback of an asset from its stored
// annual statements (engine.FilingFacts.EPSGrowthHistorical); nil when the
// history does not allow it.
func (s *Service) HistoricalGrowth(ctx context.Context, assetID int64) (*decimal.Decimal, error) {
	rows, err := s.q.ListFundamentalFacts(ctx, assetID)
	if err != nil {
		return nil, fmt.Errorf("list fundamentals: %w", err)
	}
	return historicalGrowth(rows), nil
}

func sortDesc(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] > s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// CreateApproved stores inputs the investor has just approved (for example by
// approving a part of an analyst run) and returns the new version's id.
func (s *Service) CreateApproved(ctx context.Context, assetID int64, in engine.AnalystInputs) (int64, error) {
	d, err := s.CreateDraft(ctx, assetID, in)
	if err != nil {
		return 0, err
	}
	a, err := s.Approve(ctx, d.ID)
	if err != nil {
		return 0, err
	}
	return a.ID, nil
}
