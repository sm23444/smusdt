import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { Radio, Save } from 'lucide-react'
import binanceLogo from '@/assets/exchanges/binance.png'
import okxLogo from '@/assets/exchanges/okx.png'
import { api } from '@/lib/api'
import { Status, Heading, Panel, Text, Button, Toggle, Badge, Pair, Switch } from './common'
const providers = ['binance', 'okx'] as const
type Provider = (typeof providers)[number]
const names = { binance: '币安 Binance', okx: '欧易 OKX' }
const logos = { binance: binanceLogo, okx: okxLogo }
const sources = { database: '后台配置', environment: '环境变量', none: '未配置' }
function ExchangeTitle({ provider }: { provider: Provider }) {
  return <span className="inline-flex items-center gap-3">
    <span className={'inline-flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-[10px]' + (provider === 'okx' ? ' bg-black' : '')}>
      <img className="size-full rounded-[10px] object-contain" src={logos[provider]} alt="" />
    </span>
    {names[provider]}
  </span>
}
type ExchangeMethod = { id: number; crypto: string; status: number }
function ExchangeMethods({ methods, disabled }: { methods: ExchangeMethod[]; disabled: boolean }) {
  const [rows, setRows] = useState(methods)
  const update = useMutation({
    mutationFn: (change: { id: number; status: number }) => api('wallet/mod', change),
    onSuccess: (_, change) => {
      setRows(rows.map(row => row.id === change.id ? { ...row, ...change } : row))
      toast.success('收款方式已更新')
    },
  })
  return (
    <div className="divide-y rounded-lg border px-3 text-sm">
      <div className="grid grid-cols-[1fr_5rem] py-2 text-xs text-muted-foreground">
        <span>币种 · 立即生效</span>
        <span className="text-center">收款状态</span>
      </div>
      {rows.map(row => (
        <div className="grid grid-cols-[1fr_5rem] items-center py-2" key={row.id}>
          <Pair coin={row.crypto} />
          <Switch className="justify-self-center" aria-label={row.crypto + ' 收款状态'}
            checked={!!row.status} disabled={disabled || update.isPending}
            onCheckedChange={v => update.mutate({ id: row.id, status: +v })} />
        </div>
      ))}
    </div>
  )
}
type Config = { poll_interval: string; timeout: string } & Record<
  Provider,
  {
    enabled: boolean
    api_url: string
    uid: string
    methods: ExchangeMethod[]
    api_key_configured: boolean
    secret_key_configured: boolean
    passphrase_configured: boolean
    source: keyof typeof sources
  }
>
function Form({ data, refresh }: { data: Config; refresh: () => void }) {
  const [enabled, toggle] = useState({ binance: !!data.binance?.enabled, okx: !!data.okx?.enabled })
  const [uid, setUid] = useState({ binance: data.binance.uid, okx: data.okx.uid })
  const save = useMutation({
    mutationFn: (form: FormData) => {
      function config(p: Provider) {
        const read = (name: string) => String(form.get(p + '_' + name) || '').trim()
        return {
          enabled: enabled[p],
          uid: read('uid'),
          api_url: read('api_url'),
          api_key: read('api_key'),
          secret_key: read('secret_key'),
          passphrase: read('passphrase'),
        }
      }
      return api('exchange/save', {
        poll_interval: form.get('poll_interval'),
        timeout: form.get('timeout'),
        binance: config('binance'),
        okx: config('okx'),
      })
    },
    onSuccess: () => {
      toast.success('交易所配置已保存并生效')
      refresh()
    },
  })
  const test = useMutation({
    mutationFn: (provider: Provider) => api<{ transactions_24h: number }>('exchange/test', { provider }),
    onSuccess: (d, p) => {
      toast.success(names[p] + ' 连接成功，近 24 小时有 ' + d.transactions_24h + ' 条交易记录')
    },
  })
  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault()
        save.mutate(new FormData(e.currentTarget))
      }}
    >
      <Panel title="查询频率" description="时间包含单位，例如 10s。测试连接使用已保存的配置。">
        <div className="fields">
          <Text title="轮询间隔" name="poll_interval" defaultValue={data.poll_interval || '10s'} required />
          <Text title="请求超时" name="timeout" defaultValue={data.timeout || '8s'} required />
        </div>
      </Panel>
      <div className="grid items-start gap-5 xl:grid-cols-2">
        {providers.map((p) => {
          const v = data[p]
          return (
            <Panel
              key={p}
              title={<ExchangeTitle provider={p} />}
              action={<Badge variant="outline">{sources[v?.source] || '未配置'}</Badge>}
            >
              <div className="space-y-4">
                <Toggle
                  title={'启用 ' + names[p]}
                  checked={enabled[p]}
                  onChange={(checked) => toggle({ ...enabled, [p]: checked })}
                />
                <Text
                  title="收款账户 UID"
                  name={p + '_uid'}
                  value={uid[p]}
                  onChange={e => setUid({ ...uid, [p]: e.target.value })}
                  required={enabled[p]}
                  hint="必须与 API 凭证所属账户一致。"
                />
                {!!v.methods?.length && (
                  <div hidden={uid[p].trim() !== v.uid}>
                    <ExchangeMethods methods={v.methods} disabled={save.isPending || !enabled[p] || !v.enabled} />
                  </div>
                )}
                <Text
                  title="API 地址"
                  type="url"
                  name={p + '_api_url'}
                  defaultValue={v?.api_url}
                  required={enabled[p]}
                />
                {(['api_key', 'secret_key', 'passphrase'] as const).map((k) => {
                  if (k === 'passphrase' && p === 'binance') return null
                  const configured =
                    v?.[
                      (k + '_configured') as
                        'api_key_configured' | 'secret_key_configured' | 'passphrase_configured'
                    ]
                  return (
                    <Text
                      key={k}
                      title={{ api_key: 'API Key', secret_key: 'Secret Key', passphrase: 'Passphrase' }[k]}
                      type="password"
                      autoComplete="off"
                      name={p + '_' + k}
                      required={enabled[p] && !configured}
                      placeholder={configured ? '已配置，留空保留' : '未配置'}
                    />
                  )
                })}
                <Button
                  variant="outline"
                  type="button"
                  disabled={test.isPending || save.isPending}
                  onClick={() => test.mutate(p)}
                >
                  <Radio />
                  测试连接
                </Button>
              </div>
            </Panel>
          )
        })}
      </div>
      <Button disabled={save.isPending}>
        <Save />
        保存配置
      </Button>
    </form>
  )
}
export default function Exchange() {
  const q = useQuery({ queryKey: ['exchange'], queryFn: () => api<Config>('exchange/config', {}) })
  return (
    <>
      <Heading
        title="交易所管理"
        description="请使用只读 API 密钥，并设置服务器 IP 白名单。"
      />
      {q.error || !q.data ? (
        <Status error={q.error} retry={q.refetch} />
      ) : (
        <Form key={q.dataUpdatedAt} data={q.data} refresh={q.refetch} />
      )}
    </>
  )
}
