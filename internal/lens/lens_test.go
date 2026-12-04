package lens

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/lucasgoveia/stock-portfolio/internal/assets"
	"github.com/lucasgoveia/stock-portfolio/internal/engine"
	"github.com/lucasgoveia/stock-portfolio/internal/store"
	"github.com/lucasgoveia/stock-portfolio/internal/store/db"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

type env struct {
	svc  *Service
	as   *assets.Service
	q    *db.Queries
	us   int64 // US stock with filings and a USD price
	bdr  int64 // BDR of us, priced in BRL
	etf  int64
	now  time.Time
	good engine.AnalystInputs
}

func setup(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	conn, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	as := assets.NewService(conn)
	params := func(context.Context) (engine.Params, error) { return engine.DefaultParams(), nil }
	e := &env{svc: NewService(conn, as, params, func() time.Time { return now }), as: as, q: db.New(conn), now: now}

	us, err := as.Create(ctx, assets.CreateInput{Ticker: "MSFT", Market: "US", Kind: "stock"})
	if err != nil {
		t.Fatal(err)
	}
	e.us = us.ID
	under := us.ID
	bdr, err := as.Create(ctx, assets.CreateInput{Ticker: "MSFT34", Market: "B3", Kind: "bdr", UnderlyingAssetID: &under, BDRRatio: "1"})
	if err != nil {
		t.Fatal(err)
	}
	e.bdr = bdr.ID
	etf, err := as.Create(ctx, assets.CreateInput{Ticker: "IVVB11", Market: "B3", Kind: "etf"})
	if err != nil {
		t.Fatal(err)
	}
	e.etf = etf.ID

	fact := func(end, concept, v string) {
		if err := e.q.UpsertFundamentalFact(ctx, db.UpsertFundamentalFactParams{
			AssetID: us.ID, PeriodEnd: end, PeriodType: "annual", Concept: concept, Value: v, Source: "sec"}); err != nil {
			t.Fatal(err)
		}
	}
	rev := map[string]string{"2022-12-31": "90", "2023-12-31": "100", "2024-12-31": "110", "2025-12-31": "121"}
	for end, r := range rev {
		fact(end, "revenue", r)
		fact(end, "ebit", "30")
		fact(end, "net_income", "20")
		fact(end, "shares_diluted_avg", "100")
	}
	fact("2025-12-31", "pretax_income", "25")
	fact("2025-12-31", "operating_cash_flow", "30")
	fact("2025-12-31", "capex", "10")
	fact("2025-12-31", "depreciation_amortization", "8")
	fact("2025-12-31", "cash", "50")
	fact("2025-12-31", "debt", "0")
	quarters := []struct{ end, rev string }{
		{"2024-03-31", "25"}, {"2024-06-30", "25"}, {"2024-09-30", "25"}, {"2024-12-31", "25"},
		{"2025-03-31", "28"}, {"2025-06-30", "28"}, {"2025-09-30", "28"}, {"2025-12-31", "28"},
	}
	for i, q := range quarters {
		if err := e.q.UpsertFundamentalQuarter(ctx, db.UpsertFundamentalQuarterParams{
			AssetID: us.ID, PeriodEnd: q.end, FiscalQuarter: int64(i%4 + 1), Revenue: q.rev, Source: "sec"}); err != nil {
			t.Fatal(err)
		}
	}
	price := func(id int64, px string) {
		if err := e.q.UpsertAssetPrice(ctx, db.UpsertAssetPriceParams{AssetID: id, RefDate: "2026-12-01", Source: "manual", Close: px, FetchedAt: "2026-12-01T00:00:00Z"}); err != nil {
			t.Fatal(err)
		}
	}
	price(us.ID, "20")
	price(bdr.ID, "999") // BRL price must be ignored

	g := d("0.25")
	e.good = engine.AnalystInputs{
		Peers: []engine.LensPeer{
			{Name: "A", Growth4Q: d("0.05"), Growth2Y: d("0.05")},
			{Name: "B", Growth4Q: d("0.04"), Growth2Y: d("0.06")},
			{Name: "C", Growth4Q: d("0.06"), Growth2Y: d("0.04")},
		},
		NormalizedNetIncome: d("20"), UnusualItems: d("1"), SBC: d("2"), GrossMargin: d("0.6"),
		ForwardEPS: d("1"), EPSGrowth35Y: &g, DebtPurpose: engine.DebtPurposeGrowth,
		Source: "company IR, consensus", AsOf: now.AddDate(0, 0, -30), PeriodEnd: time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
	}
	return e
}

func TestDraftIsNotUsedUntilApproved(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	ev, err := e.svc.Current(ctx, e.us)
	if err != nil || ev.Result.Status != engine.LensStatusNotEvaluated || ev.Result.Reason != "no approved analyst inputs" {
		t.Fatalf("before inputs: %+v %v", ev.Result, err)
	}
	draft, err := e.svc.CreateDraft(ctx, e.us, e.good)
	if err != nil || draft.Status != StatusDraft || draft.Version != 1 {
		t.Fatalf("draft = %+v %v", draft, err)
	}
	ev, _ = e.svc.Current(ctx, e.us)
	if ev.Result.Status != engine.LensStatusNotEvaluated {
		t.Fatalf("draft must not be used: %+v", ev.Result)
	}
	if _, err := e.svc.Approve(ctx, draft.ID); err != nil {
		t.Fatal(err)
	}
	ev, err = e.svc.Current(ctx, e.us)
	if err != nil || ev.Result.Verdict != engine.LensBuyZone {
		t.Fatalf("approved: verdict %q reason %q err %v", ev.Result.Verdict, ev.Result.Reason, err)
	}
	if ev.InputsID == nil || *ev.InputsID != draft.ID {
		t.Fatalf("inputs id = %v", ev.InputsID)
	}
	if _, err := e.svc.Approve(ctx, draft.ID); !errors.Is(err, ErrValidation) {
		t.Fatalf("approving twice: %v", err)
	}
}

func TestBDRUsesUnderlyingAndKeepsHistory(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	draft, err := e.svc.CreateDraft(ctx, e.us, e.good)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Approve(ctx, draft.ID); err != nil {
		t.Fatal(err)
	}
	ev, err := e.svc.Record(ctx, e.bdr)
	if err != nil {
		t.Fatal(err)
	}
	if ev.SourceAssetID != e.us || ev.Result.Verdict != engine.LensBuyZone {
		t.Fatalf("bdr: source %d verdict %q (%s)", ev.SourceAssetID, ev.Result.Verdict, ev.Result.Reason)
	}
	if ev.Result.PEG == nil || !ev.Result.PEG.Equal(d("0.8")) {
		t.Fatalf("peg = %v, want 0.8 from the underlying USD price", ev.Result.PEG)
	}
	if _, err := e.svc.Record(ctx, e.bdr); err != nil {
		t.Fatal(err)
	}
	h, err := e.svc.History(ctx, e.bdr)
	if err != nil || len(h) != 2 {
		t.Fatalf("history = %d %v", len(h), err)
	}
}

func TestStaleAndNewQuarter(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	old := e.good
	old.AsOf = e.now.AddDate(0, 0, -121)
	draft, _ := e.svc.CreateDraft(ctx, e.us, old)
	if _, err := e.svc.Approve(ctx, draft.ID); err != nil {
		t.Fatal(err)
	}
	ev, _ := e.svc.Current(ctx, e.us)
	if !ev.Result.Stale || ev.Result.Status != engine.LensStatusNotEvaluated {
		t.Fatalf("121 days old must be stale: %+v", ev.Result)
	}
	// A newer quarter than the inputs cover also makes them stale.
	fresh, _ := e.svc.CreateDraft(ctx, e.us, e.good)
	_, _ = e.svc.Approve(ctx, fresh.ID)
	if err := e.q.UpsertFundamentalQuarter(ctx, db.UpsertFundamentalQuarterParams{
		AssetID: e.us, PeriodEnd: "2026-03-31", FiscalQuarter: 1, Revenue: "30", Source: "sec"}); err != nil {
		t.Fatal(err)
	}
	ev, _ = e.svc.Current(ctx, e.us)
	if !ev.Result.Stale {
		t.Fatalf("new quarter must make inputs stale: %+v", ev.Result)
	}
}

func TestMissingFilingsAndETF(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	if _, err := e.svc.CreateDraft(ctx, e.etf, e.good); !errors.Is(err, ErrValidation) {
		t.Fatalf("etf draft: %v", err)
	}
	ev, err := e.svc.Current(ctx, e.etf)
	if err != nil || ev.Result.Reason != "ETFs are excluded" {
		t.Fatalf("etf: %+v %v", ev.Result, err)
	}
	// An asset with approved inputs but no filings is not evaluated, with a reason.
	other, _ := e.as.Create(ctx, assets.CreateInput{Ticker: "WEGE3", Market: "B3", Kind: "stock"})
	draft, _ := e.svc.CreateDraft(ctx, other.ID, e.good)
	_, _ = e.svc.Approve(ctx, draft.ID)
	ev, _ = e.svc.Current(ctx, other.ID)
	if ev.Result.Status != engine.LensStatusNotEvaluated || ev.Result.Reason == "" {
		t.Fatalf("no filings: %+v", ev.Result)
	}
}

func TestHistoricalGrowthFallback(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	noConsensus := e.good
	noConsensus.EPSGrowth35Y = nil
	draft, err := e.svc.CreateDraft(ctx, e.us, noConsensus)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Approve(ctx, draft.ID); err != nil {
		t.Fatal(err)
	}
	// Flat net income: zero growth does not count, and is not a missing filing.
	ev, err := e.svc.Current(ctx, e.us)
	if err != nil || ev.Result.Reason != "no growth estimate" {
		t.Fatalf("flat history: %+v %v", ev.Result, err)
	}
	if err := e.q.UpsertFundamentalFact(ctx, db.UpsertFundamentalFactParams{
		AssetID: e.us, PeriodEnd: "2022-12-31", PeriodType: "annual", Concept: "net_income", Value: "10", Source: "sec"}); err != nil {
		t.Fatal(err)
	}
	ev, err = e.svc.Current(ctx, e.us)
	if err != nil || ev.Result.Status != engine.LensStatusEvaluated || ev.Result.PEGGrowthSource != engine.GrowthHistorical {
		t.Fatalf("historical: %+v %v", ev.Result, err)
	}
	g, err := e.svc.HistoricalGrowth(ctx, e.us)
	if err != nil || g == nil || !g.Equal(*ev.Result.PEGGrowth) || !g.Round(4).Equal(d("0.2599")) {
		t.Fatalf("growth = %v %v", g, err)
	}
}

func TestValidateInputs(t *testing.T) {
	e := setup(t)
	bad := e.good
	bad.Peers = bad.Peers[:2]
	if err := ValidateInputs(bad); !errors.Is(err, ErrValidation) {
		t.Fatalf("2 peers: %v", err)
	}
	bad = e.good
	bad.DebtPurpose = "fun"
	if err := ValidateInputs(bad); !errors.Is(err, ErrValidation) {
		t.Fatalf("purpose: %v", err)
	}
	bad = e.good
	bad.Source = " "
	if err := ValidateInputs(bad); !errors.Is(err, ErrValidation) {
		t.Fatalf("source: %v", err)
	}
	bad = e.good
	neg := d("-0.1")
	bad.EPSGrowth2Y = &neg
	if err := ValidateInputs(bad); !errors.Is(err, ErrValidation) {
		t.Fatalf("negative 2y growth: %v", err)
	}
	if err := ValidateInputs(e.good); err != nil {
		t.Fatal(err)
	}
}
