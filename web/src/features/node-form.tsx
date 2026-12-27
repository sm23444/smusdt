import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Activity, CheckCircle2, LoaderCircle, XCircle } from 'lucide-react'
import { toast } from 'sonner'
import { api, type Dict } from '@/lib/api'
import { Button, Field, Modal, NetworkIcon, Pick, SecretText, Text } from './common'

type Protocol = { name: string; needs_history: boolean }
export type Protocols = Record<string, Protocol[]>
type Connection = { height: number; latency_ms: number }

const protocolLabels: Dict = {
  http: 'HTTP / HTTPS',
  ws: 'WebSocket / WSS',
  grpc: 'gRPC',
  'solidity-grpc': 'Solidity gRPC',
  'solidity-http': 'Solidity HTTP',
  jsonrpc: 'JSON-RPC',
  graphql: 'GraphQL',
  sse: 'SSE',
  ipc: 'IPC',
  rest: 'REST',
  lite: 'LiteServer',
  'toncenter-v3': 'TON Center v3',
}
const historyLabels: Dict = {
  tron: 'Tron HTTP',
  ethereum: 'Ethereum 执行层 JSON-RPC',
  solana: 'Solana JSON-RPC',
  aptos: 'Aptos REST',
}
const heightLabels: Dict = { aptos: '账本版本', solana: '槽位', ton: '主链高度' }
const schemes: Dict = { ws: 'ws', wss: 'ws', grpc: 'grpc', grpcs: 'grpc', ipc: 'ipc', adnl: 'lite' }

function defaultProtocol(options: Protocol[]) {
  return options.find((p) => p.name === 'http' || p.name === 'rest')?.name ?? options[0].name
}

function detectProtocol(options: Protocol[], url: string, current: string, manual: boolean) {
  if (!options.length) return ''
  const scheme = url
    .trim()
    .match(/^([a-z]+):\/\//i)?.[1]
    .toLowerCase()
  if (!scheme) return current
  const detected = schemes[scheme]
  if (detected === 'grpc' && current === 'solidity-grpc') return current
  if (detected && options.some((p) => p.name === detected)) return detected
  if (scheme === 'https' || scheme === 'http') {
    if (manual && current !== 'ws' && current !== 'ipc') return current
    return defaultProtocol(options)
  }
  return current
}

const emptyFields = { url: '', api_key: '', history_url: '', history_api_key: '' }

export function AddNode({
  networks,
  protocols,
  close,
  refresh,
}: {
  networks: Dict
  protocols: Protocols
  close: () => void
  refresh: () => void
}) {
  const [network, setNetwork] = useState('')
  const [protocol, setProtocol] = useState('')
  const [manual, setManual] = useState(false)
  const [fallback, setFallback] = useState(false)
  const [fields, setFields] = useState(emptyFields)
  const options = protocols[network] ?? []
  const history = options.find((p) => p.name === protocol)?.needs_history
  const acceptsKey = protocol !== 'lite' && protocol !== 'ipc'
  const heightLabel = protocol === 'sse' ? '信标槽位' : heightLabels[network] || '区块高度'
  const [error, setError] = useState('')
  const submit = useMutation({
    mutationFn: async (test: boolean) => {
      const body = {
        network,
        protocol,
        fallback,
        url: fields.url.trim(),
        ...(acceptsKey && { api_key: fields.api_key.trim() }),
        ...(history && {
          history_url: fields.history_url.trim(),
          history_api_key: fields.history_api_key.trim(),
        }),
      }
      if (test) return api<Connection>('nodes/probe', body)
      await api('nodes/add', body)
    },
    onSuccess: (_, test) => {
      if (test) return
      toast.success('节点已添加')
      close()
      refresh()
    },
    onError: (e) => setError(e instanceof TypeError ? '请求失败，请检查网络后重试' : e.message),
  })
  const busy = submit.isPending
  const canSubmit = !busy && !!network && !!protocol
  function resetResult() {
    setError('')
    submit.reset()
  }
  function update(change: Partial<typeof fields>, next = protocol) {
    resetResult()
    if (next !== protocol) {
      setProtocol(next)
      setFields({ ...emptyFields, url: fields.url, ...change })
    } else {
      setFields({ ...fields, ...change })
    }
  }
  function send(test: boolean) {
    resetResult()
    if (!fields.url.trim()) return setError('请填写供应商提供的完整节点地址')
    if (history && !fields.history_url.trim()) return setError('请填写配对的历史接口地址')
    submit.mutate(test)
  }

  return (
    <Modal
      title="添加节点"
      close={close}
      busy={busy}
      footer={
        <>
          <Button
            variant="outline"
            className="sm:order-first sm:mr-auto"
            disabled={!canSubmit}
            onClick={() => send(true)}
          >
            {busy && submit.variables ? <LoaderCircle className="animate-spin" /> : <Activity />}
            {busy && submit.variables ? '测试中' : '测试连接'}
          </Button>
          <Button disabled={!canSubmit} onClick={() => send(false)}>
            保存节点
          </Button>
        </>
      }
    >
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <Field title="区块网络">
          <Pick
            label="区块网络"
            placeholder="请选择区块网络"
            value={network}
            options={networks}
            disabled={busy}
            onChange={(id) => {
              resetResult()
              const next = network ? emptyFields : fields
              setNetwork(id)
              setProtocol(detectProtocol(protocols[id], next.url, defaultProtocol(protocols[id]), false))
              setManual(false)
              setFields(next)
            }}
            optionContent={(id, label) => (
              <span className="inline-flex items-center gap-2">
                <NetworkIcon id={id} />
                {label}
              </span>
            )}
          />
        </Field>
        <Field title="节点协议">
          <Pick
            label="节点协议"
            placeholder="请先选择区块网络"
            value={protocol}
            options={Object.fromEntries(options.map(({ name }) => [name, protocolLabels[name] || name]))}
            disabled={busy || !network}
            onChange={(value) => {
              setManual(true)
              update({}, value)
            }}
          />
        </Field>
      </div>
      <div className="space-y-2">
        <div role="group" aria-label="节点用途" className="grid grid-cols-2 gap-1 rounded-lg bg-muted p-1">
          {['普通节点', '兜底节点'].map((title, index) => (
            <Button
              key={title}
              variant="ghost"
              aria-pressed={fallback === (index === 1)}
              disabled={busy}
              className="h-8 text-muted-foreground aria-pressed:bg-background aria-pressed:text-foreground aria-pressed:shadow-sm"
              onClick={() => {
                resetResult()
                setFallback(index === 1)
              }}
            >
              {title}
            </Button>
          ))}
        </div>
        <p className="text-xs leading-5 text-muted-foreground">
          {protocol === 'toncenter-v3'
            ? 'TON Center v3 仅用于查询和检测高度，不能用于扫块。'
            : fallback
              ? '普通节点无法读取所需区块时按需使用，适合有额度限制的接口。'
              : '参与日常扫块。每条收款网络请保留至少一个可扫块的普通节点。'}
        </p>
      </div>
      <Text
        title="节点地址"
        value={fields.url}
        disabled={busy}
        autoComplete="off"
        spellCheck={false}
        placeholder="粘贴供应商提供的完整节点地址"
        onChange={(event) => {
          const url = event.target.value
          const next = detectProtocol(options, url, protocol, manual)
          if (next !== protocol) setManual(false)
          update({ url }, next)
        }}
      />
      {acceptsKey && (
        <SecretText
          key={network}
          title="API Key"
          autoComplete="new-password"
          placeholder="可选，地址中已包含密钥时留空"
          disabled={busy}
          value={fields.api_key}
          onChange={(event) => update({ api_key: event.target.value })}
        />
      )}
      {history && (
        <div className="space-y-4 border-t pt-4">
          <Text
            title="历史接口地址（必填）"
            placeholder="https://…"
            hint={'请填写同一主网的 ' + historyLabels[network] + ' 接口，使用 HTTP 或 HTTPS。'}
            autoComplete="off"
            spellCheck={false}
            disabled={busy}
            value={fields.history_url}
            onChange={(event) => update({ history_url: event.target.value })}
          />
          <SecretText
            title="历史接口 API Key"
            autoComplete="new-password"
            placeholder="可选，历史接口地址中已包含密钥时留空"
            disabled={busy}
            value={fields.history_api_key}
            onChange={(event) => update({ history_api_key: event.target.value })}
          />
        </div>
      )}
      {error && (
        <div role="alert" className="bad flex gap-2 rounded-lg bg-destructive/10 p-3 text-sm">
          <XCircle className="mt-0.5 size-4 shrink-0" />
          {error}
        </div>
      )}
      {submit.data && (
        <div
          role="status"
          className="good flex flex-wrap items-center gap-2 rounded-lg bg-emerald-500/10 p-3 text-sm tabular-nums"
        >
          <CheckCircle2 className="size-4" />
          <strong>{networks[network]} 连接成功</strong>
          <span>
            {heightLabel} {submit.data.height.toLocaleString()}
          </span>
          <span>耗时 {submit.data.latency_ms} ms</span>
        </div>
      )}
    </Modal>
  )
}
