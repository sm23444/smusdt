import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Link2, ExternalLink } from 'lucide-react'
import { api, icon, safeURL, type Info } from '@/lib/api'
import { Panel, Heading, Field, Text, Button, Pick, Multi, Facts, CopyButton, FiatLabel } from './common'
const blank = () => ({
  name: '',
  order_id: 'ADMIN' + Date.now(),
  amount: '',
  fiat: 'CNY',
  currencies: [] as string[],
  hours: '1',
})
export default function Create({ info }: { info: Info }) {
  const [form, set] = useState(blank)
  const q = useMutation({
    mutationFn: () =>
      api<{ payment_url: string }>('order/create', {
        name: form.name.trim(),
        order_id: form.order_id.trim(),
        fiat: form.fiat,
        amount: +form.amount,
        currencies: form.currencies.join(','),
        timeout: +form.hours * 3600,
      }),
  })
  const url = safeURL(q.data?.payment_url)
  return (
    <>
      <Heading title="创建订单" />
      <div className="grid items-start gap-5 xl:grid-cols-[3fr_2fr]">
        <Panel title="订单信息">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (!q.isSuccess && !q.isPending) q.mutate()
            }}
          >
            <fieldset disabled={q.isPending || q.isSuccess} className="fields">
              <Text
                title="收款项目"
                required
                maxLength={64}
                value={form.name}
                onChange={(e) => set({ ...form, name: e.target.value })}
              />
              <Text
                title="订单号"
                required
                maxLength={128}
                value={form.order_id}
                onChange={(e) => set({ ...form, order_id: e.target.value })}
              />
              <Text
                title="订单金额"
                required
                type="number"
                min="1"
                max="99999999"
                step="any"
                value={form.amount}
                onChange={(e) => set({ ...form, amount: e.target.value })}
              />
              <Field title="法币币种">
                <Pick
                  label="法币币种"
                  options={Object.keys(info.trade_fiat)}
                  value={form.fiat}
                  onChange={(v) => set({ ...form, fiat: v })}
                  optionContent={(_, code) => <FiatLabel code={code} />}
                />
              </Field>
              <Field title="限定加密货币">
                <Multi
                  label="不限制币种"
                  confirmSelection
                  options={Object.keys(info.trade_crypto)}
                  values={form.currencies}
                  onChange={(v) => set({ ...form, currencies: v })}
                  optionContent={(code) => (
                    <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                      {icon(code) && <img className="size-4 shrink-0 rounded-full object-contain" src={icon(code)} alt="" />}
                      {code}
                    </span>
                  )}
                />
              </Field>
              <Field title="有效期">
                <Pick
                  label="有效期"
                  options={{ 1: '1 小时', 2: '2 小时', 3: '3 小时' }}
                  value={form.hours}
                  onChange={(v) => set({ ...form, hours: v })}
                />
              </Field>
              <Button disabled={!form.name.trim() || !form.order_id.trim() || !form.amount}>
                <Link2 />
                生成收款链接
              </Button>
            </fieldset>
          </form>
        </Panel>
        <Panel title={q.isSuccess ? '订单已创建' : '收款预览'}>
          <div className="text-3xl font-semibold">
            {form.amount || '0.00'} <FiatLabel code={form.fiat} />
          </div>
          <Facts
            values={{
              项目: form.name,
              订单号: form.order_id,
              币种: form.currencies.join('、') || '不限制',
              有效期: form.hours + ' 小时',
            }}
          />
          {q.isSuccess && (
            <div className="mt-4 space-y-3">
              {url ? (
                <>
                  <div className="rounded-md bg-muted p-3 text-sm break-all">
                    {url}
                    <CopyButton value={url} />
                  </div>
                  <Button asChild>
                    <a href={url} target="_blank" rel="noreferrer">
                      打开收银台
                      <ExternalLink />
                    </a>
                  </Button>
                </>
              ) : (
                <div role="alert">收款链接异常，请在交易订单中核对，避免重复创建。</div>
              )}
              <Button
                variant="outline"
                className="ml-2"
                onClick={() => {
                  set(blank())
                  q.reset()
                }}
              >
                再建一笔
              </Button>
            </div>
          )}
        </Panel>
      </div>
    </>
  )
}
