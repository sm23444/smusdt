import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import {
  Activity,
  CheckCircle2,
  ChevronDown,
  LoaderCircle,
  Plus,
  RefreshCw,
  Trash2,
  XCircle,
} from 'lucide-react'
import { toast } from 'sonner'
import { api, type Dict } from '@/lib/api'
import {
  Badge,
  Button,
  Confirm,
  Grid,
  Heading,
  Input,
  Modal,
  NetworkIcon,
  Panel,
  Pick,
  Status,
  Text,
  Toggle,
  cn,
} from './common'

const labels: Dict = {
  tron: 'Tron',
  ethereum: 'Ethereum',
  binance: 'BSC',
  polygon: 'Polygon',
  arbitrum: 'Arbitrum One',
  solana: 'Solana',
  aptos: 'Aptos',
  plasma: 'Plasma',
  ton: 'TON',
}
const networkOrder = Object.keys(labels)
const statusLabels: Dict = { ok: '正常', untested: '未检测', timeout: '超时', unavailable: '不可用' }
const progressLabels: Dict = { idle: '待机', warming: '预热中', ok: '正常', warning: '落后', stale: '过期' }
type Node = {
  id: number
  network: string
  protocol: string
  url: string
  origin: string
  enabled: boolean
  role: string
  status: string
  height?: number | null
  checked_at_ms?: number | null
  latency_ms?: number | null
  height_unit?: string
  scannable: boolean
}
type Progress = {
  network: string
  status: string
  target_height?: number | null
  cursor_height?: number | null
  lag_ms?: number | null
}
type Data = { nodes: Node[]; progress: Progress[] }
type Form = {
  network: string
  protocol: string
  url: string
  api_key: string
  history_url: string
  history_api_key: string
  fallback: boolean
}
const initialForm: Form = {
  network: 'ethereum',
  protocol: 'http',
  url: '',
  api_key: '',
  history_url: '',
  history_api_key: '',
  fallback: false,
}
function Network({ id }: { id: string }) {
  return (
    <span className="inline-flex shrink-0 items-center gap-2 font-medium">
      <NetworkIcon id={id} />
      {labels[id] || id}
    </span>
  )
}
function originLabel(node: Node) {
  if (node.role === 'fallback' || node.origin === 'fallback') return '备用节点'
  if (node.origin === 'builtin') return '内置节点'
  if (node.origin === 'config') return '系统节点'
  if (node.origin === 'custom') return '自定义节点'
  return node.origin || '节点'
}
function shortURL(value: string) {
  try {
    const url = new URL(value)
    return url.host + (url.pathname !== '/' ? url.pathname : '')
  } catch {
    return value
  }
}

function NodeGroup({
  network,
  nodes,
  testPending,
  onTest,
  onToggle,
  onEdit,
  onDelete,
  defaultOpen,
}: {
  network: string
  nodes: Node[]
  testPending: boolean
  onTest: (id: number) => void
  onToggle: (node: Node) => void
  onEdit: (node: Node) => void
  onDelete: (node: Node) => void
  defaultOpen: boolean
}) {
  const [open, setOpen] = useState(defaultOpen)
  const online = nodes.filter((node) => node.status === 'ok' && node.enabled).length
  const status = nodes.every((node) => node.status === 'ok')
    ? '正常'
    : nodes.some((node) => node.status === 'ok')
      ? '部分可用'
      : '需检测'

  return (
    <div className="overflow-hidden rounded-xl border bg-card">
      <button
        type="button"
        className="flex w-full items-center justify-between gap-4 px-5 py-4 text-left transition-colors hover:bg-muted/40"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
      >
        <div className="flex min-w-0 items-center gap-3">
          <Network id={network} />
          <span className="muted text-sm">
            {nodes.length} 个节点 · {online} 个在线
          </span>
        </div>
        <div className="flex shrink-0 items-center gap-3">
          <Badge variant={online === nodes.length ? 'secondary' : 'outline'}>{status}</Badge>
          <ChevronDown className={cn('size-4 transition-transform', open && 'rotate-180')} />
        </div>
      </button>
      {open && (
        <div className="border-t">
          <Grid
            ids={nodes.map((node) => node.id)}
            heads={['节点地址', '类型', '检测状态', '最新高度', '延迟', '操作']}
            rows={nodes.map((node) => [
              <div className="flex min-w-48 items-center gap-2.5">
                <NetworkIcon id={node.network} />
                <div className="min-w-0">
                  <div className="break-all">{shortURL(node.url)}</div>
                  <div className="muted mt-1 text-xs">
                    {originLabel(node)} · {node.protocol}
                  </div>
                </div>
              </div>,
              <Badge variant="outline">{node.scannable ? '可扫块' : '仅高度'}</Badge>,
              <div className="flex items-center gap-1.5">
                {node.status === 'ok' ? (
                  <CheckCircle2 className="good size-4" />
                ) : node.status === 'untested' ? (
                  <Activity className="size-4" />
                ) : (
                  <XCircle className="bad size-4" />
                )}
                <span className={node.status === 'ok' ? 'good' : node.status === 'untested' ? '' : 'bad'}>
                  {statusLabels[node.status] || node.status}
                </span>
              </div>,
              node.height == null ? (
                '—'
              ) : (
                <div>
                  <strong>{node.height.toLocaleString()}</strong>
                  <div className="muted text-xs">{node.height_unit || 'block'}</div>
                </div>
              ),
              node.latency_ms == null ? '—' : node.latency_ms + ' ms',
              <div className="actions justify-end">
                <Button size="sm" variant="outline" disabled={testPending} onClick={() => onTest(node.id)}>
                  检测
                </Button>
                <Button size="sm" variant="ghost" onClick={() => onToggle(node)}>
                  {node.enabled ? '停用' : '启用'}
                </Button>
                <Button size="sm" variant="ghost" onClick={() => onEdit(node)}>
                  编辑
                </Button>
                <Button size="icon" variant="ghost" aria-label="删除节点" onClick={() => onDelete(node)}>
                  <Trash2 className="size-4" />
                </Button>
              </div>,
            ])}
          />
        </div>
      )}
    </div>
  )
}

export default function Nodes() {
  const [auto, setAuto] = useState(true)
  const [search, setSearch] = useState('')
  const [network, setNetwork] = useState('')
  const [state, setState] = useState('')
  const [modal, setModal] = useState<'add' | 'edit' | ''>('')
  const [editing, setEditing] = useState<Node | null>(null)
  const [form, setForm] = useState<Form>(initialForm)
  const [confirm, setConfirm] = useState<Node | null>(null)
  const query = useQuery({
    queryKey: ['chain-scanner-nodes'],
    queryFn: () => api<Data>('nodes/list'),
    refetchInterval: auto ? 1000 : false,
  })
  const data = query.data || { nodes: [], progress: [] }
  const refresh = () => query.refetch()
  const test = useMutation({
    mutationFn: (body: { id?: number; network?: string }) => api('nodes/test', body),
    onSuccess: () => {
      toast.success('检测已完成')
      refresh()
    },
  })
  const save = useMutation({
    mutationFn: (body: Record<string, unknown>) => api('nodes/' + ('id' in body ? 'patch' : 'add'), body),
    onSuccess: (_, body) => {
      toast.success('id' in body ? '节点已更新' : '节点已添加')
      setModal('')
      setEditing(null)
      refresh()
    },
  })
  const remove = useMutation({
    mutationFn: (id: number) => api('nodes/delete', { id }),
    onSuccess: () => {
      toast.success('节点已删除')
      setConfirm(null)
      refresh()
    },
  })
  const supportedNodes = useMemo(
    () => data.nodes.filter((node) => networkOrder.includes(node.network)),
    [data.nodes]
  )
  const visible = useMemo(
    () =>
      supportedNodes.filter((node) => {
        const text = (labels[node.network] || node.network) + ' ' + node.url + ' ' + node.protocol
        return (
          (!network || node.network === network) &&
          (!state || node.status === state) &&
          text.toLowerCase().includes(search.trim().toLowerCase())
        )
      }),
    [supportedNodes, network, search, state]
  )
  const networks = useMemo(
    () => networkOrder.filter((id) => supportedNodes.some((node) => node.network === id)),
    [supportedNodes]
  )
  const groups = useMemo(
    () =>
      networks
        .map((id) => ({ id, nodes: visible.filter((node) => node.network === id) }))
        .filter((group) => group.nodes.length),
    [networks, visible]
  )
  const progress = new Map(
    data.progress.filter((item) => networkOrder.includes(item.network)).map((item) => [item.network, item])
  )
  useEffect(() => {
    if (!modal) setForm(initialForm)
  }, [modal])
  function openAdd() {
    setEditing(null)
    setForm({ ...initialForm, network: networks[0] || 'ethereum' })
    setModal('add')
  }
  function openEdit(node: Node) {
    setEditing(node)
    setForm({
      ...initialForm,
      network: node.network,
      protocol: node.protocol,
      url: node.url.endsWith('…') ? '' : node.url,
      fallback: node.role === 'fallback' || node.origin === 'fallback',
    })
    setModal('edit')
  }
  function submit() {
    if ((modal === 'add' && !form.url.trim()) || !form.protocol.trim()) {
      toast.error('请填写节点地址和协议')
      return
    }
    if (modal === 'add') {
      save.mutate({
        network: form.network,
        protocol: form.protocol,
        url: form.url.trim(),
        api_key: form.api_key.trim(),
        history_url: form.history_url.trim(),
        history_api_key: form.history_api_key.trim(),
        fallback: form.fallback,
      })
      return
    }
    if (editing) {
      const newURL = form.url.trim()
      if ((!newURL || newURL === editing.url) && !form.api_key.trim()) {
        setModal('')
        return
      }
      save.mutate({
        id: editing.id,
        ...(newURL && newURL !== editing.url ? { url: newURL } : {}),
        ...(form.api_key ? { api_key: form.api_key.trim() } : {}),
        ...(form.history_url ? { history_url: form.history_url.trim() } : {}),
      })
    }
  }
  return (
    <div className="space-y-5">
      <Heading title="区块节点">
        <Button variant="outline" onClick={refresh} disabled={query.isFetching}>
          <RefreshCw className={cn(query.isFetching && 'animate-spin')} />
          刷新
        </Button>
        <Button onClick={openAdd}>
          <Plus />
          添加节点
        </Button>
      </Heading>
      {query.error || query.isPending ? (
        <Status error={query.error} retry={refresh} />
      ) : (
        <>
          <Panel
            title={
              <>
                <Activity className="size-5" />
                扫描状态
              </>
            }
            action={<Toggle title="每秒刷新" checked={auto} onChange={setAuto} />}
          >
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
              {[...new Set([...networkOrder, ...networks])].map((id) => {
                const item = progress.get(id)
                const nodes = data.nodes.filter((node) => node.network === id)
                if (!nodes.length && !item) return null
                return (
                  <div key={id} className="rounded-xl border p-4">
                    <div className="flex items-center justify-between">
                      <Network id={id} />
                      <Badge variant="secondary">
                        {progressLabels[item?.status || 'idle'] || item?.status || '待机'}
                      </Badge>
                    </div>
                    <div className="mt-3 grid grid-cols-2 gap-2 text-xs muted">
                      <span>扫描区块</span>
                      <strong className="text-right text-foreground">
                        {item?.cursor_height == null ? '—' : item.cursor_height.toLocaleString()}
                        {item?.target_height == null ? '' : ' / ' + item.target_height.toLocaleString()}
                      </strong>
                      <span>扫描延迟</span>
                      <strong className="text-right text-foreground">
                        {item?.lag_ms == null ? '—' : item.lag_ms + ' ms'}
                      </strong>
                    </div>
                  </div>
                )
              })}
            </div>
          </Panel>
          <Panel title="节点清单" flush>
            <div className="actions px-5">
              <Button disabled={test.isPending} onClick={() => test.mutate({})}>
                {test.isPending ? <LoaderCircle className="animate-spin" /> : <CheckCircle2 />}检测全部
              </Button>
              <Pick
                label="网络"
                value={network}
                all="全部网络"
                options={Object.fromEntries(networks.map((id) => [id, labels[id] || id]))}
                onChange={setNetwork}
                className="w-36"
                optionContent={(id, label) => (
                  <span className="inline-flex items-center gap-2">
                    <NetworkIcon id={id} />
                    {label}
                  </span>
                )}
              />
              <Pick
                label="状态"
                value={state}
                all="全部状态"
                options={statusLabels}
                onChange={setState}
                className="w-36"
              />
              <Input
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                aria-label="搜索节点"
                placeholder="搜索网络、域名或协议"
                className="min-w-44 sm:ml-auto sm:max-w-64"
              />
            </div>
            <div className="space-y-3 p-5">
              {groups.length ? (
                groups.map((group) => (
                  <NodeGroup
                    key={group.id}
                    network={group.id}
                    nodes={group.nodes}
                    testPending={test.isPending}
                    onTest={(id) => test.mutate({ id })}
                    onToggle={(node) => save.mutate({ id: node.id, enabled: !node.enabled })}
                    onEdit={openEdit}
                    onDelete={setConfirm}
                    defaultOpen={false}
                  />
                ))
              ) : (
                <Status empty>没有符合条件的节点</Status>
              )}
            </div>
          </Panel>
        </>
      )}
      {modal && (
        <Modal
          title={modal === 'add' ? '添加节点' : '编辑节点'}
          close={() => setModal('')}
          busy={save.isPending}
          footer={
            <Button disabled={save.isPending} onClick={submit}>
              保存
            </Button>
          }
        >
          {modal === 'add' && (
            <>
              <Pick
                label="区块网络"
                value={form.network}
                options={Object.fromEntries(networkOrder.map((id) => [id, labels[id]]))}
                onChange={(value) => setForm({ ...form, network: value })}
                optionContent={(id, label) => (
                  <span className="inline-flex items-center gap-2">
                    <NetworkIcon id={id} />
                    {label}
                  </span>
                )}
              />
              <Text
                title="协议"
                value={form.protocol}
                onChange={(event) => setForm({ ...form, protocol: event.target.value })}
                placeholder="http、ws、grpc、rest…"
              />
            </>
          )}
          <Text
            title="节点地址"
            value={form.url}
            onChange={(event) => setForm({ ...form, url: event.target.value })}
            placeholder={editing ? '留空保留现有节点地址' : 'https://…'}
          />
          <Text
            title="API Key"
            type="password"
            value={form.api_key}
            onChange={(event) => setForm({ ...form, api_key: event.target.value })}
            placeholder="可选"
          />
          {modal === 'add' && (
            <>
              <Text
                title="历史接口地址"
                value={form.history_url}
                onChange={(event) => setForm({ ...form, history_url: event.target.value })}
                placeholder="配对节点时填写"
              />
              <Text
                title="历史接口 API Key"
                type="password"
                value={form.history_api_key}
                onChange={(event) => setForm({ ...form, history_api_key: event.target.value })}
              />
              <Toggle
                title="登记为备用节点"
                hint="主节点不可用时用于切换。"
                checked={form.fallback}
                onChange={(value) => setForm({ ...form, fallback: value })}
              />
            </>
          )}
        </Modal>
      )}
      {confirm && (
        <Confirm
          title="删除节点"
          detail={'确定删除 ' + shortURL(confirm.url) + ' 吗？'}
          run={() => remove.mutate(confirm.id)}
          close={() => setConfirm(null)}
          busy={remove.isPending}
        />
      )}
    </div>
  )
}
