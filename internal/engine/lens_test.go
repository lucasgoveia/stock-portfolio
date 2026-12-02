package engine

import (
	"testing"
	"time"
)

var lensNow = day(2026, 6, 1)

// coreLens is a core input that sits in buy_zone: PEG exactly 1.0.
func coreLens() LensInput {
	return LensInput{
		Kind: "stock", Sleeve: "core", Price: d("20"), MarketCap: d("1000"), Now: lensNow,
		LatestReportedPeriodEnd: day(2026, 3, 31),
		Facts: &FilingFacts{
			Revenue4QGrowth: d("0.20"), Revenue2YGrowth: d("0.20"),
			NetIncomeGAAP: d("100"), PreTaxIncome: d("120"),
			OperatingIncomeGrowth: d("0.15"), NetIncomeGrowth: d("0.18"),
			DilutedShares3YAgo: d("100"), DilutedSharesNow: d("100"),
			Revenue: d("1000"), TotalDebt: d("0"), Cash: d("50"),
			OperatingCashFlow: d("200"), Capex: d("80"), DandA: d("50"),
			InterestExpense: d("10"), PositiveGAAPYears: 5,
		},
		Analyst: &AnalystInputs{
			Peers: []LensPeer{
				{"A", d("0.08"), d("0.08")}, {"B", d("0.10"), d("0.10")}, {"C", d("0.12"), d("0.12")},
			},
			NormalizedNetIncome: d("100"), UnusualItems: d("0"), SBC: d("0"), GrossMargin: d("0.6"),
			ForwardEPS: d("1"), EPSGrowth35Y: dp("0.20"), ForwardRevenueNTM: dp("500"),
			OrganicGrowth: d("0.20"), AcquiredRevenueShare: d("0"), DebtPurpose: DebtPurposeGrowth,
			Source: "analyst", AsOf: day(2026, 5, 22), PeriodEnd: day(2026, 3, 31),
		},
	}
}

// betLens is a tactical input in buy_zone: forward P/S 2 per 20 points = 0.1.
func betLens() LensInput {
	in := coreLens()
	in.Sleeve = "tactical"
	in.Facts.NetIncomeGAAP = d("-50")
	in.Facts.PositiveGAAPYears = 0
	return in
}

func step(r LensResult, name string) LensStep {
	for _, s := range r.Steps {
		if s.Name == name {
			return s
		}
	}
	return LensStep{Result: "missing"}
}

func TestLensSteps(t *testing.T) {
	p := DefaultParams()
	tests := []struct {
		name   string
		in     func() LensInput
		step   string
		result string
	}{
		// market share (peer median 0.10)
		{"share above median", func() LensInput {
			in := coreLens()
			in.Facts.Revenue4QGrowth = d("0.1001")
			in.Facts.Revenue2YGrowth = d("0.1001")
			return in
		}, "market_share", LensPass},
		{"share equal to median is watch", func() LensInput {
			in := coreLens()
			in.Facts.Revenue4QGrowth = d("0.10")
			in.Facts.Revenue2YGrowth = d("0.10")
			return in
		}, "market_share", LensWatch},
		{"share exactly 2 points below is watch", func() LensInput { in := coreLens(); in.Facts.Revenue4QGrowth = d("0.08"); return in }, "market_share", LensWatch},
		{"share just over 2 points below fails", func() LensInput { in := coreLens(); in.Facts.Revenue4QGrowth = d("0.0799"); return in }, "market_share", LensFail},
		{"share worse of the two windows", func() LensInput { in := coreLens(); in.Facts.Revenue2YGrowth = d("0.05"); return in }, "market_share", LensFail},
		// earnings quality
		{"gap exactly 10% passes", func() LensInput { in := coreLens(); in.Facts.NetIncomeGAAP = d("90"); return in }, "earnings_quality", LensPass},
		{"gap just over 10% watches", func() LensInput { in := coreLens(); in.Facts.NetIncomeGAAP = d("89.9"); return in }, "earnings_quality", LensWatch},
		{"gap exactly 25% watches", func() LensInput { in := coreLens(); in.Facts.NetIncomeGAAP = d("75"); return in }, "earnings_quality", LensWatch},
		{"gap just over 25% fails", func() LensInput { in := coreLens(); in.Facts.NetIncomeGAAP = d("74.9"); return in }, "earnings_quality", LensFail},
		{"unusual share exactly 10% passes", func() LensInput {
			in := coreLens()
			in.Facts.PreTaxIncome = d("100")
			in.Analyst.UnusualItems = d("10")
			return in
		}, "earnings_quality", LensPass},
		{"unusual share just over 10% watches", func() LensInput {
			in := coreLens()
			in.Facts.PreTaxIncome = d("100")
			in.Analyst.UnusualItems = d("10.1")
			return in
		}, "earnings_quality", LensWatch},
		{"unusual share exactly 25% watches", func() LensInput {
			in := coreLens()
			in.Facts.PreTaxIncome = d("100")
			in.Analyst.UnusualItems = d("-25")
			return in
		}, "earnings_quality", LensWatch},
		{"unusual share just over 25% fails", func() LensInput {
			in := coreLens()
			in.Facts.PreTaxIncome = d("100")
			in.Analyst.UnusualItems = d("25.1")
			return in
		}, "earnings_quality", LensFail},
		{"zero normalized with GAAP profit fails", func() LensInput { in := coreLens(); in.Analyst.NormalizedNetIncome = d("0"); return in }, "earnings_quality", LensFail},
		// dilution (annualized 3y: 1.01^3 = 1.030301, 1.03^3 = 1.092727)
		{"dilution exactly 1% passes", func() LensInput { in := coreLens(); in.Facts.DilutedSharesNow = d("103.0301"); return in }, "dilution_debt", LensPass},
		{"dilution just over 1% watches", func() LensInput { in := coreLens(); in.Facts.DilutedSharesNow = d("103.04"); return in }, "dilution_debt", LensWatch},
		{"dilution exactly 3% watches", func() LensInput { in := coreLens(); in.Facts.DilutedSharesNow = d("109.2727"); return in }, "dilution_debt", LensWatch},
		{"dilution just over 3% fails", func() LensInput { in := coreLens(); in.Facts.DilutedSharesNow = d("109.28"); return in }, "dilution_debt", LensFail},
		{"buybacks shrinking shares pass", func() LensInput { in := coreLens(); in.Facts.DilutedSharesNow = d("90"); return in }, "dilution_debt", LensPass},
		// SBC
		{"SBC exactly 15% of revenue passes", func() LensInput { in := coreLens(); in.Analyst.SBC = d("150"); return in }, "dilution_debt", LensPass},
		{"SBC just over 15% fails despite buybacks", func() LensInput {
			in := coreLens()
			in.Analyst.SBC = d("150.1")
			in.Facts.DilutedSharesNow = d("90")
			return in
		}, "dilution_debt", LensFail},
		// debt: owner FCF = 200 - 50 (estimated D&A) = 150; limit 3x = 450
		{"good debt at 3x owner FCF", func() LensInput { in := coreLens(); in.Facts.TotalDebt = d("450"); return in }, "dilution_debt", LensPass},
		{"debt just over 3x owner FCF is bad", func() LensInput { in := coreLens(); in.Facts.TotalDebt = d("450.1"); return in }, "dilution_debt", LensFail},
		{"interest equal to owner FCF is covered", func() LensInput {
			in := coreLens()
			in.Facts.TotalDebt = d("100")
			in.Facts.InterestExpense = d("150")
			return in
		}, "dilution_debt", LensPass},
		{"interest above owner FCF is bad", func() LensInput {
			in := coreLens()
			in.Facts.TotalDebt = d("100")
			in.Facts.InterestExpense = d("150.1")
			return in
		}, "dilution_debt", LensFail},
		{"debt for buybacks is bad", func() LensInput {
			in := coreLens()
			in.Facts.TotalDebt = d("100")
			in.Analyst.DebtPurpose = DebtPurposeBuybacks
			return in
		}, "dilution_debt", LensFail},
		{"debt for dividends is bad", func() LensInput {
			in := coreLens()
			in.Facts.TotalDebt = d("100")
			in.Analyst.DebtPurpose = DebtPurposeDividends
			return in
		}, "dilution_debt", LensFail},
		{"debt for losses is bad", func() LensInput {
			in := coreLens()
			in.Facts.TotalDebt = d("100")
			in.Analyst.DebtPurpose = DebtPurposeLosses
			return in
		}, "dilution_debt", LensFail},
		{"no debt passes whatever the purpose", func() LensInput { in := coreLens(); in.Analyst.DebtPurpose = DebtPurposeBuybacks; return in }, "dilution_debt", LensPass},
		{"negative owner FCF makes debt bad", func() LensInput {
			in := coreLens()
			in.Facts.TotalDebt = d("10")
			in.Facts.OperatingCashFlow = d("40")
			return in
		}, "dilution_debt", LensFail},
		// bet checks
		{"bet organic growth exactly 10% passes", func() LensInput { in := betLens(); in.Analyst.OrganicGrowth = d("0.10"); return in }, "bet_checks", LensPass},
		{"bet organic growth just under 10% fails", func() LensInput { in := betLens(); in.Analyst.OrganicGrowth = d("0.0999"); return in }, "bet_checks", LensFail},
		{"bet gross margin exactly 40% passes", func() LensInput { in := betLens(); in.Analyst.GrossMargin = d("0.40"); return in }, "bet_checks", LensPass},
		{"bet gross margin just under 40% fails", func() LensInput { in := betLens(); in.Analyst.GrossMargin = d("0.3999"); return in }, "bet_checks", LensFail},
		{"bet growth is bought through acquisitions", func() LensInput {
			in := betLens()
			in.Facts.Revenue4QGrowth = d("0.35")
			in.Analyst.OrganicGrowth = d("0.05")
			in.Analyst.AcquiredRevenueShare = d("0.30")
			return in
		}, "bet_checks", LensFail},
		{"bet unprofitable is not failed for GAAP loss", betLens, "bet_checks", LensPass},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := p.EvaluateLens(tc.in())
			if r.Status != LensStatusEvaluated {
				t.Fatalf("status = %s (%s)", r.Status, r.Reason)
			}
			if got := step(r, tc.step); got.Result != tc.result {
				t.Errorf("%s = %s (%s), want %s", tc.step, got.Result, got.Reason, tc.result)
			}
		})
	}
}

func TestLensTrackSteps(t *testing.T) {
	p := DefaultParams()
	core := p.EvaluateLens(coreLens())
	bet := p.EvaluateLens(betLens())
	names := func(r LensResult) []string {
		var n []string
		for _, s := range r.Steps {
			n = append(n, s.Name)
		}
		return n
	}
	if g := names(core); len(g) != 3 || g[0] != "market_share" || g[1] != "earnings_quality" || g[2] != "dilution_debt" {
		t.Errorf("core steps = %v", g)
	}
	if g := names(bet); len(g) != 3 || g[0] != "market_share" || g[1] != "bet_checks" || g[2] != "dilution_debt" {
		t.Errorf("bet steps = %v", g)
	}
	if core.Track != LensTrackCore || bet.Track != LensTrackBet {
		t.Errorf("tracks = %s, %s", core.Track, bet.Track)
	}
}

func TestLensMarketShareNumbers(t *testing.T) {
	r := DefaultParams().EvaluateLens(coreLens())
	n := step(r, "market_share").Numbers
	if n["peer_median_4q"] != "10.00%" || n["company_growth_4q"] != "20.00%" || n["peers"] != "[A B C]" {
		t.Errorf("numbers = %v", n)
	}
}

func TestLensPEG(t *testing.T) {
	p := DefaultParams()
	tests := []struct {
		name    string
		price   string
		premium bool
		result  string
		verdict string
		hint    bool
	}{
		{"PEG exactly 1.0 passes", "20", false, LensPass, LensBuyZone, false},
		{"PEG just above 1.0 fails", "20.01", false, LensFail, LensHold, true},
		{"PEG 1.1 fails without premium", "22", false, LensFail, LensHold, true},
		{"PEG 1.1 passes with premium", "22", true, LensPass, LensBuyZone, false},
		{"PEG just above 1.1 fails with premium", "22.01", true, LensFail, LensHold, false},
		{"PEG above 1.1 gives no premium hint", "22.01", false, LensFail, LensHold, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := coreLens()
			in.Price, in.Premium = d(tc.price), tc.premium
			r := p.EvaluateLens(in)
			if r.Valuation.Kind != LensValPEG || r.Valuation.Result != tc.result || r.Verdict != tc.verdict {
				t.Errorf("valuation %s verdict %s, want %s / %s", r.Valuation.Result, r.Verdict, tc.result, tc.verdict)
			}
			if r.Hints.QualifiesForPremium != tc.hint {
				t.Errorf("premium hint = %v, want %v", r.Hints.QualifiesForPremium, tc.hint)
			}
		})
	}
	t.Run("forward P/E and PEG values", func(t *testing.T) {
		r := p.EvaluateLens(coreLens())
		nearD(t, "pe", *r.ForwardPE, d("20"))
		nearD(t, "peg", *r.PEG, d("1"))
	})
	t.Run("premium hint needs every step to pass", func(t *testing.T) {
		in := coreLens()
		in.Price = d("22")
		in.Facts.Revenue4QGrowth = d("0.10") // watch on market share
		if r := p.EvaluateLens(in); r.Hints.QualifiesForPremium {
			t.Error("a watch step must not qualify for the premium")
		}
	})
}

func TestLensNotEvaluated(t *testing.T) {
	p := DefaultParams()
	tests := []struct {
		name   string
		mod    func(*LensInput)
		reason string
		stale  bool
	}{
		{"ETF", func(in *LensInput) { in.Kind = "etf" }, "ETFs are excluded", false},
		{"no facts", func(in *LensInput) { in.Facts = nil }, "no approved analyst inputs", false},
		{"no analyst inputs", func(in *LensInput) { in.Analyst = nil }, "no approved analyst inputs", false},
		{"core without multi-year estimate", func(in *LensInput) { in.Analyst.EPSGrowth35Y = nil }, "no multi-year estimate", false},
		{"core with non-positive growth", func(in *LensInput) { in.Analyst.EPSGrowth35Y = dp("0") }, "no multi-year estimate", false},
		{"core with non-positive forward EPS", func(in *LensInput) { in.Analyst.ForwardEPS = d("0") }, "no multi-year estimate", false},
		{"tactical without forward revenue", func(in *LensInput) { *in = betLens(); in.Analyst.ForwardRevenueNTM = nil }, "no forward revenue estimate", false},
		{"stale after 120 days", func(in *LensInput) { in.Now = in.Analyst.AsOf.AddDate(0, 0, 121) }, "stale", true},
		{"stale by a new quarter", func(in *LensInput) { in.LatestReportedPeriodEnd = day(2026, 6, 30) }, "stale", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := coreLens()
			tc.mod(&in)
			r := p.EvaluateLens(in)
			if r.Status != LensStatusNotEvaluated || r.Reason != tc.reason || r.Stale != tc.stale || r.Verdict != "" {
				t.Errorf("got status %q reason %q stale %v verdict %q", r.Status, r.Reason, r.Stale, r.Verdict)
			}
		})
	}
	t.Run("exactly 120 days is fresh", func(t *testing.T) {
		in := coreLens()
		in.Now = in.Analyst.AsOf.AddDate(0, 0, 120)
		if r := p.EvaluateLens(in); r.Status != LensStatusEvaluated {
			t.Errorf("status = %s", r.Status)
		}
	})
	t.Run("same quarter is fresh", func(t *testing.T) {
		in := coreLens()
		in.LatestReportedPeriodEnd = in.Analyst.PeriodEnd
		if r := p.EvaluateLens(in); r.Status != LensStatusEvaluated {
			t.Errorf("status = %s", r.Status)
		}
	})
}

func TestLensOwnerFCF(t *testing.T) {
	p := DefaultParams()
	t.Run("estimated from D&A when undisclosed", func(t *testing.T) {
		r := p.EvaluateLens(coreLens())
		eqD(t, "reported", r.ReportedFCF, d("120"))
		eqD(t, "owner", r.OwnerFCF, d("150"))
		if !r.MaintenanceCapexEstimated {
			t.Error("must be labelled estimated")
		}
	})
	t.Run("disclosed maintenance capex", func(t *testing.T) {
		in := coreLens()
		in.Facts.MaintenanceCapex = dp("20")
		r := p.EvaluateLens(in)
		eqD(t, "owner", r.OwnerFCF, d("180"))
		if r.MaintenanceCapexEstimated {
			t.Error("disclosed must not be labelled estimated")
		}
	})
	t.Run("disclosed value changes debt class", func(t *testing.T) {
		in := coreLens()
		in.Facts.TotalDebt = d("500")
		if r := p.EvaluateLens(in); r.DebtClass != DebtBad {
			t.Errorf("estimated: class = %s", r.DebtClass)
		}
		in.Facts.MaintenanceCapex = dp("20") // owner 180, 3x = 540
		if r := p.EvaluateLens(in); r.DebtClass != DebtGood {
			t.Errorf("disclosed: class = %s", r.DebtClass)
		}
	})
}

func TestLensBetValuation(t *testing.T) {
	p := DefaultParams()
	tests := []struct {
		name    string
		mod     func(*LensInput)
		result  string
		verdict string
	}{
		{"ratio 0.1 passes", func(in *LensInput) {}, LensPass, LensBuyZone},
		{"ratio exactly 0.4 passes", func(in *LensInput) { in.Analyst.OrganicGrowth = d("0.10"); in.MarketCap = d("2000") }, LensPass, LensBuyZone},
		{"ratio just above 0.4 fails", func(in *LensInput) { in.Analyst.OrganicGrowth = d("0.10"); in.MarketCap = d("2001") }, LensFail, LensHold},
		{"ratio exactly 30% over limit holds", func(in *LensInput) { in.Analyst.OrganicGrowth = d("0.10"); in.MarketCap = d("2600") }, LensFail, LensHold},
		{"ratio just over 30% over limit avoids", func(in *LensInput) { in.Analyst.OrganicGrowth = d("0.10"); in.MarketCap = d("2601") }, LensFail, LensAvoid},
		{"non-positive organic growth fails valuation", func(in *LensInput) { in.Analyst.OrganicGrowth = d("0") }, LensFail, LensHold},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := betLens()
			tc.mod(&in)
			r := p.EvaluateLens(in)
			if r.Valuation.Kind != LensValFwdPS || r.Valuation.Result != tc.result {
				t.Errorf("valuation = %s/%s, want fwd_ps/%s", r.Valuation.Kind, r.Valuation.Result, tc.result)
			}
			// A zero organic growth also fails the bet checks: one step fail, hold.
			if r.Verdict != tc.verdict {
				t.Errorf("verdict = %s, want %s", r.Verdict, tc.verdict)
			}
		})
	}
}

func TestLensVerdicts(t *testing.T) {
	p := DefaultParams()
	tests := []struct {
		name    string
		mod     func(*LensInput)
		verdict string
	}{
		{"all pass is buy zone", func(in *LensInput) {}, LensBuyZone},
		{"watch steps still buy zone", func(in *LensInput) { in.Facts.Revenue4QGrowth = d("0.10"); in.Facts.Revenue2YGrowth = d("0.10") }, LensBuyZone},
		{"expensive but mild is hold", func(in *LensInput) { in.Price = d("21") }, LensHold},
		{"PEG exactly 30% over is hold", func(in *LensInput) { in.Price = d("26") }, LensHold},
		{"PEG over 30% over is avoid", func(in *LensInput) { in.Price = d("26.01") }, LensAvoid},
		{"one fail caps at hold even when cheap", func(in *LensInput) { in.Price = d("10"); in.Facts.NetIncomeGAAP = d("50") }, LensHold},
		{"two fails avoid even when cheap", func(in *LensInput) {
			in.Price = d("10")
			in.Facts.NetIncomeGAAP = d("50")
			in.Facts.Revenue4QGrowth = d("0.01")
		}, LensAvoid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := coreLens()
			tc.mod(&in)
			if r := p.EvaluateLens(in); r.Verdict != tc.verdict {
				t.Errorf("verdict = %s, want %s", r.Verdict, tc.verdict)
			}
		})
	}
}

func TestLensSuggestTactical(t *testing.T) {
	p := DefaultParams()
	tests := []struct {
		name string
		mod  func(*LensInput)
		want bool
	}{
		{"three positive years and profit", func(in *LensInput) { in.Facts.PositiveGAAPYears = 3 }, false},
		{"two positive years", func(in *LensInput) { in.Facts.PositiveGAAPYears = 2 }, true},
		{"unprofitable", func(in *LensInput) { in.Facts.NetIncomeGAAP = d("0") }, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := coreLens()
			tc.mod(&in)
			if r := p.EvaluateLens(in); r.Hints.SuggestTactical != tc.want {
				t.Errorf("suggest tactical = %v, want %v", r.Hints.SuggestTactical, tc.want)
			}
		})
	}
	if r := p.EvaluateLens(betLens()); r.Hints.SuggestTactical {
		t.Error("a tactical asset needs no tactical suggestion")
	}
}

func TestGateLens(t *testing.T) {
	p := DefaultParams()
	now := day(2026, 6, 1)
	base := func() GateInput {
		return GateInput{
			Ratings:   Factors{3, 3, 3, 3, 3},
			FairValue: dp("100"), FairValueDate: day(2026, 1, 1), Price: d("90"), Now: now,
		}
	}
	lens := func(status, verdict string) *LensResult { return &LensResult{Status: status, Verdict: verdict} }
	tests := []struct {
		name      string
		mod       func(*GateInput)
		passed    bool
		evaluated bool
		ok        bool
	}{
		{"no lens does not block", func(g *GateInput) {}, true, false, false},
		{"not evaluated does not block", func(g *GateInput) { g.Lens = lens(LensStatusNotEvaluated, "") }, true, false, false},
		{"buy zone passes", func(g *GateInput) { g.Lens = lens(LensStatusEvaluated, LensBuyZone) }, true, true, true},
		{"hold blocks", func(g *GateInput) { g.Lens = lens(LensStatusEvaluated, LensHold) }, false, true, false},
		{"avoid blocks", func(g *GateInput) { g.Lens = lens(LensStatusEvaluated, LensAvoid) }, false, true, false},
		{"buy zone cannot grant a failing price", func(g *GateInput) { g.Lens = lens(LensStatusEvaluated, LensBuyZone); g.Price = d("106") }, false, true, true},
		{"buy zone cannot grant a broken thesis", func(g *GateInput) { g.Lens = lens(LensStatusEvaluated, LensBuyZone); g.ThesisBroken = true }, false, true, true},
		{"buy zone cannot grant a low score", func(g *GateInput) {
			g.Lens = lens(LensStatusEvaluated, LensBuyZone)
			g.Ratings = Factors{2, 2, 2, 2, 2}
		}, false, true, true},
		{"blocked lens removes opportunity", func(g *GateInput) { g.Lens = lens(LensStatusEvaluated, LensHold); g.Price = d("80") }, false, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := base()
			tc.mod(&g)
			r, err := p.EvaluateGate(g)
			if err != nil {
				t.Fatal(err)
			}
			if r.Passed != tc.passed || r.LensEvaluated != tc.evaluated || r.LensOK != tc.ok {
				t.Errorf("passed=%v evaluated=%v ok=%v, want %v %v %v", r.Passed, r.LensEvaluated, r.LensOK, tc.passed, tc.evaluated, tc.ok)
			}
			if !r.Passed && r.Opportunity {
				t.Error("a failed gate cannot be an opportunity")
			}
		})
	}
}

var _ = time.Time{}
