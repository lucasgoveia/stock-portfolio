import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'

import { Panel } from '@/components/asset/panel'
import { Field, FormError, NativeSelect } from '@/components/form'
import { ErrorBlock, LoadingBlock } from '@/components/query-state'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api, errorMessage, unwrap, type Schemas } from '@/lib/api'
import { decimalInput, today } from '@/lib/format'

type Version = Schemas['InputsVersion']

const NUMBERS: { key: string; label: string; hint?: string; optional?: boolean }[] = [
  { key: 'normalized_net_income', label: 'Normalized net income', hint: 'Non-GAAP, latest fiscal year' },
  { key: 'unusual_items', label: 'Unusual items', hint: 'Inside pre-tax income, signed' },
  { key: 'sbc', label: 'Stock-based compensation' },
  { key: 'gross_margin', label: 'Gross margin', hint: 'Fraction: 0.45 is 45%' },
  { key: 'forward_eps', label: 'Forward EPS', hint: 'Consensus next year' },
  { key: 'eps_growth_3_5y', label: 'EPS growth, 3 to 5 years', hint: 'Fraction; leave empty when no multi-year estimate', optional: true },
  { key: 'eps_growth_2y', label: 'EPS growth, 2 years', hint: 'Annualized fraction; used when there is no 3 to 5 year estimate', optional: true },
  { key: 'forward_revenue_ntm', label: 'Forward revenue (next 12 months)', hint: 'Needed for tactical assets', optional: true },
  { key: 'organic_growth', label: 'Organic revenue growth', hint: 'Fraction, excluding acquisitions' },
  { key: 'acquired_revenue_share', label: 'Acquired share of growth', hint: 'Fraction' },
]

type PeerRow = { name: string; growth_4q: string; growth_2y: string }

const STATUS_STYLE: Record<string, string> = {
  approved: 'border-jade/50 text-jade',
  draft: 'border-brass/50 text-brass',
  discarded: 'text-muted-foreground',
}

/** Analyst-researched lens inputs: add by hand, approve or discard drafts. A draft is never used. */
export function LensInputs({ assetId }: { assetId: number }) {
  const qc = useQueryClient()
  const key = ['asset', assetId, 'lens']
  const versions = useQuery({
    queryKey: [...key, 'inputs'],
    queryFn: () => unwrap(api.GET('/api/assets/{id}/lens/inputs', { params: { path: { id: assetId } } })),
  })
  const refresh = () => void qc.invalidateQueries({ queryKey: key })
  const act = useMutation({
    mutationFn: ({ id, kind }: { id: number; kind: 'approve' | 'discard' }) =>
      kind === 'approve'
        ? unwrap(api.POST('/api/lens/inputs/{id}/approve', { params: { path: { id } } }))
        : unwrap(api.POST('/api/lens/inputs/{id}/discard', { params: { path: { id } } })),
    onSuccess: refresh,
    onError: (e) => toast.error(errorMessage(e)),
  })
  const [adding, setAdding] = useState(false)
  return (
    <Panel
      title="Lens inputs"
      actions={
        <Button size="sm" variant="outline" onClick={() => setAdding((v) => !v)}>
          {adding ? 'Close' : 'Add inputs'}
        </Button>
      }
    >
      {adding && (
        <InputsForm
          assetId={assetId}
          onDone={() => {
            setAdding(false)
            refresh()
          }}
        />
      )}
      {versions.isPending ? (
        <LoadingBlock rows={2} />
      ) : versions.isError ? (
        <ErrorBlock error={versions.error} />
      ) : (versions.data ?? []).length === 0 ? (
        <p className="text-muted-foreground text-sm">
          No inputs yet. The lens needs approved analyst inputs; run the analyst or add them by hand. A draft is never used.
        </p>
      ) : (
        <ul className="divide-y">
          {(versions.data ?? []).map((v: Version) => (
            <li key={v.id} className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm">
              <span className="flex flex-wrap items-center gap-2">
                <span className={`rounded-full border px-2 py-0.5 text-xs font-medium ${STATUS_STYLE[v.status] ?? ''}`}>
                  v{v.version} {v.status}
                </span>
                <span className="num text-muted-foreground text-xs">
                  as of {v.inputs.as_of.slice(0, 10)} · quarter {v.inputs.period_end.slice(0, 10)} · {v.inputs.source}
                </span>
              </span>
              {v.status === 'draft' && (
                <span className="flex gap-2">
                  <Button size="sm" disabled={act.isPending} onClick={() => act.mutate({ id: v.id, kind: 'approve' })}>
                    Approve
                  </Button>
                  <Button size="sm" variant="outline" disabled={act.isPending} onClick={() => act.mutate({ id: v.id, kind: 'discard' })}>
                    Discard
                  </Button>
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}

function InputsForm({ assetId, onDone }: { assetId: number; onDone: () => void }) {
  const [vals, setVals] = useState<Record<string, string>>({})
  const [purpose, setPurpose] = useState('growth')
  const [source, setSource] = useState('')
  const [asOf, setAsOf] = useState(today())
  const [periodEnd, setPeriodEnd] = useState('')
  const [peers, setPeers] = useState<PeerRow[]>([])
  const [error, setError] = useState<string | null>(null)
  const save = useMutation({
    mutationFn: (body: Schemas['AnalystInputs']) =>
      unwrap(api.POST('/api/assets/{id}/lens/inputs', { params: { path: { id: assetId } }, body })),
    onSuccess: () => {
      toast.success('Saved as a draft: approve it to use it')
      onDone()
    },
    onError: (e) => setError(errorMessage(e)),
  })
  const submit = () => {
    const num = (k: string, optional?: boolean) => {
      const raw = (vals[k] ?? '').trim()
      if (raw === '') return optional ? undefined : '0'
      return decimalInput(raw) ?? null
    }
    const body: Record<string, unknown> = {}
    for (const f of NUMBERS) {
      const v = num(f.key, f.optional)
      if (v === null) return setError(`${f.label} is not a number`)
      if (v !== undefined) body[f.key] = v
    }
    const peerRows = []
    for (const p of peers) {
      const g4 = decimalInput(p.growth_4q)
      const g2 = decimalInput(p.growth_2y)
      if (!p.name.trim() || g4 === null || g2 === null) return setError('Each peer needs a name and two growth rates')
      peerRows.push({ name: p.name.trim(), growth_4q: g4, growth_2y: g2 })
    }
    if (!periodEnd) return setError('Latest reported quarter is required')
    setError(null)
    save.mutate({
      ...body,
      peers: peerRows,
      debt_purpose: purpose,
      source,
      as_of: `${asOf}T00:00:00Z`,
      period_end: `${periodEnd}T00:00:00Z`,
    } as Schemas['AnalystInputs'])
  }
  return (
    <div className="mb-4 space-y-3 border-b pb-4">
      <div className="grid gap-3 sm:grid-cols-3">
        {NUMBERS.map((f) => (
          <Field key={f.key} label={f.label} hint={f.hint}>
            {(id) => (
              <Input
                id={id}
                inputMode="decimal"
                value={vals[f.key] ?? ''}
                onChange={(e) => setVals((v) => ({ ...v, [f.key]: e.target.value }))}
              />
            )}
          </Field>
        ))}
        <Field label="What the debt funds">
          {(id) => (
            <NativeSelect id={id} value={purpose} onChange={(e) => setPurpose(e.target.value)}>
              <option value="growth">Growth investment</option>
              <option value="buybacks">Buybacks</option>
              <option value="dividends">Dividends</option>
              <option value="losses">Losses</option>
            </NativeSelect>
          )}
        </Field>
        <Field label="Read on">
          {(id) => <Input id={id} type="date" value={asOf} onChange={(e) => setAsOf(e.target.value)} />}
        </Field>
        <Field label="Latest reported quarter ends">
          {(id) => <Input id={id} type="date" value={periodEnd} onChange={(e) => setPeriodEnd(e.target.value)} />}
        </Field>
      </div>
      <Field label="Source" hint="Where every number comes from: URLs or document titles">
        {(id) => <Input id={id} value={source} onChange={(e) => setSource(e.target.value)} />}
      </Field>
      <div className="space-y-2">
        <p className="text-muted-foreground text-xs font-medium">Competitors (3 to 5, or none): revenue growth as fractions</p>
        {peers.map((p, i) => (
          <div key={i} className="grid grid-cols-[1fr_6rem_6rem_auto] gap-2">
            <Input
              aria-label="Competitor name"
              placeholder="Name"
              value={p.name}
              onChange={(e) => setPeers((ps) => ps.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)))}
            />
            <Input
              aria-label="Growth, last four quarters"
              placeholder="4Q"
              inputMode="decimal"
              value={p.growth_4q}
              onChange={(e) => setPeers((ps) => ps.map((x, j) => (j === i ? { ...x, growth_4q: e.target.value } : x)))}
            />
            <Input
              aria-label="Growth, last two years"
              placeholder="2Y"
              inputMode="decimal"
              value={p.growth_2y}
              onChange={(e) => setPeers((ps) => ps.map((x, j) => (j === i ? { ...x, growth_2y: e.target.value } : x)))}
            />
            <Button size="sm" variant="outline" onClick={() => setPeers((ps) => ps.filter((_, j) => j !== i))}>
              Remove
            </Button>
          </div>
        ))}
        {peers.length < 5 && (
          <Button size="sm" variant="outline" onClick={() => setPeers((ps) => [...ps, { name: '', growth_4q: '', growth_2y: '' }])}>
            Add competitor
          </Button>
        )}
      </div>
      <FormError error={error} />
      <Button disabled={save.isPending} onClick={submit}>
        Save as draft
      </Button>
    </div>
  )
}
