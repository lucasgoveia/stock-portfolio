import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'

import { Panel } from '@/components/asset/panel'
import { Field, FormError } from '@/components/form'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api, errorMessage, unwrap } from '@/lib/api'
import { decimalInput, fractionToPercent, money, percentToFraction, today, upside } from '@/lib/format'
import { pegValue } from '@/lib/peg'
import { qk } from '@/lib/queries'

/** PEG fair value: target PEG x EPS growth in percent x forward EPS, checked again by the server. */
export function PEGFairValue({ assetId, currency, price }: { assetId: number; currency: string; price?: string | null }) {
  const qc = useQueryClient()
  const lensInputs = useQuery({
    queryKey: ['asset', assetId, 'lens', 'inputs'],
    queryFn: () => unwrap(api.GET('/api/assets/{id}/lens/inputs', { params: { path: { id: assetId } } })),
  })
  const lens = useQuery({
    queryKey: ['asset', assetId, 'lens'],
    queryFn: () => unwrap(api.GET('/api/assets/{id}/lens', { params: { path: { id: assetId } } })),
  })
  const approved = (lensInputs.data ?? []).find((v) => v.status === 'approved')?.inputs
  // The PEG limit the lens applies to this asset (premium-aware) is the default target.
  const lensValuation = lens.data?.result?.valuation
  const limit = lensValuation?.kind === 'peg' ? lensValuation.limit : null
  const [eps, setEps] = useState('')
  const [growth, setGrowth] = useState('')
  const [target, setTarget] = useState('')
  const [asOf, setAsOf] = useState(today())
  const [note, setNote] = useState('')
  const [error, setError] = useState<string | null>(null)
  const targetValue = decimalInput(target) ?? (target ? '' : (limit ?? '1'))
  const value = pegValue(decimalInput(eps) ?? '', decimalInput(growth) ?? '', targetValue)
  const save = useMutation({
    mutationFn: (v: string) =>
      unwrap(
        api.POST('/api/assets/{id}/fair-values', {
          params: { path: { id: assetId } },
          body: {
            method: 'peg',
            value_per_share: v,
            currency,
            as_of: asOf,
            note,
            inputs: { forward_eps: decimalInput(eps), eps_growth_3_5y: percentToFraction(growth), target_peg: targetValue },
          },
        }),
      ),
    onSuccess: (fv) => {
      toast.success(`PEG fair value saved: ${money(fv.value_per_share, fv.currency)}`)
      setNote('')
      setError(null)
      void qc.invalidateQueries({ queryKey: qk.asset(assetId) })
      void qc.invalidateQueries({ queryKey: qk.portfolio })
    },
    onError: (e) => setError(errorMessage(e)),
  })
  return (
    <Panel
      title="PEG fair value"
      actions={
        <Button
          size="sm"
          variant="outline"
          disabled={!approved?.eps_growth_3_5y}
          onClick={() => {
            if (!approved) return
            setEps(approved.forward_eps)
            setGrowth(approved.eps_growth_3_5y ? fractionToPercent(approved.eps_growth_3_5y) : '')
          }}
        >
          Fill from lens inputs
        </Button>
      }
    >
      <p className="text-muted-foreground mb-3 max-w-prose text-xs">
        Fair forward P/E = target PEG × EPS growth (percent a year, 3 to 5 years); fair value = that P/E × forward EPS. The
        target defaults to the lens PEG limit. It is another version beside the DCF; the buy gate reads the newest version.
      </p>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (!value) return setError('Enter a positive forward EPS, EPS growth and target PEG.')
          save.mutate(value)
        }}
        className="grid grid-cols-2 gap-3 sm:grid-cols-4"
        noValidate
      >
        <Field label={`Forward EPS (${currency})`}>
          {(id) => <Input id={id} inputMode="decimal" value={eps} onChange={(e) => setEps(e.target.value)} />}
        </Field>
        <Field label="EPS growth 3-5y (%)">
          {(id) => <Input id={id} inputMode="decimal" value={growth} onChange={(e) => setGrowth(e.target.value)} />}
        </Field>
        <Field label="Target PEG" hint={limit ? `Lens limit ${limit}` : undefined}>
          {(id) => <Input id={id} inputMode="decimal" value={target} placeholder={limit ?? '1'} onChange={(e) => setTarget(e.target.value)} />}
        </Field>
        <Field label="As of">{(id) => <Input id={id} type="date" value={asOf} onChange={(e) => setAsOf(e.target.value)} />}</Field>
        <div className="col-span-2 sm:col-span-4">
          <Field label="Note">{(id) => <Input id={id} value={note} onChange={(e) => setNote(e.target.value)} />}</Field>
        </div>
        <div className="col-span-2 flex flex-wrap items-center gap-3 sm:col-span-4" aria-live="polite">
          {value && (
            <span className="num text-sm">
              {money(value, currency)}
              {upside(value, price) && <span className="text-muted-foreground"> · {upside(value, price)} vs price</span>}
            </span>
          )}
          <Button type="submit" variant="outline" disabled={save.isPending || !value}>
            Save PEG fair value
          </Button>
          <FormError error={error} />
        </div>
      </form>
    </Panel>
  )
}
