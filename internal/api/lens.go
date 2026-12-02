package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/lucasgoveia/stock-portfolio/internal/engine"
	"github.com/lucasgoveia/stock-portfolio/internal/lens"
)

// WithLens mounts the growth-quality lens routes. The lens is a second,
// independent evaluation beside the DCF: it never changes fair values.
func WithLens(svc *lens.Service) Option {
	return func(s *server) {
		const tag = "lens"
		huma.Register(s.api, op(http.MethodGet, "/api/assets/{id}/lens", "getLens",
			"Growth-quality lens result of an asset now (not recorded); a BDR is judged on its underlying", tag),
			func(ctx context.Context, in *IDPath) (*Body[lens.Evaluation], error) {
				return ok(svc.Current(ctx, in.ID))
			})
		huma.Register(s.api, op(http.MethodPost, "/api/assets/{id}/lens/evaluate", "evaluateLens",
			"Evaluate the lens and keep the result in the asset's history", tag),
			func(ctx context.Context, in *IDPath) (*Body[lens.Evaluation], error) {
				return ok(svc.Record(ctx, in.ID))
			})
		huma.Register(s.api, op(http.MethodGet, "/api/assets/{id}/lens/history", "listLensHistory", "Recorded lens results, newest first", tag),
			func(ctx context.Context, in *IDPath) (*Body[[]lens.Evaluation], error) {
				return ok(svc.History(ctx, in.ID))
			})
		huma.Register(s.api, op(http.MethodGet, "/api/assets/{id}/lens/inputs", "listLensInputs", "Analyst inputs versions of the lens, newest first", tag),
			func(ctx context.Context, in *IDPath) (*Body[[]lens.InputsVersion], error) {
				return ok(svc.ListInputs(ctx, in.ID))
			})
		huma.Register(s.api, opStatus(http.MethodPost, "/api/assets/{id}/lens/inputs", "createLensInputsDraft",
			"Store analyst-researched lens inputs as a draft; they are used only after approval", tag, http.StatusCreated),
			func(ctx context.Context, in *BodyIn[engine.AnalystInputs]) (*Body[lens.InputsVersion], error) {
				return ok(svc.CreateDraft(ctx, in.ID, in.Body))
			})
		huma.Register(s.api, op(http.MethodPost, "/api/lens/inputs/{id}/approve", "approveLensInputs", "Approve a draft so the lens uses it", tag),
			func(ctx context.Context, in *IDPath) (*Body[lens.InputsVersion], error) {
				return ok(svc.Approve(ctx, in.ID))
			})
		huma.Register(s.api, op(http.MethodPost, "/api/lens/inputs/{id}/discard", "discardLensInputs", "Discard a draft", tag),
			func(ctx context.Context, in *IDPath) (*Body[lens.InputsVersion], error) {
				return ok(svc.Discard(ctx, in.ID))
			})
	}
}
