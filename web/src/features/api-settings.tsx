import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { KeyRound } from 'lucide-react'
import { toast } from 'sonner'
import { api, client } from '@/lib/api'
import { Button, Confirm, CopyButton, Heading, Panel, Status } from './common'

const apiTokenKey = ['api-auth-token'] as const
type ApiCredentials = { token: string; pid: string }

export default function ApiSettings() {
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
  return (
    <div className="space-y-5">
      <Heading title="API 设置" />
      <Panel
        title="对接令牌"
        action={
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={!auth.isSuccess || reset.isPending}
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
          <div className="space-y-5">
            <div className="space-y-2">
              <p className="text-sm font-medium">商户号 PID</p>
              <div className="flex min-h-9 items-center gap-2 rounded-md bg-muted px-3 py-1">
                <code className="min-w-0 flex-1 text-sm select-all">{auth.data.pid}</code>
                <CopyButton value={auth.data.pid} />
              </div>
              <p className="muted">易支付兼容接口需要填写此 PID。新版 API 下单接口不使用 PID。</p>
            </div>
            {auth.data.token ? (
              <div className="space-y-2">
                <p className="text-sm font-medium">对接令牌</p>
                <div className="flex min-h-9 items-center gap-2 rounded-md bg-muted px-3 py-1">
                  <code className="min-w-0 flex-1 text-sm text-balance break-all select-all">
                    {auth.data.token}
                  </code>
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
      {confirm && (
        <Confirm
          title="重置令牌"
          detail="原令牌将立即失效，所有对接应用都需要更新。"
          run={() => reset.mutate()}
          close={() => ask(false)}
          busy={reset.isPending}
        />
      )}
    </div>
  )
}
