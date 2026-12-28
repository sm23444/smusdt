import { useState } from 'react'
import { useQuery, useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Pencil, RefreshCw } from 'lucide-react'
import { api } from '@/lib/api'
import { amount, formula, mode, modes, ordered, type Mode } from '@/lib/quotes'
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
  Multi,
  Badge,
  Modal,
  Facts,
  FiatLabel,
  CryptoLabel,
} from './common'
import { RateSettings } from './rate-settings'
import type { Rate } from './rates'
type Rule = { key: string; fiat: string; crypto: string; syntax: string }
function RuleEdit({ rule, close, refresh }: { rule: Rule; close: () => void; refresh: () => void }) {
  const { crypto, fiat } = rule
  const [kind, select] = useState(mode(rule.syntax))
  const [value, set] = useState(rule.syntax.replace(/^[~+]/, ''))
  const q = useQuery({
    queryKey: ['base', fiat, crypto],
    queryFn: () => api<Rate[]>('rate/list', { fiat, crypto, page: 1, size: 1, sort: 'desc' }),
  })
  const base = q.data?.[0]?.raw_rate
  const n = Number(value)
  const syntax =
    kind === 'market' ? '' : (kind === 'factor' ? '~' : kind === 'offset' && n >= 0 ? '+' : '') + String(n)
  const preview =
    kind === 'constant'
      ? n
      : base == null || kind === 'market'
        ? base
        : Math.round((kind === 'factor' ? base * n : base + n) * 10000) / 10000
  const error =
    kind === 'market'
      ? ''
      : !/^[+-]?(?:\d+(?:\.\d{0,6})?|\.\d{1,6})$/.test(value)
        ? '请输入有效金额，最多 6 位小数'
        : Math.abs(n) > 999999
          ? '数值不能超过 999999'
          : kind === 'constant' && n <= 0
            ? '固定汇率必须大于 0'
            : kind === 'factor' && (n <= 0 || n > 10)
              ? '倍数应大于 0 且不超过 10'
              : preview != null && preview <= 0
                ? '试算汇率必须大于 0'
                : ''
  const save = useMutation({
    mutationFn: () => api('rate/set_syntax', { crypto, fiat, syntax }),
    onSuccess: () => {
      toast.success('规则已保存，下次同步生效')
      refresh()
      close()
    },
  })
  return (
    <Modal
      title={'编辑汇率 · ' + crypto + ' / ' + fiat}
      description="修改从下次同步开始生效，不影响历史订单。"
      close={close}
      busy={save.isPending}
      footer={
        <Button disabled={!!error || save.isPending || q.isPending} onClick={() => save.mutate()}>
          保存规则
        </Button>
      }
    >
      <div className="grid grid-cols-2 gap-2">
        {Object.entries(modes).map(([key, label]) => (
          <Button
            key={key}
            variant={kind === key ? 'default' : 'outline'}
            onClick={() => {
              if (kind !== key) {
                select(key as Mode)
                set(key === mode(rule.syntax) ? rule.syntax.replace(/^[~+]/, '') : '')
              }
            }}
          >
            {label}
          </Button>
        ))}
      </div>
      {kind !== 'market' && (
        <Text
          title={{ factor: '汇率倍数', constant: '固定汇率', offset: '浮动金额（可填负数）' }[kind]}
          placeholder={{ factor: '例如 1.02', constant: '例如 7.4', offset: '例如 0.3 或 -0.2' }[kind]}
          value={value}
          onChange={(e) => set(e.target.value.trim())}
        />
      )}
      {error && (
        <p className="bad text-sm" role="alert">
          {error}
        </p>
      )}
      <div className="rounded-lg bg-muted/50 px-4">
        <Facts
          values={{
            基准汇率: q.isPending
              ? '读取中…'
              : q.error
                ? '读取失败'
                : base == null
                  ? '暂无同步记录'
                  : amount(base),
            计算方式: error ? '—' : formula(syntax, fiat),
            试算汇率: (
              <strong>
                {error ? '—' : amount(preview)} {fiat}
              </strong>
            ),
          }}
        />
      </div>
    </Modal>
  )
}
export default function Rules() {
  const [fiats, choose] = useState<string[]>([])
  const [coins, select] = useState<string[]>([])
  const [type, filter] = useState('')
  const [paging, page] = useState(first)
  const [editing, edit] = useState<Rule>()
  const q = useQuery({ queryKey: ['rules'], queryFn: () => api<Rule[]>('rate/syntax', {}) })
  const data = q.data || []
  const f = ordered(data.map((r) => r.fiat)),
    c = ordered(data.map((r) => r.crypto))
  const rows = data
    .filter(
      (r) =>
        (!coins.length || coins.includes(r.crypto)) &&
        (!fiats.length || fiats.includes(r.fiat)) &&
        (!type || mode(r.syntax) === type)
    )
    .sort((a, b) => f.indexOf(a.fiat) - f.indexOf(b.fiat) || c.indexOf(a.crypto) - c.indexOf(b.crypto))
  const visible = rows.slice((paging.page - 1) * paging.size, paging.page * paging.size)
  const reset = () => page({ ...paging, page: 1 })
  return (
    <div className="space-y-5">
      <Heading title="汇率配置" />
      <RateSettings />
      <Panel
        title="交易对规则"
        description={data.length + ' 个交易对 · ' + data.filter((r) => r.syntax).length + ' 个自定义规则'}
        flush
        action={
          <Button size="icon" variant="outline" aria-label="刷新规则" onClick={() => q.refetch()}>
            <RefreshCw />
          </Button>
        }
      >
        <div className="filters px-6">
          <Multi
            label="全部法币"
            checkAtEnd
            options={f}
            values={fiats}
            onChange={(v) => {
              choose(v)
              reset()
            }}
            optionContent={(_, code) => <FiatLabel code={code} />}
          />
          <Multi
            label="全部加密货币"
            checkAtEnd
            options={c}
            values={coins}
            optionContent={(code) => <CryptoLabel code={code} />}
            onChange={(v) => {
              select(v)
              reset()
            }}
          />
          <Pick
            label="计价规则"
            all="全部规则"
            value={type}
            options={modes}
            onChange={(v) => {
              filter(v)
              reset()
            }}
          />
          <Button
            variant="outline"
            onClick={() => {
              choose([])
              select([])
              filter('')
              reset()
            }}
          >
            重置
          </Button>
        </div>
        {q.isPending || q.error ? (
          <Status error={q.error} retry={q.refetch} />
        ) : (
          <>
            <Grid
              heads={['交易对', '计价规则', '计算方式', '规则值', '操作']}
              ids={visible.map((r) => r.key)}
              rows={visible.map((r) => [
                <Pair coin={r.crypto} fiat={r.fiat} />,
                <Badge variant={r.syntax ? 'secondary' : 'outline'}>{modes[mode(r.syntax)]}</Badge>,
                formula(r.syntax, r.fiat),
                r.syntax || '—',
                <Button size="sm" variant="ghost" onClick={() => edit(r)}>
                  <Pencil />
                  编辑
                </Button>,
              ])}
            />
            <Pager paging={paging} total={rows.length} onChange={page} />
          </>
        )}
      </Panel>
      {editing && (
        <RuleEdit
          rule={editing}
          close={() => edit(undefined)}
          refresh={() => {
            q.refetch()
            reset()
          }}
        />
      )}
    </div>
  )
}
