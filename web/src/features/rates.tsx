import { useState } from 'react'
import { useQuery, useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { RefreshCw, Repeat2, Search } from 'lucide-react'
import { request, api, time, asDate, type Info } from '@/lib/api'
import { amount, formula, mode, modes, ordered } from '@/lib/quotes'
import {
  Heading,
  Panel,
  Grid,
  Pager,
  first,
  Status,
  Button,
  Pair,
  Pick,
  Text,
  Field,
  Toggle,
  cn,
  FiatLabel,
  CryptoLabel,
} from './common'
export type Rate = {
  crypto: string
  fiat: string
  rate: string
  raw_rate: number
  syntax: string
  created_at: string
  id: number
}
function Spark({ values }: { values: number[] }) {
  if (values.length < 2 || !values.every(Number.isFinite)) return <div className="h-9" />
  const low = Math.min(...values),
    spread = Math.max(...values) - low
  const line = values
    .map((x, i) => [(i * 160) / (values.length - 1), spread ? 32 - ((x - low) / spread) * 28 : 18].join(','))
    .join(' ')
  return (
    <svg className="h-9 w-full" viewBox="0 0 160 36" preserveAspectRatio="none" aria-hidden>
      <polygon points={'0,36 ' + line + ' 160,36'} fill="currentColor" opacity=".08" />
      <polyline
        points={line}
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  )
}
const blank = { fiat: '', crypto: '', from: '', to: '' }
export default function Rates({ info }: { info: Info }) {
  const coins = ordered(Object.keys(info.trade_crypto)),
    fiats = ordered(Object.keys(info.trade_fiat))
  const [unit, change] = useState(fiats[0] || 'CNY')
  const [paging, page] = useState(first)
  const [form, set] = useState(blank)
  const [query, apply] = useState(blank)
  const [showAll, setShowAll] = useState(false)
  const recent = useQuery({
    queryKey: ['quotes', unit],
    queryFn: () => api<Rate[]>('rate/list', { fiat: unit, page: 1, size: 24 * coins.length, sort: 'desc' }),
  })
  const body = {
    fiat: query.fiat,
    crypto: query.crypto,
    ...paging,
    sort: 'desc',
    collapse_unchanged: !showAll,
    datetime: query.from ? [asDate(query.from), asDate(query.to)] : [],
  }
  const q = useQuery({ queryKey: ['rates', body], queryFn: () => request<Rate[]>('rate/list', body) })
  const rows = q.data?.data || []
  const refresh = () => {
    q.refetch()
    recent.refetch()
  }
  const sync = useMutation({
    mutationFn: () => api('rate/sync', {}),
    onSuccess: () => {
      toast.success('同步完成')
      refresh()
    },
  })
  function search(filter: typeof blank) {
    if (!filter.from !== !filter.to || filter.from > filter.to) return toast.error('请选择完整、有效的时间范围')
    set(filter)
    apply(filter)
    page({ ...paging, page: 1 })
    if (filter === query && paging.page === 1) q.refetch()
  }
  return (
    <div className="space-y-5">
      <Heading title="同步记录">
        <Button variant="outline" onClick={refresh} disabled={q.isFetching || recent.isFetching}>
          <RefreshCw />
          刷新
        </Button>
        <Button disabled={sync.isPending} onClick={() => sync.mutate()}>
          <Repeat2 />
          {sync.isPending ? '同步中…' : '立即同步'}
        </Button>
      </Heading>
      <Panel
        title="近期订单汇率"
        action={
          <Pick
            label="趋势法币"
            value={unit}
            options={fiats}
            onChange={change}
            optionContent={(_, code) => <FiatLabel code={code} />}
          />
        }
      >
        {recent.isPending || recent.error ? (
          <Status error={recent.error} retry={recent.refetch} />
        ) : (
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
            {coins.map((coin) => {
              const series = (recent.data || []).filter((r) => r.crypto === coin).slice(0, 24)
              const prior = Number(series[1]?.rate)
              const delta = prior > 0 ? (+series[0].rate / prior - 1) * 100 : NaN
              return (
                <button
                  key={coin}
                  onClick={() => search({ ...blank, crypto: coin, fiat: unit })}
                  title={time(series[0]?.created_at) + ' · 查看明细'}
                  className={cn(
                    'min-w-0 rounded-xl border p-3 text-left transition hover:border-primary',
                    query.fiat === unit && query.crypto === coin && 'border-primary bg-muted/40'
                  )}
                >
                  <Pair coin={coin} />
                  <div className="mt-3 text-lg font-semibold break-all">{amount(series[0]?.rate)}</div>
                  <div
                    className={cn(
                      'mt-1 space-y-2 text-xs',
                      delta > 0 ? 'good' : delta < 0 ? 'bad' : 'text-muted-foreground'
                    )}
                  >
                    <div>
                      {Number.isFinite(delta)
                        ? '较上次 ' + (delta > 0 ? '+' : '') + delta.toFixed(2) + '%'
                        : series.length
                          ? '暂无对比'
                          : '暂无记录'}
                    </div>
                    <Spark values={series.map((r) => +r.rate).reverse()} />
                  </div>
                </button>
              )
            })}
          </div>
        )}
      </Panel>
      <Panel title="同步明细" flush>
        <form
          className="grid items-end gap-3 px-4 md:px-6 sm:grid-cols-2 xl:grid-cols-[1fr_1fr_1.6fr_1.6fr_auto]"
          onSubmit={(e) => {
            e.preventDefault()
            search(form)
          }}
        >
          <Field title="交易法币">
            <Pick
              label="交易法币"
              all="全部法币"
              options={fiats}
              value={form.fiat}
              onChange={(v) => set({ ...form, fiat: v })}
              optionContent={(_, code) => <FiatLabel code={code} />}
            />
          </Field>
          <Field title="加密货币">
            <Pick
              label="加密货币"
              all="全部币种"
              options={coins}
              value={form.crypto}
              onChange={(v) => set({ ...form, crypto: v })}
              optionContent={(code) => <CryptoLabel code={code} />}
            />
          </Field>
          <Text
            title="开始时间"
            type="datetime-local"
            step={1}
            value={form.from}
            onChange={(e) => set({ ...form, from: e.target.value })}
          />
          <Text
            title="结束时间"
            type="datetime-local"
            step={1}
            min={form.from}
            value={form.to}
            onChange={(e) => set({ ...form, to: e.target.value })}
          />
          <div className="actions">
            <Button>
              <Search />
              查询
            </Button>
            <Button type="button" variant="outline" onClick={() => search(blank)}>
              重置
            </Button>
          </div>
        </form>
        <div className="flex justify-end px-4 md:px-6">
          <Toggle
            title="显示全部采样"
            checked={showAll}
            onChange={(value) => {
              setShowAll(value)
              page((current) => ({ ...current, page: 1 }))
            }}
          />
        </div>
        {q.error || !q.data ? (
          <Status error={q.error} retry={q.refetch} />
        ) : (
          <>
            <Grid
              heads={['交易对', '订单汇率', '计价规则', '同步时间']}
              ids={rows.map((r) => r.id)}
              rows={rows.map((r) => [
                <Pair coin={r.crypto} fiat={r.fiat} />,
                <div>
                  <strong>{amount(r.rate)}</strong>
                  {Number(r.rate) !== r.raw_rate && (
                    <div className="text-xs text-muted-foreground">基准 {amount(r.raw_rate)}</div>
                  )}
                </div>,
                r.syntax ? (
                  <div>
                    {modes[mode(r.syntax)]}
                    {mode(r.syntax) !== 'constant' && (
                      <div className="text-xs text-muted-foreground">{formula(r.syntax, r.fiat)}</div>
                    )}
                  </div>
                ) : (
                  modes.market
                ),
                time(r.created_at),
              ])}
            />
            <Pager paging={paging} total={q.data.total} onChange={page} />
          </>
        )}
      </Panel>
    </div>
  )
}
