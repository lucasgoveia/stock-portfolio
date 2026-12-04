import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'

import { Panel } from '@/components/asset/panel'
import { ErrorBlock, LoadingBlock } from '@/components/query-state'
import { Button } from '@/components/ui/button'
import { api, errorMessage, unwrap, type Schemas } from '@/lib/api'
import { fractionToPercent, humanize } from '@/lib/format'
import { GROWTH_SOURCE_LABEL } from '@/lib/peg'
import { qk } from '@/lib/queries'
import { cn } from '@/lib/utils'

type Step = Schemas['LensStep']

const RESULT_STYLE: Record<string, string> = {
  pass: 'border-jade/50 text-jade',
  buy_zone: 'border-jade/50 text-jade',
  watch: 'border-brass/50 text-brass',
  hold: 'border-brass/50 text-brass',
  fail: 'border-breach/50 text-breach',
  avoid: 'border-breach/50 text-breach',
  unavailable: 'border-muted-foreground/40 text-muted-foreground',
}

const VERDICT_LABEL: Record<string, string> = { buy_zone: 'Buy-zone', hold: 'Hold', avoid: 'Avoid' }

function ResultChip({ value, label }: { value: string; label?: string }) {
  return (
    <span className={cn('rounded-full border px-2 py-0.5 text-xs font-medium', RESULT_STYLE[value] ?? 'text-muted-foreground')}>
      {label ?? humanize(value)}
    </span>
  )
}

function StepRow({ step }: { step: Step }) {
  const numbers = Object.entries(step.numbers ?? {})
  return (
    <li className="py-2">
      <div className="flex flex-wrap items-center gap-2">
        <ResultChip value={step.result} />
        <span className="text-sm font-medium">{humanize(step.name)}</span>
        <span className="text-muted-foreground text-sm">{step.reason}</span>
      </div>
      {numbers.length > 0 && (
        <p className="num text-muted-foreground mt-1 text-xs">{numbers.map(([k, v]) => `${humanize(k)} ${v}`).join(' · ')}</p>
      )}
    </li>
  )
}

/** The growth-quality lens: a second evaluation beside the DCF. It never changes fair value. */
export function LensPanel({ assetId }: { assetId: number }) {
  const qc = useQueryClient()
  const lens = useQuery({
    queryKey: ['asset', assetId, 'lens'],
    queryFn: () => unwrap(api.GET('/api/assets/{id}/lens', { params: { path: { id: assetId } } })),
  })
  const record = useMutation({
    mutationFn: () => unwrap(api.POST('/api/assets/{id}/lens/evaluate', { params: { path: { id: assetId } } })),
    onSuccess: () => {
      toast.success('Lens result recorded')
      void qc.invalidateQueries({ queryKey: ['asset', assetId, 'lens'] })
    },
    onError: (e) => toast.error(errorMessage(e)),
  })
  const premium = useMutation({
    mutationFn: (v: boolean) => unwrap(api.PATCH('/api/assets/{id}', { params: { path: { id: assetId } }, body: { premium: v } })),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['asset', assetId, 'lens'] })
      void qc.invalidateQueries({ queryKey: qk.portfolio })
    },
    onError: (e) => toast.error(errorMessage(e)),
  })
  const r = lens.data?.result
  return (
    <Panel
      title="Growth-quality lens"
      actions={
        <Button size="sm" variant="outline" disabled={record.isPending} onClick={() => record.mutate()}>
          Record result
        </Button>
      }
    >
      {lens.isPending ? (
        <LoadingBlock rows={3} />
      ) : lens.isError ? (
        <ErrorBlock error={lens.error} />
      ) : !r || r.status !== 'evaluated' ? (
        <p className="text-muted-foreground text-sm">
          Not evaluated{r?.reason ? `: ${r.reason}` : ''}. This does not block a buy.
        </p>
      ) : (
        <div>
          <div className="mb-2 flex flex-wrap items-center gap-2">
            <ResultChip value={r.verdict ?? 'hold'} label={VERDICT_LABEL[r.verdict ?? ''] ?? r.verdict} />
            <span className="text-muted-foreground text-xs">{r.track === 'bet' ? 'Bet track' : 'Core track'}</span>
            {r.hints.suggest_tactical && <span className="text-brass text-xs">Consider moving this asset to the tactical sleeve</span>}
            {r.hints.qualifies_for_premium && <span className="text-brass text-xs">Qualifies for the premium PEG limit (not applied)</span>}
          </div>
          <ul className="divide-y">
            {(r.steps ?? []).map((s) => (
              <StepRow key={s.name} step={s} />
            ))}
            <li className="py-2">
              <div className="flex flex-wrap items-center gap-2">
                <ResultChip value={r.valuation.result} />
                <span className="text-sm font-medium">{r.valuation.kind === 'peg' ? 'PEG' : 'Forward P/S per growth'}</span>
                <span className="text-muted-foreground text-sm">{r.valuation.reason}</span>
              </div>
            </li>
          </ul>
          <p className="num text-muted-foreground mt-2 text-xs">
            Reported FCF {r.reported_fcf} · Owner FCF {r.owner_fcf}
            {r.maintenance_capex_estimated ? ' (maintenance capex estimated)' : ''}
            {r.forward_pe ? ` · Forward P/E ${r.forward_pe}` : ''}
            {r.valuation.kind === 'peg' && r.peg_growth && r.peg_growth_source
              ? ` · PEG growth ${fractionToPercent(r.peg_growth)}% (${GROWTH_SOURCE_LABEL[r.peg_growth_source] ?? r.peg_growth_source})`
              : ''}
          </p>
        </div>
      )}
      {r?.track === 'core' && (
        <label className="mt-3 flex items-center gap-2 border-t pt-3 text-sm">
          <input
            type="checkbox"
            checked={lens.data?.premium ?? false}
            disabled={premium.isPending}
            onChange={(e) => premium.mutate(e.target.checked)}
          />
          Pay a premium for this company (PEG limit 1.1 instead of 1.0)
        </label>
      )}
    </Panel>
  )
}
