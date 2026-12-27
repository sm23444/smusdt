import { useEffect, useMemo, useRef, useState } from 'react'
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
const progressLabels: Dict = {
  idle: '待机',
  warming: '预热中',
  ok: '扫描中',
  warning: '落后',
  stale: '数据过期',
}
const groupColumns =
  'items-center gap-x-2 px-4 sm:px-6 lg:grid-cols-[minmax(9rem,1fr)_minmax(9rem,0.9fr)_0.8fr_minmax(15rem,1.6fr)_1rem] xl:gap-x-3'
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
type NodeTest = {
  id: number
  running: boolean
  total: number
  completed: number
  ok: number
  timeout: number
  unavailable: number
  failed: number
}
type Data = { nodes: Node[]; progress: Progress[]; test: NodeTest }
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

function formatLag(ms: number) {
  if (ms < 1000) return `${ms} ms`
  const seconds = Math.floor(ms / 1000)
  return seconds < 60 ? `${seconds} 秒` : `${Math.floor(seconds / 60)} 分 ${seconds % 60} 秒`
}

function TestProgress({ test }: { test: NodeTest }) {
  return (
    <div className="mx-4 space-y-2 text-sm tabular-nums sm:mx-6">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
        <span className="font-medium">
          {test.running ? '正在检测' : '上次检测'} {test.completed} / {test.total}
        </span>
        <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs sm:text-sm">
          <span className="good">正常 {test.ok}</span>
          <span className={test.timeout ? 'text-amber-700 dark:text-amber-400' : 'text-muted-foreground'}>
            超时 {test.timeout}
          </span>
          <span className={test.unavailable ? 'bad' : 'text-muted-foreground'}>不可用 {test.unavailable}</span>
          {test.failed > 0 && <span className="bad">检测失败 {test.failed}</span>}
        </div>
      </div>
      {test.running && (
        <div
          role="progressbar"
          aria-label="节点检测进度"
          aria-valuenow={test.completed}
          aria-valuemin={0}
          aria-valuemax={test.total}
          className="h-1.5 overflow-hidden rounded-full bg-muted"
        >
          <div
            className="h-full rounded-full bg-primary transition-[width] duration-300"
            style={{ width: `${(test.completed / test.total) * 100}%` }}
          />
        </div>
      )}
    </div>
  )
}

function NodeGroup({
  network,
  nodes,
  progress,
  testPending,
  onTest,
  onToggle,
  onEdit,
  onDelete,
}: {
  network: string
  nodes: Node[]
  progress?: Progress
  testPending: boolean
  onTest: (id: number) => void
  onToggle: (node: Node) => void
  onEdit: (node: Node) => void
  onDelete: (node: Node) => void
}) {
  const [open, setOpen] = useState(false)
  const enabled = nodes.filter((node) => node.enabled).length
  const status = progress?.status ?? 'unknown'
  const cursor = progress?.cursor_height
  const target = progress?.target_height
  const lag = progress?.lag_ms

  return (
    <div className="min-w-0">
      <button
        type="button"
        className={cn(
          groupColumns,
          'grid w-full grid-cols-[minmax(0,1fr)_auto_1rem] gap-y-1 py-3.5 text-left text-sm transition-colors hover:bg-muted/40 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring',
          open && 'bg-muted/30'
        )}
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
      >
        <Network id={network} />
        <span className="text-muted-foreground max-lg:col-start-1 max-lg:row-start-2 max-lg:pl-8 max-lg:text-xs lg:text-center">
          {nodes.length} 个节点{enabled !== nodes.length && ` · ${enabled} 个启用`}
        </span>
        <Badge
          variant="secondary"
          className={cn(
            'h-6 min-w-18 justify-self-center max-lg:col-start-2 max-lg:row-span-2 max-lg:row-start-1',
            status === 'ok' && 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400',
            status === 'warming' && 'bg-blue-500/10 text-blue-700 dark:text-blue-400',
            status === 'warning' && 'bg-amber-500/10 text-amber-700 dark:text-amber-400',
            status === 'stale' && 'bg-rose-500/10 text-rose-700 dark:text-rose-400'
          )}
        >
          {progressLabels[status] || '未知'}
        </Badge>
        <span
          className={cn(
            'text-xs max-lg:col-span-3 lg:text-center xl:text-sm',
            cursor == null && target == null && 'max-lg:hidden'
          )}
        >
          {cursor == null && target == null ? (
            <span className="text-muted-foreground">—</span>
          ) : (
            <>
              <span className="text-muted-foreground lg:sr-only">扫描进度 </span>
              {cursor?.toLocaleString() ?? '—'}
              <span className="text-muted-foreground"> / {target?.toLocaleString() ?? '—'}</span>
              {lag != null && lag > 0 && (
                <span className="block text-xs text-muted-foreground">扫描延迟 {formatLag(lag)}</span>
              )}
            </>
          )}
        </span>
        <ChevronDown
          className={cn(
            'size-4 text-muted-foreground transition-transform max-lg:col-start-3 max-lg:row-span-2 max-lg:row-start-1',
            open && 'rotate-180'
          )}
        />
      </button>
      {open && !nodes.length && <Status empty>该网络暂无节点，请添加可扫块节点</Status>}
      {open && nodes.length > 0 && (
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
                <Button
                  size="sm"
                  variant="outline"
                  disabled={testPending || !node.enabled}
                  onClick={() => onTest(node.id)}
                >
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
  const [search, setSearch] = useState('')
  const [network, setNetwork] = useState('')
  const [detectionStatus, setDetectionStatus] = useState('')
  const [modal, setModal] = useState<'add' | 'edit' | ''>('')
  const [editing, setEditing] = useState<Node | null>(null)
  const [form, setForm] = useState<Form>(initialForm)
  const [confirm, setConfirm] = useState<Node | null>(null)
  const query = useQuery({
    queryKey: ['chain-scanner-nodes'],
    queryFn: ({ signal }) => api<Data>('nodes/list', undefined, signal),
    refetchInterval: ({ state }) =>
      state.status === 'success' &&
      (state.data?.test?.running || state.data?.progress.some((item) => item.status !== 'idle'))
        ? 1000
        : 10_000,
  })
  const data = query.data || { nodes: [], progress: [] }
  const refresh = () => query.refetch()
  const batch = query.data?.test
  const watching = useRef(0)
  useEffect(() => {
    if (!batch?.id) return
    if (batch.running) {
      watching.current = batch.id
    } else if (watching.current === batch.id) {
      watching.current = 0
      if (batch.ok === batch.total) {
        toast.success(`检测完成，${batch.total} 个节点全部正常`)
      } else {
        toast.warning(`检测完成，${batch.ok} 个正常，${batch.total - batch.ok} 个异常`)
      }
    }
  }, [batch])
  const testAll = useMutation({
    mutationFn: () => api<NodeTest>('nodes/test', {}),
    onSuccess: async (started) => {
      watching.current = started.id
      await refresh()
    },
  })
  const test = useMutation({
    mutationFn: (id: number) => api<Node>('nodes/test', { id }),
    onSuccess: (node) => {
      if (node.status === 'ok') toast.success('节点检测正常')
      else toast.warning(`节点检测结果为${statusLabels[node.status] || '未知'}`)
      refresh()
    },
  })
  const testing = testAll.isPending || !!batch?.running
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
          (!detectionStatus || node.status === detectionStatus) &&
          text.toLowerCase().includes(search.trim().toLowerCase())
        )
      }),
    [supportedNodes, search, detectionStatus]
  )
  const progress = new Map(data.progress.map((item) => [item.network, item]))
  const networks = networkOrder.filter(
    (id) =>
      supportedNodes.some((node) => node.network === id) ||
      (progress.has(id) && progress.get(id)?.status !== 'idle')
  )
  const groups = networks
    .filter((id) => !network || network === id)
    .map((id) => ({ id, nodes: visible.filter((node) => node.network === id) }))
    .filter((group) => group.nodes.length || (!detectionStatus && !search.trim()))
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
        <Panel title="节点清单" flush className="pb-0">
          <div className="grid grid-cols-2 gap-2 px-4 sm:px-6 lg:grid-cols-[auto_9rem_9rem_1fr]">
            <Button disabled={testing || test.isPending} onClick={() => testAll.mutate()}>
              {testing ? <LoaderCircle className="animate-spin" /> : <CheckCircle2 />}
              {testing ? '检测中' : '检测全部'}
            </Button>
            <Pick
              label="网络"
              value={network}
              all="全部网络"
              options={Object.fromEntries(networks.map((id) => [id, labels[id] || id]))}
              onChange={setNetwork}
              className="max-sm:gap-1 max-sm:px-2"
              optionContent={(id, label) => (
                <span className="inline-flex items-center gap-2">
                  <NetworkIcon id={id} />
                  {label}
                </span>
              )}
            />
            <Pick
              label="检测状态"
              value={detectionStatus}
              all="全部检测状态"
              options={statusLabels}
              onChange={setDetectionStatus}
              className="max-sm:gap-1 max-sm:px-2"
            />
            <Input
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              aria-label="搜索节点"
              placeholder="搜索节点"
              className="max-lg:col-start-2 max-lg:row-start-1 lg:ml-auto lg:max-w-64"
            />
          </div>
          {batch && batch.total > 0 && <TestProgress test={batch} />}
          <div className="divide-y overflow-hidden rounded-b-xl border-t">
            <div
              className={cn(
                groupColumns,
                'hidden bg-muted/50 py-3 text-center text-xs text-muted-foreground lg:grid'
              )}
            >
              <span className="text-left">网络</span>
              <span>节点数量</span>
              <span>扫描状态</span>
              <span>扫描进度（已扫 / 目标）</span>
            </div>
            {groups.length ? (
              groups.map((group) => (
                <NodeGroup
                  key={group.id}
                  network={group.id}
                  nodes={group.nodes}
                  progress={progress.get(group.id)}
                  testPending={testing || test.isPending}
                  onTest={(id) => test.mutate(id)}
                  onToggle={(node) => save.mutate({ id: node.id, enabled: !node.enabled })}
                  onEdit={openEdit}
                  onDelete={setConfirm}
                />
              ))
            ) : (
              <Status empty>没有符合条件的节点</Status>
            )}
          </div>
        </Panel>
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
