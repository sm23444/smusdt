import { useId, useState, type ReactNode } from 'react'
import { Check, ChevronLeft, ChevronRight, ChevronsUpDown, Copy, LoaderCircle, X } from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { Status } from './basic'
export { Status, Text, SecretText, Field, Panel } from './basic'
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from '@/components/ui/select'
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogDescription,
  DialogHeader,
  DialogFooter,
} from '@/components/ui/dialog'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Table, TableHeader, TableHead, TableBody, TableRow, TableCell } from '@/components/ui/table'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import { copy, exchangeIcon, fiatIcon, icon, type Dict, type Info } from '@/lib/api'
export { Button, Switch, Input, Badge, cn }
type Child = { children?: ReactNode }
export function Heading({ title, description, children }: { title: string; description?: ReactNode } & Child) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        {description && <p className="muted mt-1">{description}</p>}
      </div>
      <div className="flex flex-wrap items-center gap-2">{children}</div>
    </div>
  )
}
export function Toggle({
  title,
  checked,
  onChange,
  hint,
  disabled,
}: {
  title: string
  checked: boolean
  onChange: (v: boolean) => void
  hint?: ReactNode
  disabled?: boolean
}) {
  const id = useId()
  return (
    <div className="flex items-center justify-between gap-4 py-2">
      <div>
        <Label htmlFor={id}>{title}</Label>
        {hint && <div className="muted mt-1.5">{hint}</div>}
      </div>
      <Switch id={id} checked={checked} onCheckedChange={onChange} disabled={disabled} />
    </div>
  )
}
type Options = Dict | string[]
function choices(values: Options) {
  return Array.isArray(values) ? values.map((v) => [v, v]) : Object.entries(values)
}
export function NetworkIcon({ id, className = 'size-6' }: { id: string; className?: string }) {
  const asset = icon(id, true)
  if (asset) return <img className={cn('shrink-0 rounded-full object-contain', className)} src={asset} alt="" />
  return (
    <span aria-hidden="true" className={cn('inline-flex shrink-0 items-center justify-center rounded-full border border-border bg-background text-[10px] font-semibold text-muted-foreground', className)}>
      {id.slice(0, 2).toUpperCase()}
    </span>
  )
}
export function ExchangeIcon({ id, className = 'size-6' }: { id: string; className?: string }) {
  const asset = exchangeIcon(id)
  return asset ? <img className={cn('shrink-0 rounded-full object-contain', className)} src={asset} alt="" /> : null
}
export function FiatIcon({ code, className = 'size-5' }: { code: string; className?: string }) {
  const asset = fiatIcon(code)
  return asset ? <img className={cn('shrink-0 rounded-full object-cover', className)} src={asset} alt="" /> : null
}
export function FiatLabel({ code }: { code: string }) {
  return <span className="inline-flex items-center gap-1.5 whitespace-nowrap"><FiatIcon code={code} />{code}</span>
}
export function CryptoLabel({ code }: { code: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
      <OrderCurrencyIcon code={code} />
      {code}
    </span>
  )
}
export function OrderCurrencyIcon({ code }: { code: string }) {
  const asset = icon(code === 'USDT0' ? 'USDT' : code)
  // 代币 SVG 的 24px 画布内有 18px 图形，ETH 和法币图片已铺满画布。
  return (
    <span className="inline-flex size-4.5 shrink-0 items-center justify-center">
      {asset ? (
        <img className={code === 'ETH' ? 'size-full rounded-full' : 'size-6 max-w-none shrink-0'} src={asset} alt="" />
      ) : (
        <FiatIcon code={code} className="size-full" />
      )}
    </span>
  )
}
const tokenNetworks: Dict = { trc20: 'tron', erc20: 'ethereum', bep20: 'bsc' }
const networkNames: Dict = { bsc: 'BSC', ton: 'TON', arbitrum: 'Arbitrum One' }
export function isExchange(type: string) {
  return /^(usdt|usdc)\.(okx|binance)$/.test(type)
}
export function orderCoin(type: string, code: string) {
  return type === 'usdt.polygon' ? 'USDT0' : code.toUpperCase()
}
export function PaymentTypeLabel({ type, info }: { type: string; info: Info }) {
  if (!type) return <span className="text-muted-foreground">未选择</span>
  // 稳定币使用 usdt.trc20，原生币使用 tron.trx。
  const [first, second] = type.toLowerCase().split('.')
  const token = first === 'usdt' || first === 'usdc'
  const channel = token ? second : first
  const network = tokenNetworks[channel] || channel
  const name = networkNames[network] || info.trade_network[network]
  if (!second || !name) return <span>{info.trade_type[type] || type}</span>
  const coin = orderCoin(type, token ? first : second)
  return (
    <span className="inline-flex flex-wrap items-center gap-1">
      <span className="inline-flex items-center gap-1 whitespace-nowrap">
        <OrderCurrencyIcon code={coin} />
        <span className="min-w-10">{coin}</span>
        <span className="text-muted-foreground">/</span>
      </span>
      <span className="inline-flex items-center gap-1 whitespace-nowrap">
        {isExchange(type) ? (
          <ExchangeIcon id={network} className="size-4.5" />
        ) : (
          <NetworkIcon id={network} className="size-4.5" />
        )}
        {tokenNetworks[channel] ? `${name} (${channel.toUpperCase()})` : name}
      </span>
    </span>
  )
}
export function TradeNetworkIcon({ id }: { id: string }) {
  return id === 'binance' || id === 'okx' ? <ExchangeIcon id={id} /> : <NetworkIcon id={id} />
}
export function Pick({
  label,
  placeholder = label,
  value,
  options,
  onChange,
  all,
  className,
  disabled,
  optionContent,
}: {
  label: string
  placeholder?: string
  value: string
  options: Options
  onChange: (v: string) => void
  all?: string
  className?: string
  disabled?: boolean
  optionContent?: (key: string, label: string) => ReactNode
}) {
  return (
    <Select
      value={value || (all ? '__all' : '')}
      onValueChange={(v) => onChange(v === '__all' ? '' : v)}
      disabled={disabled}
    >
      <SelectTrigger aria-label={label} className={cn('w-full min-w-0 bg-card', className)}>
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent>
        {all && <SelectItem value="__all">{all}</SelectItem>}
        {choices(options)
          .filter(([key]) => key)
          .map(([key, text]) => (
            <SelectItem key={key} value={key}>
              {optionContent ? optionContent(key, text) : text}
            </SelectItem>
          ))}
      </SelectContent>
    </Select>
  )
}
export function Multi({
  label,
  values,
  options,
  onChange,
  optionContent,
  checkAtEnd = false,
  confirmSelection = false,
}: {
  label: string
  values: string[]
  options: Options
  onChange: (v: string[]) => void
  optionContent?: (key: string, label: string) => ReactNode
  checkAtEnd?: boolean
  confirmSelection?: boolean
}) {
  const [search, set] = useState('')
  const [draft, setDraft] = useState<string[]>()
  const checked = draft ?? values
  const update = confirmSelection ? setDraft : onChange
  const selected = values.map((key) => [key, choices(options).find(([option]) => option === key)?.[1] || key])
  return (
    <Popover
      open={confirmSelection ? draft !== undefined : undefined}
      onOpenChange={(open) => {
        set('')
        if (confirmSelection) setDraft(open ? values : undefined)
      }}
    >
      <PopoverTrigger asChild>
        <Button type="button" variant="outline" className="w-full min-w-0 justify-between" aria-label={label}>
          <span className={cn('truncate', checkAtEnd && 'flex-1 text-left')}>
            {selected.length ? (
              <span className="inline-flex items-center gap-1.5">
                {selected.map(([key, text], index) => (
                  <span key={key} className="inline-flex items-center gap-1.5">
                    {index > 0 && '、'}
                    {optionContent ? optionContent(key, text) : text}
                  </span>
                ))}
              </span>
            ) : (
              label
            )}
          </span>
          <ChevronsUpDown className="text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="grid w-60 gap-1 p-2">
        <Input aria-label="搜索选项" placeholder="搜索" value={search} onChange={(e) => set(e.target.value)} />
        <div className="max-h-56 overflow-auto">
          {choices(options)
            .filter(([k, v]) => (k + v).toLowerCase().includes(search.toLowerCase()))
            .map(([k, v]) => (
              <Button
                key={k}
                type="button"
                aria-pressed={checked.includes(k)}
                className="w-full justify-start"
                variant="ghost"
                onClick={() => update(checked.includes(k) ? checked.filter((x) => x !== k) : [...checked, k])}
              >
                <Check className={cn(!checked.includes(k) && 'invisible', checkAtEnd && 'order-last ml-auto')} />
                {optionContent ? optionContent(k, v) : v}
              </Button>
            ))}
        </div>
        <div className={cn('grid gap-2', confirmSelection && 'grid-cols-2')}>
          <Button type="button" variant="secondary" onClick={() => update([])}>
            <X />
            清空选择
          </Button>
          {confirmSelection && (
            <Button
              type="button"
              onClick={() => {
                onChange(checked)
                setDraft(undefined)
              }}
            >
              <Check />
              确认
            </Button>
          )}
        </div>
      </PopoverContent>
    </Popover>
  )
}
export function Modal({
  title,
  description,
  children,
  close,
  busy,
  wide,
  footer,
}: {
  title: ReactNode
  description?: ReactNode
  close: () => void
  busy?: boolean
  wide?: boolean
  footer?: ReactNode
} & Child) {
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close()
      }}
    >
      <DialogContent
        className={cn('max-h-[90dvh] overflow-y-auto', wide && 'sm:max-w-2xl')}
        onInteractOutside={(e) => e.preventDefault()}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className={!description ? 'sr-only' : ''}>
            {description || title}
          </DialogDescription>
        </DialogHeader>
        {children}
        {footer && (
          <DialogFooter className="flex-wrap">
            <Button variant="outline" disabled={busy} onClick={close}>
              取消
            </Button>
            {footer}
          </DialogFooter>
        )}
      </DialogContent>
    </Dialog>
  )
}
export function Confirm({
  title,
  detail,
  run,
  close,
  busy,
  children,
}: { title: string; detail: string; run: () => void; close: () => void; busy: boolean } & Child) {
  return (
    <Modal
      title={title}
      description={detail}
      close={close}
      busy={busy}
      footer={
        <Button disabled={busy} variant="destructive" onClick={run}>
          {busy && <LoaderCircle className="animate-spin" />}确认{title}
        </Button>
      }
    >
      {children}
    </Modal>
  )
}
export function Grid({
  heads,
  rows,
  ids,
}: {
  heads: ReactNode[]
  rows: ReactNode[][]
  ids: (string | number)[]
}) {
  return !rows.length ? (
    <Status empty />
  ) : (
    <Table className="admin-data">
      <TableHeader>
        <TableRow>
          {heads.map((v, i) => (
            <TableHead key={i}>{v}</TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((row, i) => (
          <TableRow key={ids[i]}>
            {row.map((cell, j) => (
              <TableCell key={j} data-title={typeof heads[j] === 'string' ? heads[j] : ''}>
                {cell}
              </TableCell>
            ))}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
export type Paging = { page: number; size: number }
export const first = { page: 1, size: 10 }
export function Pager({
  paging,
  onChange,
  total = 0,
}: {
  paging: Paging
  onChange: (v: Paging) => void
  total?: number
}) {
  const { page, size } = paging
  const pages = Math.max(1, Math.ceil(total / size))
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 px-4 text-xs text-muted-foreground">
      <div className="flex items-center gap-2">
        共 {total} 条
        <Pick
          className="w-auto"
          label="每页条数"
          options={['10', '20', '30', '50', '100']}
          value={String(size)}
          onChange={(v) => onChange({ page: 1, size: +v })}
        />
      </div>
      <div className="flex items-center gap-2">
        <Button
          size="icon"
          variant="outline"
          aria-label="上一页"
          disabled={page <= 1}
          onClick={() => onChange({ page: page - 1, size })}
        >
          <ChevronLeft />
        </Button>
        <Input
          key={page}
          className="w-16 text-center"
          aria-label="跳转页码"
          type="number"
          min={1}
          max={pages}
          defaultValue={page}
          onKeyDown={(e) => {
            if (e.key === 'Enter') e.currentTarget.blur()
          }}
          onBlur={(e) => {
            const n = Number(e.target.value)
            if (n !== page && Number.isInteger(n) && n >= 1 && n <= pages) onChange({ page: n, size })
            else e.target.value = String(page)
          }}
        />{' '}
        / {pages}
        <Button
          size="icon"
          variant="outline"
          aria-label="下一页"
          disabled={page >= pages}
          onClick={() => onChange({ page: page + 1, size })}
        >
          <ChevronRight />
        </Button>
      </div>
    </div>
  )
}
export function Pair({ coin, fiat }: { coin: string; fiat?: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-sm font-semibold">
      {icon(coin) && <img src={icon(coin)} className="size-6 rounded-full bg-white" alt="" />}
      {coin}
      {fiat && <span className="inline-flex items-center gap-1.5 font-normal text-muted-foreground">/ <FiatLabel code={fiat} /></span>}
    </span>
  )
}
export function CopyButton({ value, className }: { value: string; className?: string }) {
  const [manual, setManual] = useState<string | null>(null)
  async function handleCopy() {
    if (await copy(value)) toast.success('已复制')
    else setManual(value)
  }
  return (
    <>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className={cn('size-7', className)}
        aria-label="复制"
        onClick={handleCopy}
      >
        <Copy className="size-3.5" />
      </Button>
      {manual !== null && (
        <Modal
          title="手动复制"
          description="浏览器未能自动复制。请按 Ctrl+C 或 ⌘C 复制完整内容，手机上可长按复制。"
          close={() => setManual(null)}
        >
          <Textarea
            aria-label="待复制内容"
            readOnly
            value={manual}
            className="max-h-48 break-all select-all"
            onFocus={(event) => event.currentTarget.select()}
          />
        </Modal>
      )}
    </>
  )
}
export function Facts({ values }: { values: Record<string, ReactNode> }) {
  return (
    <dl className="divide-y text-sm">
      {Object.entries(values).map(([k, v]) => (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 py-2.5" key={k}>
          <dt className="w-24 text-muted-foreground">{k}</dt>
          <dd className="min-w-32 flex-1 break-all">{v || '—'}</dd>
        </div>
      ))}
    </dl>
  )
}
