import { useState } from 'react'
import { useQuery, useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Search, Trash2 } from 'lucide-react'
import { api, request, time, asDate, clip, type Info } from '@/lib/api'
import { Checkbox } from '@/components/ui/checkbox'
import { type Order, states, State, OrderAmount, OrderId, Detail } from './transactions'
import {
  Heading,
  Panel,
  Field,
  Text,
  Pick,
  Button,
  Grid,
  Status,
  Pager,
  first,
  Confirm,
  CopyButton,
  PaymentTypeLabel,
} from './common'
const filters = {
  order_id: '',
  trade_id: '',
  trade_type: '',
  address: '',
  status: '',
  start_at: '',
  end_at: '',
}
const actions = { paid: '补单', manual_notify: '手动回调', cancel: '取消订单', del: '删除订单' }
type Action = keyof typeof actions
export default function Orders({ info }: { info: Info }) {
  const [draft, set] = useState(filters)
  const [query, apply] = useState(filters)
  const [paging, page] = useState(first)
  const [id, detail] = useState(0)
  const [ids, select] = useState<number[]>([])
  const [confirm, ask] = useState<{ action: Action; ids: number[]; row?: Order }>()
  const [hash, ref] = useState('')
  const body = {
    ...query,
    ...paging,
    sort: 'desc',
    status: query.status ? +query.status : undefined,
    start_at: asDate(query.start_at),
    end_at: asDate(query.end_at),
  }
  const q = useQuery({ queryKey: ['orders', body], queryFn: () => request<Order[]>('order/list', body) })
  const rows = q.data?.data || []
  const run = useMutation({
    mutationFn: () => {
      const { action, ids } = confirm!
      return api(
        'order/' + action,
        action === 'del' ? { ids } : { id: ids[0], ...(action === 'paid' ? { ref_hash: hash.trim() } : {}) }
      )
    },
    onSuccess: () => {
      toast.success('操作成功')
      ask(undefined)
      select([])
      if (confirm?.action === 'del' && confirm.ids.length === rows.length && paging.page > 1)
        page({ ...paging, page: paging.page - 1 })
      else q.refetch()
    },
  })
  const button = (action: Action, row: Order) => (
    <Button
      size="sm"
      variant="ghost"
      className={action === 'del' ? 'bad' : ''}
      onClick={() => {
        ref(row.ref_hash || '')
        ask({ action, ids: [row.id], row })
      }}
    >
      {actions[action]}
    </Button>
  )
  const refresh = (f: typeof filters) => {
    apply(f)
    page(first)
    select([])
    if (f === query && paging.page === 1) q.refetch()
  }
  return (
    <div className="space-y-5">
      <Heading title="交易订单" />
      <Panel>
        <form
          className="filters"
          onSubmit={(e) => {
            e.preventDefault()
            refresh(draft)
          }}
        >
          {(
            [
              ['order_id', '商户订单号'],
              ['trade_id', '交易单号'],
              ['address', '收款地址'],
            ] as const
          ).map(([key, title]) => (
            <Text
              key={key}
              title={title}
              value={draft[key]}
              onChange={(e) => set({ ...draft, [key]: e.target.value })}
            />
          ))}
          <Field title="交易类型">
            <Pick
              label="交易类型"
              value={draft.trade_type}
              options={info.trade_type}
              all="全部类型"
              onChange={(v) => set({ ...draft, trade_type: v })}
              optionContent={(type, label) => <PaymentTypeLabel type={type} label={label} />}
            />
          </Field>
          <Field title="交易状态">
            <Pick
              label="交易状态"
              value={draft.status}
              options={states}
              all="全部状态"
              onChange={(v) => set({ ...draft, status: v })}
            />
          </Field>
          <Text
            title="创建时间从"
            type="datetime-local"
            step={1}
            value={draft.start_at}
            onChange={(e) => set({ ...draft, start_at: e.target.value })}
          />
          <Text
            title="创建时间至"
            type="datetime-local"
            step={1}
            min={draft.start_at}
            value={draft.end_at}
            onChange={(e) => set({ ...draft, end_at: e.target.value })}
          />
          <div className="actions">
            <Button>
              <Search />
              查询
            </Button>
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                set(filters)
                refresh(filters)
              }}
            >
              重置
            </Button>
          </div>
        </form>
      </Panel>
      <Panel
        title="订单列表"
        className="[&_th:last-child]:text-right"
        flush
        action={
          <Button
            variant="outline"
            size="sm"
            disabled={!ids.length}
            onClick={() => ask({ action: 'del', ids })}
          >
            <Trash2 />
            批量删除 ({ids.length})
          </Button>
        }
      >
        {!q.data || q.error ? (
          <Status error={q.error} retry={q.refetch} />
        ) : (
          <>
            <Grid
              heads={[
                <Checkbox
                  aria-label="全选本页"
                  checked={ids.length === rows.length ? true : ids.length ? 'indeterminate' : false}
                  onCheckedChange={(v) => select(v ? rows.map((r) => r.id) : [])}
                />,
                '订单号',
                '交易类型',
                '金额 / 数量',
                '状态',
                '创建时间',
                '操作',
              ]}
              ids={rows.map((r) => r.id)}
              rows={rows.map((r) => [
                <Checkbox
                  aria-label={'选择 ' + r.order_id}
                  checked={ids.includes(r.id)}
                  onCheckedChange={(v) => select(v ? [...ids, r.id] : ids.filter((i) => i !== r.id))}
                />,
                <OrderId row={r} open={() => detail(r.id)} />,
                <div>
                  <PaymentTypeLabel type={r.trade_type} label={info.trade_type[r.trade_type] || r.trade_type || '待选择'} />
                  {r.address && (
                    <div className="text-xs text-muted-foreground" title={r.address}>
                      {clip(r.address, 6)}
                      <CopyButton value={r.address} />
                    </div>
                  )}
                </div>,
                <div className="grid w-44 gap-1 text-left md:w-auto">
                  <OrderAmount value={r.money} code={r.fiat} />
                  <div className="text-muted-foreground">
                    <OrderAmount value={r.amount} code={r.crypto} />
                  </div>
                </div>,
                <div>
                  <State status={r.status} />
                  {r.status === 2 && (
                    <div className="mt-1 text-xs text-muted-foreground">
                      {r.notify_state ? '回调成功' : '回调失败'}
                    </div>
                  )}
                </div>,
                <div>
                  {time(r.created_at).slice(0, 10)}
                  <div className="muted">{time(r.created_at).slice(11)}</div>
                </div>,
                <div className="actions justify-end gap-0">
                  <Button variant="ghost" size="sm" onClick={() => detail(r.id)}>
                    详情
                  </Button>
                  {![2, 4].includes(r.status) && button('paid', r)}
                  {r.status === 1 && button('cancel', r)}
                  {r.status === 2 && !r.notify_state && button('manual_notify', r)}
                  {button('del', r)}
                </div>,
              ])}
            />
            <Pager
              paging={paging}
              onChange={(v) => {
                page(v)
                select([])
              }}
              total={q.data.total}
            />
          </>
        )}
      </Panel>
      {!!id && (
        <Detail
          id={id}
          info={info}
          close={() => detail(0)}
          action={(action, row) => {
            detail(0)
            ask({ action, ids: [row.id], row })
          }}
        />
      )}
      {confirm && (
        <Confirm
          title={actions[confirm.action]}
          detail={
            (confirm.row ? '订单 ' + confirm.row.order_id + '。' : '') +
            {
              paid: '将标记为已支付并触发通知，请先核实实际到账。',
              cancel: '取消后用户无法继续支付。',
              manual_notify: '将再次向商户发送付款通知。',
              del: '永久删除 ' + confirm.ids.length + ' 笔订单，无法恢复。',
            }[confirm.action]
          }
          close={() => ask(undefined)}
          busy={run.isPending}
          run={() => run.mutate()}
        >
          {confirm.action === 'paid' && (
            <Text title="交易哈希" maxLength={128} value={hash} onChange={(e) => ref(e.target.value)} />
          )}
        </Confirm>
      )}
    </div>
  )
}
