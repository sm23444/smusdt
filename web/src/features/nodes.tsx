import { useEffect, useMemo, useRef, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Activity, CheckCircle2, ChevronDown, LoaderCircle, Plus, Trash2, XCircle } from 'lucide-react'
import { toast } from 'sonner'
import { api, client, type Dict } from '@/lib/api'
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
  SecretText,
  Status,
  Text,
  cn,
} from './common'
import { AddNode, type Protocols } from './node-form'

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
const statusLabels: Dict = { ok: '可用', unavailable: '不可用', timeout: '超时', untested: '未检测' }
const progressLabels: Dict = {
  idle: '待机',
  warming: '预热中',
  ok: '扫描中',
  draining: '收尾中',
  warning: '落后',
  stale: '数据过期',
}
const groupColumns =
  'items-center gap-x-2 px-4 sm:px-6 lg:grid-cols-[minmax(8rem,1fr)_minmax(4.75rem,0.8fr)_minmax(4.5rem,0.75fr)_minmax(12rem,1.8fr)_minmax(6rem,1.25fr)_4rem_1rem] lg:gap-x-1 lg:px-4 xl:gap-x-3 xl:px-6'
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
type DetectionCounts = { ok: number; unavailable: number; timeout: number }
type NodeTest = DetectionCounts & {
  id: number
  network?: string
  running: boolean
  total: number
  completed: number
  network_completed_at_ms?: Record<string, number>
  failed: number
}
type Data = { nodes: Node[]; progress: Progress[]; test: NodeTest; protocols: Protocols }
const nodesKey = ['chain-scanner-nodes']

function useScanProgress(enabled: boolean) {
  const [interrupted, setInterrupted] = useState(false)
  useEffect(() => {
    if (!enabled) return
    let controller: AbortController | undefined
    let retry: number | undefined

    async function watch(signal: AbortSignal) {
      let wait = ''
      while (!signal.aborted) {
        try {
          const progress = await api<Progress[]>('nodes/progress' + wait, undefined, signal)
          if (signal.aborted) return
          client.setQueryData<Data>(nodesKey, (current) => current && { ...current, progress })
          setInterrupted(false)
          wait = progress.every((item) => item.status === 'idle') ? '?wait=idle' : '?wait=next'
        } catch {
          if (signal.aborted) return
          setInterrupted(true)
          retry = window.setTimeout(() => watch(signal), 5000)
          return
        }
      }
    }

    function stop() {
      controller?.abort()
      window.clearTimeout(retry)
    }
    function syncVisibility() {
      stop()
      if (document.hidden) return
      controller = new AbortController()
      void watch(controller.signal)
    }
    syncVisibility()
    document.addEventListener('visibilitychange', syncVisibility)
    return () => {
      document.removeEventListener('visibilitychange', syncVisibility)
      stop()
    }
  }, [enabled])
  return enabled && interrupted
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
  if (node.role === 'fallback') return '兜底节点'
  if (node.origin === 'custom' || node.origin === 'fallback') return '普通节点'
  if (node.origin === 'builtin') return '内置节点'
  if (node.origin === 'config') return '系统节点'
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

function DetectionResults({ counts }: { counts: DetectionCounts }) {
  return (
    <span className="inline-grid w-64 max-w-full grid-cols-[1fr_1.25fr_1fr] gap-x-1 text-center whitespace-nowrap tabular-nums">
      <span className={counts.ok ? 'good' : 'text-muted-foreground'}>可用 {counts.ok}</span>
      <span className={counts.unavailable ? 'bad' : 'text-muted-foreground'}>不可用 {counts.unavailable}</span>
      <span className={counts.timeout ? 'text-amber-700 dark:text-amber-400' : 'text-muted-foreground'}>
        超时 {counts.timeout}
      </span>
    </span>
  )
}

const detectionTime = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hourCycle: 'h23',
})

function TestProgressBar({ test }: { test: NodeTest }) {
  return (
    <div
      role="progressbar"
      aria-label={test.network ? `${labels[test.network]} 节点检测进度` : '全部节点检测进度'}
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
  )
}

function AllTestProgress({ test }: { test: NodeTest }) {
  return (
    <div className="mx-4 space-y-2 text-sm tabular-nums sm:mx-6">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
        <span className="font-medium">
          正在检测全部节点 {test.completed} / {test.total}
        </span>
        <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs sm:text-sm">
          <DetectionResults counts={test} />
          {test.failed > 0 && <span className="bad">检测失败 {test.failed}</span>}
        </div>
      </div>
      <TestProgressBar test={test} />
    </div>
  )
}

function NodeGroup({
  network,
  nodes,
  progress,
  open,
  onExpand,
  testPending,
  testingNetwork,
  networkTest,
  completedAtMS,
  onTestNetwork,
  onTest,
  onToggle,
  onEdit,
  onDelete,
}: {
  network: string
  nodes: Node[]
  progress?: Progress
  open: boolean
  onExpand: () => void
  testPending: boolean
  testingNetwork: boolean
  networkTest?: NodeTest
  completedAtMS?: number
  onTestNetwork: () => void
  onTest: (id: number) => void
  onToggle: (node: Node) => void
  onEdit: (node: Node) => void
  onDelete: (node: Node) => void
}) {
  const enabled = nodes.filter((node) => node.enabled)
  const counts = { ok: 0, unavailable: 0, timeout: 0 }
  for (const { status } of enabled) {
    if (status === 'ok' || status === 'unavailable' || status === 'timeout') counts[status]++
  }
  const untested = enabled.length - counts.ok - counts.unavailable - counts.timeout
  const status = progress?.status ?? 'unknown'
  const cursor = progress?.cursor_height
  const target = progress?.target_height
  const lag = progress?.lag_ms
  const completedAt = completedAtMS ? new Date(completedAtMS) : null

  return (
    <div className="min-w-0">
      <div
        className={cn(
          groupColumns,
          'relative grid grid-cols-[minmax(0,1fr)_4.5rem_1rem] gap-y-1 py-2.5 text-sm transition-colors hover:bg-muted/40',
          open && 'bg-muted/30'
        )}
      >
        <button
          type="button"
          className="absolute inset-0 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
          onClick={onExpand}
          aria-label={`${labels[network]} 节点明细`}
          aria-expanded={open}
        />
        <Network id={network} />
        <span className="text-muted-foreground max-lg:col-start-1 max-lg:row-start-2 max-lg:pl-8 max-lg:text-xs lg:text-center">
          {nodes.length} 个节点{enabled.length !== nodes.length && ` · ${enabled.length} 个启用`}
        </span>
        <Badge
          variant="secondary"
          className={cn(
            'h-6 min-w-18 justify-self-center max-lg:col-start-2 max-lg:row-start-2',
            status === 'ok' && 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-400',
            (status === 'warming' || status === 'draining') && 'bg-blue-500/10 text-blue-700 dark:text-blue-400',
            status === 'warning' && 'bg-amber-500/10 text-amber-700 dark:text-amber-400',
            status === 'stale' && 'bg-rose-500/10 text-rose-700 dark:text-rose-400'
          )}
        >
          {progressLabels[status] || '未知'}
        </Badge>
        <span className="min-w-0 text-center text-xs max-lg:col-span-3 max-lg:row-start-3 max-lg:mt-1 xl:text-sm">
          {networkTest ? (
            <>
              <DetectionResults counts={networkTest} />
              {networkTest.failed > 0 && <span className="bad block">检测失败 {networkTest.failed}</span>}
            </>
          ) : !enabled.length ? (
            <span className="text-muted-foreground">{nodes.length ? '全部停用' : '暂无节点'}</span>
          ) : (
            <>
              {untested < enabled.length && <DetectionResults counts={counts} />}
              {untested > 0 && <span className="block text-muted-foreground">未检测 {untested}</span>}
            </>
          )}
        </span>
        <div className="text-center text-xs text-muted-foreground tabular-nums max-lg:col-span-3 max-lg:row-start-4">
          {networkTest ? (
            <div className="mx-auto flex max-w-44 flex-col gap-1 font-medium text-foreground">
              <span>
                已检测 {networkTest.completed} / {networkTest.total}
              </span>
              <TestProgressBar test={networkTest} />
            </div>
          ) : (
            <>
              <span className="lg:hidden">上次检测 </span>
              {completedAt ? (
                <time dateTime={completedAt.toISOString()} title="上次检测时间（本地时间）">
                  {detectionTime.format(completedAt).replace(/\//g, '-')}
                </time>
              ) : (
                '—'
              )}
            </>
          )}
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="relative w-16 justify-self-center gap-1 px-1 text-xs disabled:pointer-events-auto disabled:cursor-not-allowed max-lg:col-start-2 max-lg:row-start-1"
          aria-label={`检测 ${labels[network]} 节点`}
          title={`检测 ${labels[network]} 的所有已启用节点`}
          disabled={testPending || !enabled.length}
          onClick={onTestNetwork}
        >
          {testingNetwork && <LoaderCircle className="size-3 animate-spin" />}
          {testingNetwork ? '检测中' : '检测'}
        </Button>
        <ChevronDown
          className={cn(
            'pointer-events-none size-4 text-muted-foreground transition-transform max-lg:col-start-3 max-lg:row-start-1',
            open && 'rotate-180'
          )}
        />
        {(cursor != null || target != null) && (
          <div className="col-span-full flex flex-wrap gap-x-3 gap-y-1 text-xs whitespace-nowrap text-muted-foreground tabular-nums max-lg:justify-center sm:gap-x-5 lg:pl-8">
            <span>已扫高度 {cursor?.toLocaleString() ?? '—'}</span>
            <span>目标高度 {target?.toLocaleString() ?? '—'}</span>
            {lag != null && lag > 0 && <span>扫描延迟 {formatLag(lag)}</span>}
          </div>
        )}
      </div>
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
  const [expanded, setExpanded] = useState<string[]>([])
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<Node | null>(null)
  const [form, setForm] = useState({ url: '', api_key: '' })
  const [confirm, setConfirm] = useState<Node | null>(null)
  const query = useQuery({
    queryKey: nodesKey,
    queryFn: ({ signal }) => api<Data>('nodes/list', undefined, signal),
    refetchInterval: ({ state }) => (state.status === 'success' && state.data?.test?.running ? 1000 : false),
  })
  const data = query.data || { nodes: [], progress: [] }
  const refresh = () => query.refetch()
  const batch = query.data?.test
  const progressInterrupted = useScanProgress(query.isSuccess && !query.isFetching && !batch?.running)
  const watching = useRef(0)
  useEffect(() => {
    if (!batch?.id) return
    if (batch.running) {
      watching.current = batch.id
    } else if (watching.current === batch.id) {
      watching.current = 0
      const scope = batch.network ? `${labels[batch.network] || batch.network} ` : ''
      if (batch.ok === batch.total) {
        toast.success(`${scope}检测完成，${batch.total} 个节点全部可用`)
      } else {
        toast.warning(`${scope}检测完成，${batch.ok} 个可用，${batch.total - batch.ok} 个异常`)
      }
    }
  }, [batch])
  const testBatch = useMutation({
    mutationFn: (id: string) => api<NodeTest>('nodes/test', id ? { network: id } : {}),
    onSuccess: async (started, id) => {
      if ((started.network || '') !== id) toast.info('已有其他检测任务正在运行，请稍后再试')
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
  const activeNetwork = batch?.running ? batch.network || '' : testBatch.isPending ? testBatch.variables : null
  const testPending = activeNetwork !== null || test.isPending
  const save = useMutation({
    mutationFn: (body: Record<string, unknown>) => api('nodes/patch', body),
    onSuccess: () => {
      toast.success('节点已更新')
      closeEdit()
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
  const protocols = query.data?.protocols
  const available = networkOrder.filter((id) => protocols?.[id]?.length)
  function openEdit(node: Node) {
    setEditing(node)
    setForm({ url: node.url.endsWith('…') ? '' : node.url, api_key: '' })
  }
  function closeEdit() {
    setEditing(null)
    setForm({ url: '', api_key: '' })
  }
  function submitEdit() {
    if (!editing) return
    const url = form.url.trim()
    const key = form.api_key.trim()
    if ((!url || url === editing.url) && !key) return closeEdit()
    save.mutate({
      id: editing.id,
      ...(url && url !== editing.url ? { url } : {}),
      ...(key ? { api_key: key } : {}),
    })
  }
  return (
    <div className="space-y-5">
      <Heading title="区块节点">
        <Button onClick={() => setAdding(true)} disabled={!available.length}>
          <Plus />
          添加节点
        </Button>
      </Heading>
      {query.error || query.isPending ? (
        <Status error={query.error} retry={refresh} />
      ) : (
        <Panel title="节点清单" flush className="pb-0">
          <div className="grid grid-cols-2 gap-2 px-4 sm:px-6 lg:grid-cols-[auto_9rem_9rem_1fr]">
            <Button disabled={testPending} onClick={() => testBatch.mutate('')}>
              {activeNetwork === '' ? <LoaderCircle className="animate-spin" /> : <CheckCircle2 />}
              {activeNetwork === '' ? '检测中' : '检测全部'}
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
          {batch?.running && !batch.network && <AllTestProgress test={batch} />}
          {progressInterrupted && (
            <p role="status" className="px-4 text-xs text-amber-700 sm:px-6 dark:text-amber-400">
              扫描状态同步中断，暂时显示上次数据，正在重试。
            </p>
          )}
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
              <span>节点检测结果</span>
              <span>上次检测</span>
              <span>操作</span>
            </div>
            {groups.length ? (
              groups.map((group) => (
                <NodeGroup
                  key={group.id}
                  network={group.id}
                  nodes={group.nodes}
                  progress={progress.get(group.id)}
                  open={expanded.includes(group.id)}
                  onExpand={() =>
                    setExpanded((ids) =>
                      ids.includes(group.id) ? ids.filter((id) => id !== group.id) : [group.id, ...ids]
                    )
                  }
                  testPending={testPending}
                  testingNetwork={activeNetwork === group.id}
                  networkTest={batch?.running && batch.network === group.id ? batch : undefined}
                  completedAtMS={batch?.network_completed_at_ms?.[group.id]}
                  onTestNetwork={() => testBatch.mutate(group.id)}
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
      {adding && protocols && (
        <AddNode
          networks={Object.fromEntries(available.map((id) => [id, labels[id]]))}
          protocols={protocols}
          close={() => setAdding(false)}
          refresh={refresh}
        />
      )}
      {editing && (
        <Modal
          title="编辑节点"
          close={closeEdit}
          busy={save.isPending}
          footer={
            <Button disabled={save.isPending} onClick={submitEdit}>
              保存
            </Button>
          }
        >
          <Text
            title="节点地址"
            value={form.url}
            onChange={(event) => setForm({ ...form, url: event.target.value })}
            placeholder="留空保留现有节点地址"
          />
          <SecretText
            title="API Key"
            autoComplete="new-password"
            value={form.api_key}
            onChange={(event) => setForm({ ...form, api_key: event.target.value })}
            placeholder="变更地址时，请重新填写所需的密钥"
          />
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
