package analyst

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/lucasgoveia/stock-portfolio/internal/capm"
	"github.com/lucasgoveia/stock-portfolio/internal/money"
)

func md(s string) money.Decimal { return money.New(decimal.RequireFromString(s)) }

func TestRulesAnchorDiscountRateOnCAPM(t *testing.T) {
	for _, m := range []Mode{ModeAPI, ModeMCP} {
		r := Rules(m)
		if strings.Contains(r, "0.12") {
			t.Errorf("mode %d: prompt still anchors discount_rate on 0.12", m)
		}
		if !strings.Contains(r, "CAPM cost of equity") || !strings.Contains(r, "explain any deviation") {
			t.Errorf("mode %d: discount_rate rule missing the CAPM guidance", m)
		}
	}
}

func TestRulesStateFairValueTolerance(t *testing.T) {
	for _, m := range []Mode{ModeAPI, ModeMCP} {
		if r := Rules(m); !strings.Contains(r, "small fixed tolerance") || !strings.Contains(r, "must already reflect company-specific risks") {
			t.Errorf("mode %d: fair value tolerance rule missing", m)
		}
	}
}

func TestUserPromptCostOfEquity(t *testing.T) {
	in := Inputs{Ticker: "AMD", Market: "US", Currency: "USD"}
	if p := userPrompt(in); !strings.Contains(p, "## Cost of equity (CAPM)\nNot available") {
		t.Errorf("missing-CAPM section:\n%s", p)
	}
	in.CAPM = &capm.CostOfEquity{
		Rate: md("0.0895"), RawBeta: md("2.18"), AdjBeta: md("1.7906"),
		BetaDate: "2026-11-18", BetaIndex: "SP500", ERP: md("0.05"),
	}
	p := userPrompt(in)
	for _, want := range []string{"Cost of equity 0.0895 = adjusted beta 1.7906 x equity risk premium 0.05", "raw beta 2.18"} {
		if !strings.Contains(p, want) {
			t.Errorf("%q missing from:\n%s", want, p)
		}
	}
}
