package engine

import "testing"

func TestCostOfEquity(t *testing.T) {
	tests := []struct {
		name      string
		beta, erp string
		rate, adj string
	}{
		{"defensive has no floor", "0.10", "0.05", "0.0199", "0.3970"},
		{"high beta", "2.18", "0.05", "0.0895", "1.7906"},
		{"market beta", "1", "0.05", "0.0500", "1.0000"},
		{"B3", "0.8", "0.10", "0.0866", "0.8660"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CostOfEquity(d(tt.beta), d(tt.erp))
			if !got.Rate.Equal(d(tt.rate)) || !got.AdjBeta.Equal(d(tt.adj)) {
				t.Fatalf("got rate %s adj %s, want %s %s", got.Rate, got.AdjBeta, tt.rate, tt.adj)
			}
			if !got.RawBeta.Equal(d(tt.beta)) || !got.ERP.Equal(d(tt.erp)) {
				t.Fatalf("inputs not echoed: %+v", got)
			}
		})
	}
}
