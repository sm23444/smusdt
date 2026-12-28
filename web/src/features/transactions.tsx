import { useQuery } from '@tanstack/react-query'
import { api, clip, time, safeURL, type Info } from '@/lib/api'
import {
  Badge,
  Modal,
  Status,
  Facts,
  CopyButton,
  Button,
  OrderCurrencyIcon,
  PaymentTypeLabel,
  orderCoin,
  isExchange,
  cn,
} from './common'
export type Order = {
  id: number
  order_id: string
  trade_id: string
  trade_type: string
  money: string
  amount: string
  fiat: string
  crypto: string
  status: number
  created_at: string
  confirmed_at: string
  expired_at: string
  notify_state: number
  notify_num: number
  notify_url: string
  return_url: string
  api_type: string
  ref_hash: string
  ref_block_num: number
  address: string
  from_address: string
  rate: string
  tx_url: string
  name: string
  currency_limit: string
  wallet?: { name: string }
}
export const states: Record<string, string> = {
  1: '等待支付',
  2: '交易成功',
  3: '已过期',
  4: '已取消',
  5: '等待确认',
  6: '确认失败',
}
export function paymentReference(row: Pick<Order, 'status' | 'ref_hash' | 'trade_id'>) {
  const reference = row.ref_hash?.trim()
  return [2, 5, 6].includes(row.status) && reference && reference !== row.trade_id ? reference : ''
}
export function State({ row, callback = false }: { row: Order; callback?: boolean }) {
  if (callback && row.api_type === 'admin') return null

  const { status, notify_state } = row
  const success = callback ? !!notify_state : status === 2
  const failed = callback ? status === 2 && !notify_state : status === 6
  const waiting = !callback && (status === 1 || status === 5)
  const notification = success ? '回调成功' : failed ? '回调失败' : '未回调'
  return (
    <Badge
      variant="secondary"
      className={cn(
        'h-6 w-18 rounded-md',
        success && 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400',
        failed && 'bg-red-500/10 text-red-700 dark:text-red-400',
        waiting && 'bg-orange-500/10 text-orange-700 dark:text-orange-400'
      )}
    >
      {callback ? notification : states[status] || '未知'}
    </Badge>
  )
}
const fiatAmount = new Intl.NumberFormat('zh-CN', {
  useGrouping: false,
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})
function formatFiat(money: string) {
  const amount = Number(money)
  return money?.trim() && Number.isFinite(amount) ? fiatAmount.format(amount) : '—'
}
export function OrderAmount({ row, crypto = false }: { row: Order; crypto?: boolean }) {
  if (crypto && !row.trade_type) return <span className="text-muted-foreground">—</span>
  const code = crypto ? orderCoin(row.trade_type, row.crypto) : row.fiat.toUpperCase()
  const value = crypto ? row.amount : formatFiat(row.money)
  return (
    <span className="grid grid-cols-[1.125rem_3rem_1fr] items-center gap-1.5 text-left tabular-nums">
      <OrderCurrencyIcon code={code} />
      <span>{code}</span>
      <span className="min-w-0 break-all max-md:whitespace-normal" title={crypto ? row.amount : row.money}>
        {value}
      </span>
    </span>
  )
}
export function OrderId({ row, open }: { row: Order; open: () => void }) {
  return (
    <div className="order-lines max-md:justify-items-end">
      <div className="flex items-center gap-1">
        <Button variant="link" className="h-6 min-w-0 p-0" title={row.order_id} onClick={open}>
          <span className="truncate">{clip(row.order_id, 12)}</span>
        </Button>
        <CopyButton value={row.order_id} className="size-6" />
      </div>
      <div className="text-xs text-muted-foreground" title={row.trade_id}>
        {clip(row.trade_id, 12)}
      </div>
    </div>
  )
}
export function Detail({
  id,
  close,
  info,
  action,
}: {
  id: number
  close: () => void
  info: Info
  action?: (type: 'manual_notify' | 'cancel' | 'del', row: Order) => void
}) {
  const q = useQuery({ queryKey: ['detail', id], queryFn: () => api<Order>('order/detail', { id }) })
  const r = q.data
  const withCopy = (value: string) =>
    value && (
      <>
        {value}
        <CopyButton value={value} />
      </>
    )
  return (
    <Modal
      title="订单详情"
      close={close}
      wide
      footer={
        r && action ? (
          <>
            {r.status === 2 && r.api_type !== 'admin' && !r.notify_state && (
              <Button onClick={() => action('manual_notify', r)}>手动回调</Button>
            )}
            {r.status === 1 && <Button onClick={() => action('cancel', r)}>取消订单</Button>}
            <Button variant="destructive" onClick={() => action('del', r)}>
              删除订单
            </Button>
          </>
        ) : undefined
      }
    >
      {r ? (
        <Facts
          values={{
            订单状态: <State row={r} />,
            商户订单号: (
              <>
                {r.order_id}
                <CopyButton value={r.order_id} />
              </>
            ),
            交易单号: (
              <>
                {r.trade_id}
                <CopyButton value={r.trade_id} />
              </>
            ),
            商品名称: r.name,
            订单金额: <OrderAmount row={r} />,
            支付数量: <OrderAmount row={r} crypto />,
            交易汇率: r.trade_type ? r.rate : '—',
            支付方式: <PaymentTypeLabel type={r.trade_type} info={info} />,
            限定币种: r.currency_limit,
            ...(isExchange(r.trade_type)
              ? {
                  收款UID: withCopy(r.address),
                  交易所流水号: withCopy(paymentReference(r)) || '—',
                  转账类型: '交易所内部 UID 转账',
                }
              : {
                  收款地址: withCopy(r.address),
                  付款地址: withCopy(r.from_address),
                  交易哈希: paymentReference(r) ? (
                    safeURL(r.tx_url) ? (
                      <a className="underline" href={safeURL(r.tx_url)} target="_blank" rel="noreferrer">
                        {paymentReference(r)}
                      </a>
                    ) : (
                      withCopy(paymentReference(r))
                    )
                  ) : (
                    '—'
                  ),
                  区块高度: r.ref_block_num,
                }),
            创建时间: time(r.created_at),
            过期时间: time(r.expired_at),
            确认时间: time(r.confirmed_at),
            接口类型: r.api_type,
            ...(r.api_type !== 'admin' ? { 回调状态: <State row={r} callback /> } : {}),
            回调次数: String(r.notify_num ?? 0),
            异步通知: r.notify_url,
            同步地址: r.return_url,
          }}
        />
      ) : (
        <Status error={q.error} retry={q.refetch} />
      )}
    </Modal>
  )
}
