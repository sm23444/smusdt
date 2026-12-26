import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { useConfig, saveConfig, safeURL, type Dict } from '@/lib/api'
import { Panel, Status, Button, Pair, Pick, Text, Field, Modal, Toggle } from './common'
const coins = ['USDT', 'USDC', 'TRX', 'ETH', 'BNB', 'GRAM']
const atom = (c: string) => 'atom_' + c.toLowerCase()
const min = (c: string) => (['USDT', 'USDC', 'TRX'].includes(c) ? '0.000001' : '0.00000001')
const display = (v: string) => (/e-/i.test(v) ? Number(v).toFixed(8).replace(/0+$/, '') : v)
const providers: Dict = {
  'https://api.coingecko.com': 'CoinGecko',
  custom: '自建接口',
}
const urlKey = 'rate_sync_coingecko_api_url',
  secretKey = 'rate_sync_coingecko_api_key'
const defaults: Dict = {
  rate_sync_interval: '3600',
  [urlKey]: Object.keys(providers)[0],
  [secretKey]: '',
  rate_sync_history_days: '30',
  atom_usdt: '0.01',
  atom_usdc: '0.01',
  atom_trx: '0.01',
  atom_eth: '0.000001',
  atom_bnb: '0.00001',
  atom_gram: '0.01',
}
const clean = (v: string) => v.trim().replace(/\/+$/, '')
function Edit({
  config,
  atoms,
  close,
  refresh,
}: {
  config: Dict
  atoms: boolean
  close: () => void
  refresh: () => void
}) {
  const current = clean(config[urlKey])
  const [source, choose] = useState(providers[current] ? current : 'custom')
  const [url, setUrl] = useState(current)
  const [key, setKey] = useState('')
  const [clear, remove] = useState(false)
  const [minutes, interval] = useState(String(+config.rate_sync_interval / 60))
  const [days, keep] = useState(config.rate_sync_history_days)
  const [values, set] = useState<Dict>(() =>
    Object.fromEntries(coins.map((c) => [atom(c), display(config[atom(c)])]))
  )
  const save = useMutation({
    mutationFn: () => {
      if (atoms) {
        for (const c of coins) {
          const v = values[atom(c)]
          if (!/^(?:\d+\.?\d*|\.\d+)$/.test(v) || +v < +min(c) || +v > 100)
            throw Error(c + ' 支付精度应在 ' + min(c) + ' 至 100 之间')
        }
        return saveConfig(values)
      }
      const target = source === 'custom' ? clean(url) : source
      if (!safeURL(target) || /[?#]/.test(target)) throw Error('请输入有效的接口根地址')
      if (!Number.isInteger(+minutes) || +minutes < 10 || +minutes > 1440)
        throw Error('同步间隔应为 10 至 1440 分钟的整数')
      if (!Number.isInteger(+days) || +days < 1 || +days > 365) throw Error('保留天数应为 1 至 365 之间的整数')
      if (key.trim() === '[已配置]' || (config[secretKey] && target !== current && !key.trim() && !clear))
        throw Error('更换来源时请更换或清除已有密钥')
      return saveConfig({
        [urlKey]: target,
        rate_sync_interval: String(+minutes * 60),
        rate_sync_history_days: days,
        ...(clear || key.trim() ? { [secretKey]: clear ? '' : key.trim() } : {}),
      })
    },
    onSuccess: () => {
      toast.success('已保存')
      refresh()
      close()
    },
  })
  return (
    <Modal
      title={atoms ? '链上支付精度' : '同步设置'}
      close={close}
      busy={save.isPending}
      footer={
        <Button disabled={save.isPending} onClick={() => save.mutate()}>
          保存
        </Button>
      }
    >
      {atoms ? (
        <>
          <div className="fields">
            {coins.map((c) => (
              <Text
                key={c}
                title={c}
                hint={'最小 ' + min(c)}
                value={values[atom(c)]}
                onChange={(e) => set({ ...values, [atom(c)]: e.target.value.trim() })}
              />
            ))}
          </div>
          <p className="muted">支付精度用于设置链上支付金额的保留位数和最低支付金额。</p>
        </>
      ) : (
        <>
          <Field title="同步来源">
            <Pick label="同步来源" options={providers} value={source} onChange={choose} />
          </Field>
          {source === 'custom' && (
            <Text title="接口根地址" value={url} onChange={(e) => setUrl(e.target.value)} />
          )}
          <Text
            title="API Key"
            type="password"
            autoComplete="off"
            value={key}
            disabled={clear}
            placeholder={config[secretKey] ? '已配置，留空保留' : '可选'}
            onChange={(e) => setKey(e.target.value)}
          />
          {config[secretKey] && <Toggle title="清除已保存的 API Key" checked={clear} onChange={remove} />}
          <div className="fields">
            <Text
              type="number"
              title="同步间隔（分钟）"
              hint="10 – 1440"
              value={minutes}
              onChange={(e) => interval(e.target.value)}
            />
            <Text
              type="number"
              title="保留记录（天）"
              hint="1 – 365"
              value={days}
              onChange={(e) => keep(e.target.value)}
            />
          </div>
        </>
      )}
    </Modal>
  )
}
export function RateSettings() {
  const q = useConfig(Object.keys(defaults))
  const [dialog, open] = useState('')
  if (!q.data || q.error) return <Status error={q.error} retry={q.refetch} />
  const cfg = { ...defaults, ...q.data }
  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <Panel
        title="汇率同步"
        description={cfg[secretKey] ? 'API Key 已配置' : '未设置 API Key'}
        action={
          <Button variant="outline" size="sm" onClick={() => open('sync')}>
            同步设置
          </Button>
        }
      >
        <div className="flex flex-wrap justify-between gap-4 pt-3">
          {Object.entries({
            同步来源: providers[clean(cfg[urlKey])] || '自建接口',
            同步间隔: +cfg.rate_sync_interval / 60 + ' 分钟',
            记录保留: cfg.rate_sync_history_days + ' 天',
          }).map(([k, v]) => (
            <div key={k}>
              <p className="muted mb-1">{k}</p>
              <strong>{v}</strong>
            </div>
          ))}
        </div>
      </Panel>
      <Panel
        title="链上支付精度"
        action={
          <Button variant="outline" size="sm" onClick={() => open('atoms')}>
            调整
          </Button>
        }
      >
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          {coins.map((c) => (
            <div key={c}>
              <Pair coin={c} />
              <div className="text-sm">{display(cfg[atom(c)])}</div>
            </div>
          ))}
        </div>
      </Panel>
      {dialog && <Edit atoms={dialog === 'atoms'} config={cfg} close={() => open('')} refresh={q.refetch} />}
    </div>
  )
}
