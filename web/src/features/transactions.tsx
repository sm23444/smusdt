import { useQuery } from '@tanstack/react-query'
import { api, clip, time, safeURL, fiatIcon, icon, type Info } from '@/lib/api'
import { Badge, Modal, Status, Facts, CopyButton, Button, PaymentTypeLabel } from './common'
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
export function State({ status }: { status: number }) {
  return (
    <Badge
      variant="secondary"
      className={
        status === 2
          ? 'good bg-emerald-500/10'
          : status === 6
            ? 'bad'
            : status === 1 || status === 5
              ? 'text-amber-600 bg-amber-500/10'
              : ''
      }
    >
      {states[status] || '未知'}
    </Badge>
  )
}
export function OrderAmount({ value, code }: { value: string; code: string }) {
  const currency = code?.toUpperCase() || ''
  const logo = fiatIcon(currency) || icon(currency === 'USDT0' ? 'USDT' : currency)
  return (
    <span className="flex items-center gap-1.5 [dd_&]:max-w-44">
      <span className="size-5 shrink-0">
        {logo && <img className="size-full object-contain" src={logo} alt="" />}
      </span>
      <span className="shrink-0">{currency}</span>
      <span className="ml-auto min-w-0 pl-1 text-right tabular-nums max-md:break-all max-md:whitespace-normal">{value}</span>
    </span>
  )
}
export function OrderId({ row, open }: { row: Order; open: () => void }) {
  return (
    <div>
      <Button variant="link" className="h-auto p-0" title={row.order_id} onClick={open}>
        {clip(row.order_id, 12)}
      </Button>
      <CopyButton value={row.order_id} />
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
  const exchange = r && /^(usdt|usdc)\.(okx|binance)$/.test(r.trade_type)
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
            {r.status === 2 && !r.notify_state && (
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
            订单状态: <State status={r.status} />,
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
            订单金额: <OrderAmount value={r.money} code={r.fiat} />,
            支付数量: <OrderAmount value={r.amount} code={r.crypto} />,
            交易汇率: r.rate,
            支付方式: <PaymentTypeLabel type={r.trade_type} label={info.trade_type[r.trade_type] || r.trade_type} />,
            限定币种: r.currency_limit,
            ...(exchange
              ? {
                  收款UID: withCopy(r.address),
                  交易所流水号: withCopy(r.ref_hash),
                  转账类型: '交易所内部 UID 转账',
                }
              : {
                  收款地址: withCopy(r.address),
                  付款地址: withCopy(r.from_address),
                  交易哈希: safeURL(r.tx_url) ? (
                    <a className="underline" href={safeURL(r.tx_url)} target="_blank" rel="noreferrer">
                      {r.ref_hash}
                    </a>
                  ) : (
                    withCopy(r.ref_hash)
                  ),
                  区块高度: r.ref_block_num,
                }),
            创建时间: time(r.created_at),
            过期时间: time(r.expired_at),
            确认时间: time(r.confirmed_at),
            接口类型: r.api_type,
            回调状态: r.notify_state ? '成功' : r.status === 2 ? '失败' : '未回调',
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
