import { useState } from 'react'
import { RestrictToVerticalAxis } from '@dnd-kit/abstract/modifiers'
import { KeyboardSensor, PointerActivationConstraints, PointerSensor } from '@dnd-kit/dom'
import { move } from '@dnd-kit/helpers'
import { DragDropProvider } from '@dnd-kit/react'
import { useSortable } from '@dnd-kit/react/sortable'
import { useMutation, useQuery } from '@tanstack/react-query'
import { GripVertical, Save, Send, KeyRound } from 'lucide-react'
import { toast } from 'sonner'
import { api, request, client, saveConfig, signOut, safeURL, type Dict, type Info } from '@/lib/api'
import { Heading, Panel, Field, Text, SecretText, Toggle, Pick, Button, Badge, Status, Confirm, CopyButton, Facts, TradeNetworkIcon } from './common'
const baseKeys = [
  'payment_match_mode',
  'notify_max_retry',
  'payment_max_amount',
  'payment_min_amount',
  'payment_timeout',
  'payment_lookback_hour',
  'home_redirect_url',
]
const titles: Dict = {
  '/system/base/base': '基本设置',
  '/system/api': 'API 设置',
  '/system/notifier': '交易通知',
  '/system/security': '安全设置',
}
const keys: Record<string, string[]> = {
  基本设置: baseKeys,
  'API 设置': [
    'api_app_uri',
    'payment_support_url',
    'payment_checkout',
    'payment_network_sort',
  ],
  安全设置: ['admin_username', 'admin_secure', 'admin_login_at', 'admin_login_ip'],
}
type Props = { config: Dict; refresh: () => void }
function Submit({ busy, disabled }: { busy: boolean; disabled?: boolean }) {
  return (
    <Button type="submit" disabled={busy || disabled}>
      <Save />
      {busy ? '保存中…' : '保存设置'}
    </Button>
  )
}
function Base({ config, refresh }: Props) {
  const [mode, select] = useState(config.payment_match_mode || 'classic')
  const save = useMutation({
    mutationFn: (form: FormData) => {
      const values = Object.fromEntries(form) as Dict
      if (+values.payment_min_amount > +values.payment_max_amount) throw Error('单笔最小金额不能高于最大金额')
      if (values.home_redirect_url && !safeURL(values.home_redirect_url))
        throw Error('请输入有效的主页跳转地址')
      return saveConfig({ ...values, payment_match_mode: mode })
    },
    onSuccess: () => {
      toast.success('基本设置已保存')
      refresh()
    },
  })
  function number(key: string, title: string, hint: string, min = 0, max?: number, step = '1') {
    return (
      <Text
        title={title}
        name={key}
        hint={hint}
        type="number"
        min={min}
        max={max}
        step={step}
        defaultValue={config[key]}
        required
      />
    )
  }
  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault()
        save.mutate(new FormData(e.currentTarget))
      }}
    >
      <Panel title="订单与支付">
        <div className="fields">
          {number('payment_min_amount', '单笔最小金额', '按订单传入的法币计价。', 0, undefined, 'any')}
          {number('payment_max_amount', '单笔最大金额', '超过此金额时不接受订单。', 0, undefined, 'any')}
          {number('payment_timeout', '订单默认超时（秒）', '180 – 3600 秒，超时未支付将自动关闭。', 180, 3600)}
          <Field title="金额匹配模式">
            <Pick
              label="金额匹配模式"
              options={{ classic: '传统模式', has_prefix: '前缀匹配', round_off: '修约匹配' }}
              value={mode}
              onChange={select}
            />
          </Field>
        </div>
      </Panel>
      <Panel title="区块扫描与回调">
        <div className="fields">
          {number('payment_lookback_hour', '扫块回溯时间（小时）', '异常重启后回溯交易，减少漏单。', 1)}
          {number('notify_max_retry', '回调最大重试次数', '失败后按 2、4、8、16 分钟等间隔重试。')}

        </div>
      </Panel>
      <Panel title="网关主页">
        <Text
          title="主页跳转地址"
          type="url"
          name="home_redirect_url"
          defaultValue={config.home_redirect_url}
          placeholder="https://"
          hint="留空时，本机显示后台登录页，外部访问返回 404。"
        />
      </Panel>
      <Submit busy={save.isPending} />
    </form>
  )
}
function Notifier({ config, refresh }: Props) {
  const [channel, set] = useState(config.notifier_channel || 'none')
  const configured = channel === config.notifier_channel && !!config.bot_token && !!config.chat_id
  const save = useMutation({
    mutationFn: (form: FormData) => {
      const params = Object.fromEntries(form) as Dict
      if (channel === 'telegram') {
        for (const key of ['bot_token', 'chat_id', 'topic_id']) params[key] = params[key].trim()
        if (!params.bot_token || !params.chat_id) throw Error('请输入 Bot Token 和 Chat ID')
      }
      return api('conf/notifier', { channel, params })
    },
    onSuccess: () => {
      toast.success('交易通知已保存')
      refresh()
    },
  })
  const test = useMutation({
    mutationFn: async () => {
      const res = await request('conf/notifier_test', {})
      const message = res.msg || res.data
      if (!message || message.includes('失败')) throw Error(message || '发送测试失败')
      return message
    },
    onSuccess: (msg) => {
      toast.success(msg)
    },
  })
  return (
    <Panel title="通知渠道" description="测试消息会发送到已保存的通知渠道。">
      <form
        className="max-w-xl space-y-5"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate(new FormData(e.currentTarget))
        }}
      >
        <Pick
          label="通知渠道"
          value={channel}
          options={{ none: '关闭通知', telegram: 'Telegram' }}
          onChange={set}
        />
        {channel === 'telegram' && (
          <>
            <SecretText
              title="Bot Token"
              name="bot_token"
              autoComplete="off"
              defaultValue={config.bot_token}
              required
            />
            <Text title="Chat ID" name="chat_id" autoComplete="off" defaultValue={config.chat_id} required />
            <Text
              title="Topic ID（选填）"
              name="topic_id"
              autoComplete="off"
              defaultValue={config.topic_id}
              placeholder="留空则不指定话题"
            />
          </>
        )}
        {channel === 'none' && config.notifier_channel === 'telegram' && (
          <p className="bad text-sm">保存后将清除原 Telegram 配置。</p>
        )}
        <div className="actions">
          <Submit busy={save.isPending} />
          {channel === 'telegram' && (
            <Button
              type="button"
              variant="outline"
              disabled={test.isPending || save.isPending || !configured}
              onClick={() => test.mutate()}
            >
              <Send />
              发送测试
            </Button>
          )}
        </div>
      </form>
    </Panel>
  )
}
const paymentLabels: Dict = { arbitrum: 'Arbitrum One', bsc: 'BSC', ton: 'TON' }
const paymentSensors = [
  PointerSensor.configure({
    activationConstraints: () => [new PointerActivationConstraints.Distance({ value: 4 })],
  }),
  KeyboardSensor,
]
function PaymentMethodRow({
  id,
  index,
  label,
  disabled,
}: { id: string; index: number; label: string; disabled: boolean }) {
  const { ref, handleRef, isDragging } = useSortable({ id, index, disabled })
  return (
    <li
      ref={ref}
      data-dragging={isDragging || undefined}
      className="flex items-center gap-2 py-1 text-sm data-dragging:rounded-md data-dragging:bg-card data-dragging:shadow-md data-dragging:ring-1 data-dragging:ring-border"
    >
      <span className="w-5 shrink-0 text-xs tabular-nums text-muted-foreground">{index + 1}</span>
      <TradeNetworkIcon id={id} />
      <span className="mr-auto min-w-0 break-words font-medium">{label}</span>
      <Button
        ref={handleRef}
        type="button"
        size="icon"
        variant="ghost"
        className="touch-none cursor-grab text-muted-foreground select-none active:cursor-grabbing sm:size-8"
        disabled={disabled}
        aria-label={`拖动排序：${label}`}
        title="按住拖动排序，或按空格键后用上下方向键移动"
      >
        <GripVertical className="size-5" />
      </Button>
    </li>
  )
}
const apiTokenKey = ['api-auth-token'] as const
type ApiCredentials = { token: string; pid: string }
function ApiSettings({ config, refresh, info }: { info: Info } & Props) {
  const templates = useQuery({
    queryKey: ['checkout'],
    queryFn: async () => {
      const data = await api<Record<string, { name: string; desc: string }>>('conf/checkout_list', {})
      if (!data || !Object.keys(data).length) throw Error('未找到可用的收银台模板')
      return data
    },
  })
  const [template, choose] = useState(config.payment_checkout)
  const options = Object.fromEntries(
    Object.entries(templates.data || {}).map(([key, v]) => [
      key,
      key === 'sm' && v.name === 'sm' ? 'SM 收银台' : v.name || key,
    ])
  )
  const current = options[template] ? template : options.sm ? 'sm' : Object.keys(options)[0]
  const [networks, setNetworks] = useState(() => {
    const valid = Object.keys(info.trade_network).sort()
    return [
      ...new Set([
        ...(config.payment_network_sort || '')
          .split(',')
          .map((s) => s.trim().toLowerCase())
          .filter((s) => valid.includes(s)),
        ...valid,
      ]),
    ]
  })
  const [confirm, ask] = useState(false)
  const auth = useQuery({
    queryKey: apiTokenKey,
    queryFn: async ({ signal }) => {
      const data = await api<ApiCredentials>('conf/api_auth_token', {}, signal)
      if (typeof data?.token !== 'string' || typeof data?.pid !== 'string') throw Error('对接凭据读取失败')
      return data
    },
  })
  const reset = useMutation({
    mutationFn: async () => {
      const data = await api<ApiCredentials>('conf/reset_api_auth_token', {})
      if (!data?.token || !data?.pid) throw Error('未收到新的对接凭据，请检查配置')
      return data
    },
    onSuccess: async (credentials) => {
      await client.cancelQueries({ queryKey: apiTokenKey })
      client.setQueryData(apiTokenKey, credentials)
      ask(false)
      toast.success('令牌已重置，请更新对接应用')
    },
  })
  const save = useMutation({
    mutationFn: (form: FormData) => {
      const values = Object.fromEntries(form) as Dict
      if (values.api_app_uri) {
        const uri = safeURL(values.api_app_uri)
        if (!uri || /[?#]/.test(uri)) throw Error('请输入不含查询参数或片段的 HTTP 或 HTTPS 应用地址')
        values.api_app_uri = uri.replace(/\/+$/, '')
      }
      if (values.payment_support_url && !safeURL(values.payment_support_url).startsWith('https://'))
        throw Error('客服链接必须使用 HTTPS')
      return saveConfig({ ...values, payment_checkout: current, payment_network_sort: networks.join(',') })
    },
    onSuccess: () => {
      toast.success('API 设置已保存')
      refresh()
    },
  })
  return (
    <>
      <form
        className="mt-5 grid items-start gap-5 lg:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault()
          if (!current || templates.isError || save.isPending) return
          save.mutate(new FormData(e.currentTarget))
        }}
      >
        <div className="min-w-0 space-y-5">
          <Panel
            title="对接令牌"
            action={
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={!auth.isSuccess || reset.isPending || save.isPending}
                onClick={() => ask(true)}
              >
                <KeyRound className="hidden sm:block" />
                重置令牌
              </Button>
            }
          >
            {auth.isError ? (
              <Status error={auth.error} retry={auth.refetch} />
            ) : auth.isPending ? (
              <p className="muted" role="status">
                正在读取令牌…
              </p>
            ) : auth.data ? (
              <div className="space-y-3">
                <div className="space-y-1">
                  <p className="text-sm font-medium">商户号 PID</p>
                  <div className="flex items-center gap-2 rounded-md bg-muted px-3 py-2">
                    <code className="min-w-0 flex-1 text-sm select-all">{auth.data.pid}</code>
                    <CopyButton value={auth.data.pid} />
                  </div>
                  <p className="muted">易支付兼容接口需要填写此 PID。新版 API 下单接口不使用 PID。</p>
                </div>
                {auth.data.token ? (
                  <div className="space-y-1">
                    <p className="text-sm font-medium">对接令牌</p>
                    <div className="flex items-center gap-2 rounded-md bg-muted px-3 py-2">
                      <code className="min-w-0 flex-1 text-sm text-balance break-all select-all">{auth.data.token}</code>
                      <CopyButton value={auth.data.token} />
                    </div>
                  </div>
                ) : (
                  <p className="muted">尚未配置对接令牌，请点击「重置令牌」生成。</p>
                )}
              </div>
            ) : (
              <p className="muted">尚未配置对接令牌，请点击「重置令牌」生成。</p>
            )}
          </Panel>
          <Panel title="应用与收银台">
            <div className="space-y-5">
              <Text
                title="应用地址"
                type="url"
                name="api_app_uri"
                defaultValue={config.api_app_uri}
                placeholder="https://pay.example.com"
                hint="用于生成付款链接，留空时使用下单请求的地址。"
              />
              <Text
                title="收银台客服链接"
                name="payment_support_url"
                type="url"
                defaultValue={config.payment_support_url}
                placeholder="https://"
                hint="仅支持 HTTPS，留空时禁用客服按钮。"
              />
              {templates.error || !templates.data ? (
                <Status error={templates.error} retry={templates.refetch} />
              ) : Object.keys(options).length === 1 ? (
                <div className="space-y-2">
                  <div className="actions text-sm font-medium">
                    收银台模板
                    <Badge variant="secondary">{options[current]}</Badge>
                  </div>
                  {templates.data[current].desc && <p className="muted">{templates.data[current].desc}</p>}
                </div>
              ) : (
                <Field title="收银台模板" hint={templates.data[current]?.desc}>
                  <Pick label="收银台模板" value={current} options={options} onChange={choose} />
                </Field>
              )}
            </div>
          </Panel>
        </div>
        <Panel
          title="收银台支付方式排序"
          description="拖动右侧手柄调整顺序，点击「保存设置」后生效。"
          className="lg:row-span-2"
        >
          <DragDropProvider
            sensors={paymentSensors}
            modifiers={[RestrictToVerticalAxis]}
            onDragEnd={(event) => setNetworks(move(networks, event))}
          >
            <ol className="divide-y">
              {networks.map((id, index) => (
                <PaymentMethodRow
                  key={id}
                  id={id}
                  index={index}
                  label={paymentLabels[id] || info.trade_network[id] || id}
                  disabled={save.isPending || networks.length < 2}
                />
              ))}
            </ol>
          </DragDropProvider>
        </Panel>
        <div>
          <Submit busy={save.isPending} disabled={!current || templates.isError} />
        </div>
      </form>
      {confirm && (
        <Confirm
          title="重置令牌"
          detail="原令牌将立即失效，所有对接应用都需要更新。"
          run={() => reset.mutate()}
          close={() => ask(false)}
          busy={reset.isPending}
        />
      )}
    </>
  )
}
function Security({ config, refresh }: Props) {
  const [draft, ask] = useState<Dict>()
  const [showEntrance, revealEntrance] = useState(false)
  const save = useMutation({
    mutationFn: () => saveConfig(draft!),
    onSuccess: () => {
      ask(undefined)
      toast.success('账号与安全入口已更新')
      refresh()
      client.invalidateQueries({ queryKey: ['account'] })
    },
  })
  const password = useMutation({
    mutationFn: (form: FormData) => {
      if (form.get('new_password') !== form.get('confirm_password')) throw Error('两次输入的密码不一致')
      return api('auth/set_password', Object.fromEntries(form))
    },
    onSuccess: () => {
      toast.success('密码已修改，请重新登录')
      signOut()
    },
  })
  return (
    <>
      <Panel title="最近登录">
        <Facts
          values={{
            管理员: config.admin_username,
            登录时间: config.admin_login_at,
            登录IP: config.admin_login_ip,
          }}
        />
      </Panel>
      <div className="grid items-start gap-5 xl:grid-cols-2">
        <Panel title="账号与安全入口">
          <form
            className="space-y-5"
            onSubmit={(e) => {
              e.preventDefault()
              const values = Object.fromEntries(new FormData(e.currentTarget)) as Dict
              if (!values.admin_username.trim()) return toast.error('请输入管理账号')
              ask(values)
            }}
          >
            <Text
              title="管理账号"
              autoComplete="username"
              name="admin_username"
              defaultValue={config.admin_username}
              required
            />
            <Text
              title="安全入口"
              type={showEntrance ? 'text' : 'password'}
              name="admin_secure"
              autoComplete="off"
              defaultValue={config.admin_secure}
              required
              pattern="/[a-zA-Z0-9]{7,}"
              hint="以 / 开头，后接至少 7 位字母或数字。请妥善保存入口。"
            />
            <Toggle title="显示安全入口" checked={showEntrance} onChange={revealEntrance} />
            <Submit busy={save.isPending} />
          </form>
        </Panel>
        <Panel title="修改密码">
          <form
            className="space-y-5"
            onSubmit={(e) => {
              e.preventDefault()
              password.mutate(new FormData(e.currentTarget))
            }}
          >
            {Object.entries({
              password: '当前密码',
              new_password: '新密码',
              confirm_password: '重复新密码',
            }).map(([name, label]) => (
              <Text
                key={name}
                name={name}
                title={label}
                type="password"
                required
                minLength={name === 'password' ? 1 : 6}
                autoComplete={name === 'password' ? 'current-password' : 'new-password'}
              />
            ))}
            <Button disabled={password.isPending}>修改密码</Button>
          </form>
        </Panel>
      </div>
      {draft && (
        <Confirm
          title="更新账号与入口"
          detail="请确认已保存登录信息。修改入口后，原入口将失效。"
          busy={save.isPending}
          close={() => ask(undefined)}
          run={() => save.mutate()}
        />
      )}
    </>
  )
}
export default function Settings({ path, info }: { path: string; info: Info }) {
  const title = titles[path]
  const q = useQuery({
    queryKey: ['settings', path],
    queryFn: ({ signal }) =>
      title === '交易通知'
        ? api<Dict>('conf/notifier_config', {}, signal)
        : api<Dict>('conf/gets', { keys: keys[title] }, signal),
  })
  const Form =
    title === '基本设置'
      ? Base
      : title === '交易通知'
        ? Notifier
        : title === '安全设置'
          ? Security
          : ApiSettings
  return (
    <>
      <Heading title={title} />
      {q.error || !q.data ? (
        <Status error={q.error} retry={q.refetch} />
      ) : (
        <Form key={q.dataUpdatedAt} info={info} config={q.data} refresh={q.refetch} />
      )}
    </>
  )
}
