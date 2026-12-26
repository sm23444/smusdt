import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Check, Plus, Search, Wallet as WalletIcon } from 'lucide-react'
import { toast } from 'sonner'
import { Checkbox } from '@/components/ui/checkbox'
import { Textarea } from '@/components/ui/textarea'
import { api, request, type Dict, clip, icon, time } from '@/lib/api'
import {
  Heading,
  Panel,
  Button,
  Text,
  Grid,
  Pager,
  first,
  Status,
  Field,
  Pick,
  Modal,
  Facts,
  Confirm,
  CopyButton,
  Badge,
  NetworkIcon,
  cn,
} from './common'

type Method = { network: string; crypto: string; family: string }
type Methods = Record<string, Method>
type Wallet = {
  id: number
  name: string
  address: string
  remark: string
  trade_type: string
  status: number
  created_at: string
  updated_at: string
}
type Target = { key: string; revision: string }
type Group = Target & { items: Wallet[] }
type WalletData = { groups: Group[]; methods: Methods }
type Action = { kind: 'detail' | 'edit' | 'delete'; group: Group } | { kind: 'add'; group?: undefined }
const filters = { name: '', address: '', network: '', crypto: '' }
const networks: Dict = {
  tron: 'Tron',
  ethereum: 'Ethereum',
  bsc: 'BSC',
  polygon: 'Polygon',
  arbitrum: 'Arbitrum One',
  plasma: 'Plasma',
  solana: 'Solana',
  aptos: 'Aptos',
  ton: 'TON',
}
const coins = ['USDT', 'USDC', 'ETH', 'BNB', 'TRX', 'GRAM']
const targetOf = ({ key, revision }: Group) => ({ key, revision })
const unique = (values: string[]) => [...new Set(values)]
const symbol = ({ network, crypto }: Pick<Method, 'network' | 'crypto'>) =>
  network === 'polygon' && crypto === 'USDT' ? 'USDT0' : crypto
function uniform<T>(values: T[]) {
  return values.every((v) => v === values[0]) ? values[0] : undefined
}

function familyOf(address: string) {
  if (/^0x[\da-fA-F]{40}$/.test(address)) return 'evm'
  if (/^(?:0[xX])?[\da-fA-F]{64}$/.test(address)) return 'aptos'
  if (/^T[1-9A-HJ-NP-Za-km-z]{33}$/.test(address)) return 'tron'
  if (/^UQ[\w-]{46}$/.test(address)) return 'ton'
  if (/^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(address)) return 'solana'
  return ''
}

function Network({ id }: { id: string }) {
  return (
    <span className="inline-flex items-center gap-2 whitespace-nowrap">
      <NetworkIcon id={id} className="size-5" />
      {networks[id]}
    </span>
  )
}
function Coin({ code }: { code: string }) {
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
      <img className="size-4 shrink-0 rounded-full" src={icon(code === 'USDT0' ? 'USDT' : code)} alt="" />
      {code}
    </span>
  )
}

function WalletEditor({
  group,
  methods,
  close,
  saved,
}: {
  group?: Group
  methods: Methods
  close: () => void
  saved: () => void
}) {
  const items = group?.items || []
  const original = items[0]?.address || ''
  const [address, setAddress] = useState(original)
  const initialName = uniform(items.map((w) => w.name))
  const initialRemark = uniform(items.map((w) => w.remark))
  const [name, setName] = useState(initialName || '')
  const [remark, setRemark] = useState(initialRemark || '')
  const [selected, select] = useState(() => items.filter((w) => w.status).map((w) => w.trade_type))
  const input = address.trim()
  const family = familyOf(input)
  const originalFamily = group ? methods[items[0].trade_type].family : ''
  const mismatch = !!group && family !== originalFamily
  const compatible = Object.entries(methods)
    .filter(([, m]) => m.family === family)
    .sort(([, a], [, b]) => coins.indexOf(a.crypto) - coins.indexOf(b.crypto))
  const candidates = Object.keys(networks).filter((id) => compatible.some(([, m]) => m.network === id))
  const active = candidates.filter((id) => selected.some((t) => methods[t].network === id))
  const showChoices = candidates.length > 0 && !mismatch
  const paused = !!group && selected.length === 0
  const save = useMutation({
    mutationFn: () =>
      api('wallet/save_group', {
        target: group && targetOf(group),
        name: initialName === undefined && !name.trim() ? undefined : name.trim(),
        remark: initialRemark === undefined && !remark ? undefined : remark,
        address: input,
        trade_types: selected,
      }),
    onSuccess: () => {
      toast.success(paused ? '已暂停该地址收款' : '钱包已保存')
      saved()
    },
  })
  function changeAddress(value: string) {
    if (!group && familyOf(value.trim()) !== family) select([])
    setAddress(value)
  }
  function toggle(trades: string[], checked: boolean) {
    select(checked ? unique([...selected, ...trades]) : selected.filter((t) => !trades.includes(t)))
  }
  const mixedHint = '各收款方式不同，留空保留原值'
  return (
    <Modal
      wide
      title={group ? '编辑钱包' : '添加钱包'}
      close={close}
      busy={save.isPending}
      footer={
        <Button
          disabled={!showChoices || (!group && !selected.length) || save.isPending}
          onClick={() => save.mutate()}
        >
          {save.isPending ? '保存中…' : paused ? '保存并暂停收款' : '保存'}
        </Button>
      }
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <Text
          title="钱包名称"
          maxLength={32}
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder={group && initialName === undefined ? mixedHint : '例如，主收款钱包'}
        />
        <Text
          title="备注"
          maxLength={255}
          value={remark}
          onChange={(e) => setRemark(e.target.value)}
          placeholder={group && initialRemark === undefined ? mixedHint : '选填'}
        />
      </div>
      <Field
        title="收款地址"
        hint={
          input && !showChoices ? (
            <span role="alert" className="bad">
              {mismatch && family
                ? '地址类型与现有钱包不同，请单独添加钱包。'
                : '无法识别地址，请检查格式。TON 请使用 UQ 开头的地址。'}
            </span>
          ) : group && original !== input ? (
            '修改地址会同时更新该钱包下的所有收款方式。'
          ) : undefined
        }
      >
        <Textarea
          rows={1}
          className="min-h-9 resize-none break-all font-mono font-normal placeholder:font-sans"
          value={address}
          maxLength={128}
          spellCheck={false}
          autoComplete="off"
          onChange={(e) => changeAddress(e.target.value)}
          placeholder="粘贴链上地址，自动识别可选网络"
        />
      </Field>
      {showChoices ? (
        <section className="space-y-2" aria-label="收款网络和币种">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-sm font-medium">
              收款网络与币种
              <Badge variant="secondary">{family === 'evm' ? 'EVM' : networks[family]}</Badge>
            </div>
            <div className="flex items-center gap-2">
              <span aria-live="polite" className="text-xs text-muted-foreground">
                已选 {active.length} 个网络 · {selected.length} 种收款方式
              </span>
              {!!group && !!selected.length && (
                <Button type="button" variant="link" className="h-auto p-0 text-xs" onClick={() => select([])}>
                  暂停全部
                </Button>
              )}
            </div>
          </div>
          <div className="divide-y overflow-hidden rounded-lg border">
            {candidates.map((id) => {
              const options = compatible.filter(([, m]) => m.network === id)
              const trades = options.map(([trade]) => trade)
              const enabled = active.includes(id)
              return (
                <div
                  key={id}
                  className={cn(
                    'flex flex-col gap-2 px-3 py-2.5 text-sm sm:flex-row sm:items-center sm:justify-between',
                    enabled && 'bg-muted/40'
                  )}
                >
                  <label className="inline-flex cursor-pointer items-center gap-2 font-medium">
                    <Checkbox
                      className="rounded-[4px]"
                      checked={enabled}
                      aria-label={networks[id]}
                      onCheckedChange={(v) => toggle(v ? [trades[0]] : trades, !!v)}
                    />
                    <Network id={id} />
                  </label>
                  <div className="flex flex-wrap gap-1.5">
                    {options.map(([trade, method]) => {
                      const checked = selected.includes(trade)
                      return (
                        <Button
                          key={trade}
                          type="button"
                          size="sm"
                          variant="outline"
                          aria-label={networks[id] + ' ' + symbol(method)}
                          aria-pressed={checked}
                          onClick={() => toggle([trade], !checked)}
                          className={cn(
                            'h-8 gap-1.5 px-2 text-xs shadow-none has-[>svg]:px-2 max-sm:h-9',
                            checked && 'border-foreground/65 bg-background ring-1 ring-foreground/10'
                          )}
                        >
                          <Coin code={symbol(method)} />
                          <Check className={cn('size-3.5', !checked && 'invisible')} />
                        </Button>
                      )
                    })}
                  </div>
                </div>
              )
            })}
          </div>
          {paused ? (
            <p className="text-sm text-amber-700">保存后该地址将暂停接收新订单，原有配置保留。</p>
          ) : (
            <p className="text-xs leading-5 text-muted-foreground">
              勾选网络默认选中 {family === 'evm' ? 'USDT（Polygon 为 USDT0）' : 'USDT'}，也可直接点选币种。
              {group && '取消勾选会暂停对应收款方式。'}
            </p>
          )}
        </section>
      ) : (
        !input && (
          <div className="space-y-2 rounded-lg border border-dashed bg-muted/20 px-4 py-3">
            <div className="text-sm font-medium">支持的收款网络</div>
            <div className="flex flex-wrap gap-x-4 gap-y-2 text-xs text-muted-foreground">
              {Object.keys(networks)
                .filter((id) => Object.values(methods).some((m) => m.network === id))
                .map((id) => (
                  <Network key={id} id={id} />
                ))}
            </div>
          </div>
        )
      )}
    </Modal>
  )
}

function WalletDetail({ group, methods, close }: { group: Group; methods: Methods; close: () => void }) {
  const { items } = group
  const name = uniform(items.map((w) => w.name))
  const remark = uniform(items.map((w) => w.remark))
  const address = items[0].address
  return (
    <Modal wide title="钱包详情" close={close}>
      <Facts
        values={{
          钱包名称: name ?? '各收款方式单独设置',
          收款地址: (
            <>
              {address}
              <CopyButton value={address} />
            </>
          ),
          备注: remark ?? '各收款方式单独设置',
          创建时间: time(items[0].created_at),
          更新时间: time(
            items
              .map((w) => w.updated_at)
              .sort()
              .pop()
          ),
        }}
      />
      <Grid
        heads={['收款网络', '币种', '收款状态']}
        ids={items.map((w) => w.id)}
        rows={items.map((w) => {
          const m = methods[w.trade_type]
          return [
            <div className="grid gap-1">
              <Network id={m.network} />
              {name === undefined && <span className="text-xs text-muted-foreground">{w.name || '—'}</span>}
              {remark === undefined && (
                <span className="max-w-48 text-xs break-all whitespace-normal text-muted-foreground">
                  {w.remark || '—'}
                </span>
              )}
            </div>,
            <Coin code={symbol(m)} />,
            w.status ? '启用' : '停用',
          ]
        })}
      />
    </Modal>
  )
}

function walletColumns(group: Group, methods: Methods) {
  const { items } = group
  const address = items[0].address
  const active = items.filter((w) => w.status)
  const displayed = (active.length ? active : items).map((w) => methods[w.trade_type])
  const ids = unique(displayed.map((m) => m.network))
  const assets = unique(displayed.map(symbol))
  const names = unique(items.map((w) => w.name).filter(Boolean))
  return [
    <span className="block max-w-40 truncate font-medium" title={names.join('、')}>
      {names[0] || '未命名钱包'}
      {names.length > 1 && ' 等'}
    </span>,
    <span className="inline-flex items-center gap-1 font-mono text-xs" title={address}>
      {clip(address, 7)}
      <CopyButton value={address} />
    </span>,
    <span className="inline-flex items-center gap-1.5" title={ids.map((id) => networks[id]).join('、')}>
      {ids.length === 1 ? (
        <Network id={ids[0]} />
      ) : (
        <>
          {ids.map((id) => (
            <NetworkIcon key={id} id={id} className="size-5" />
          ))}
          <span className="text-xs text-muted-foreground">{ids.length} 个网络</span>
        </>
      )}
    </span>,
    <div className="flex max-w-52 flex-wrap justify-end gap-x-2.5 gap-y-1 text-xs md:justify-start">
      {assets.map((code) => (
        <Coin key={code} code={code} />
      ))}
    </div>,
    <Badge variant="secondary" className={active.length ? 'good' : ''}>
      {!active.length ? '停用' : active.length === items.length ? '启用' : '部分启用'}
    </Badge>,
  ]
}

export default function Wallets() {
  const [paging, page] = useState(first)
  const [draft, set] = useState(filters)
  const [query, apply] = useState(filters)
  const [action, open] = useState<Action>()
  const close = () => open(undefined)
  const body = { ...paging, ...query, sort: 'desc' }
  const q = useQuery({ queryKey: ['wallet', body], queryFn: () => request<WalletData>('wallet/groups', body) })
  const rows = q.data?.data.groups || []
  const methods = q.data?.data.methods || {}
  const options = Object.values(methods)
  const available = Object.fromEntries(
    Object.entries(networks).filter(([id]) => options.some((m) => m.network === id))
  )
  const currencies = coins.filter((c) =>
    options.some((m) => m.crypto === c && (!draft.network || m.network === draft.network))
  )
  function refresh() {
    close()
    if (action?.kind === 'add') {
      set(filters)
      apply(filters)
      page(first)
      if (paging.page !== first.page || paging.size !== first.size || Object.values(query).some(Boolean)) return
    } else if (paging.page > 1 && rows.length === 1 && action?.kind === 'delete') {
      page({ ...paging, page: paging.page - 1 })
      return
    }
    q.refetch()
  }
  const remove = useMutation({
    mutationFn: (group: Group) => api('wallet/del_group', targetOf(group)),
    onSuccess: () => {
      toast.success('已删除钱包')
      refresh()
    },
  })
  return (
    <div className="space-y-5">
      <Heading title="钱包管理">
        <Button disabled={!q.data || !!q.error} onClick={() => open({ kind: 'add' })}>
          <Plus />
          添加钱包
        </Button>
      </Heading>
      <Panel>
        <form
          className="grid grid-cols-1 items-end gap-3 sm:grid-cols-2 xl:grid-cols-[1fr_1.3fr_1fr_1fr_auto]"
          onSubmit={(e) => {
            e.preventDefault()
            apply(draft)
            page(first)
            if (query === draft) q.refetch()
          }}
        >
          <Text
            title="钱包名称"
            placeholder="输入名称"
            value={draft.name}
            onChange={(e) => set({ ...draft, name: e.target.value })}
          />
          <Text
            title="收款地址"
            placeholder="输入地址"
            value={draft.address}
            onChange={(e) => set({ ...draft, address: e.target.value })}
          />
          <Field title="收款网络">
            <Pick
              label="收款网络"
              value={draft.network}
              options={available}
              all="全部网络"
              onChange={(network) => set({ ...draft, network, crypto: '' })}
              optionContent={(id) => <Network id={id} />}
            />
          </Field>
          <Field title="收款币种">
            <Pick
              label="收款币种"
              value={draft.crypto}
              options={currencies}
              all="全部币种"
              onChange={(crypto) => set({ ...draft, crypto })}
              optionContent={(code) => <Coin code={symbol({ network: draft.network, crypto: code })} />}
            />
          </Field>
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
                apply(filters)
                page(first)
              }}
            >
              重置
            </Button>
          </div>
        </form>
      </Panel>
      <Panel title="收款钱包" flush>
        {q.error || !q.data ? (
          <Status error={q.error} retry={q.refetch} />
        ) : (
          <>
            {!rows.length ? (
              <div className="flex flex-col items-center gap-2 px-5 py-10 text-center">
                <WalletIcon className="mb-1 size-8 stroke-[1.5] text-muted-foreground" />
                {Object.values(query).some(Boolean) ? (
                  <span className="muted">没有符合条件的钱包</span>
                ) : (
                  <>
                    <span className="text-sm font-medium">暂无链上钱包</span>
                    <span className="muted">添加一个收款地址，即可选择多个网络和币种。</span>
                  </>
                )}
              </div>
            ) : (
              <Grid
                heads={['钱包名称', '收款地址', '收款网络', '收款币种', '收款状态', '操作']}
                ids={rows.map((r) => r.key)}
                rows={rows.map((group) => [
                  ...walletColumns(group, methods),
                  <div className="actions justify-end gap-0">
                    <Button variant="ghost" size="sm" onClick={() => open({ kind: 'detail', group })}>
                      详情
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => open({ kind: 'edit', group })}>
                      编辑
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      className="bad"
                      onClick={() => open({ kind: 'delete', group })}
                    >
                      删除
                    </Button>
                  </div>,
                ])}
              />
            )}
            <Pager paging={paging} onChange={page} total={q.data.total} />
          </>
        )}
      </Panel>
      {action?.kind === 'detail' && <WalletDetail group={action.group} methods={methods} close={close} />}
      {action?.kind === 'delete' && (
        <Confirm
          title="删除钱包"
          detail={
            '将永久删除此地址下全部 ' +
            action.group.items.length +
            ' 种收款方式，包括已停用的配置。请先确认没有待支付订单。'
          }
          close={close}
          busy={remove.isPending}
          run={() => remove.mutate(action.group)}
        >
          <div className="rounded-md bg-muted p-3 font-mono text-sm break-all">
            {action.group.items[0].address}
          </div>
        </Confirm>
      )}
      {(action?.kind === 'add' || action?.kind === 'edit') && (
        <WalletEditor group={action.group} methods={methods} close={close} saved={refresh} />
      )}
    </div>
  )
}
