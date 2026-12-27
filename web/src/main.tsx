import { lazy, Suspense, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import {
  createHashHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
  useLocation,
} from '@tanstack/react-router'
import { QueryClientProvider, useQuery, useMutation } from '@tanstack/react-query'
import { ArrowRight, Eye, EyeOff } from 'lucide-react'
import { Toaster } from '@/components/ui/sonner'
import { Button, Text, Panel, Status } from '@/features/basic'
import { Brand } from '@/components/layout/brand'
import { api, token, signIn, client, type Info, type MenuItem } from '@/lib/api'
import './styles/index.css'
import './styles/admin.css'
const Layout = lazy(() => import('@/components/layout/admin'))
const old: Record<string, string> = { 2: 'notifier', 3: 'security', 4: 'api', 6: 'exchange' }
function Login() {
  const [entrance, requirePath] = useState(document.getElementById('root')!.dataset.entrance === 'yes')
  const [show, toggle] = useState(false)
  const login = useMutation({
    mutationFn: async (data: FormData) => {
      if (entrance) {
        const value = String(data.get('entrance')).trim()
        if (!/^\/?[a-zA-Z0-9]+$/.test(value)) throw Error('请输入正确的安全入口')
        const r = await fetch('/' + value.replace(/^\//, ''), {
          mode: 'same-origin',
          cache: 'no-store',
          referrerPolicy: 'no-referrer',
        })
        if (
          !r.ok ||
          !r.redirected ||
          new URL(r.url).pathname !== '/' ||
          (await r.text()).includes('data-entrance="yes"')
        )
          throw Error('安全入口无效')
        document.getElementById('root')!.dataset.entrance = ''
        requirePath(false)
      }
      return api<{ token: string }>('auth/login', {
        username: String(data.get('username')).trim(),
        password: data.get('password'),
      })
    },
    onSuccess: (d) => signIn(d.token),
    onError: (e) => {
      if (e.message.includes('安全入口')) requirePath(true)
    },
  })
  return (
    <main className="grid min-h-svh place-items-center bg-muted/50 p-5">
      <div className="w-full max-w-sm space-y-6">
        <div className="flex justify-center">
          <Brand />
        </div>
        <Panel title="登录管理后台" description="使用管理员账号访问收款控制台。">
          <form
            className="space-y-5"
            onSubmit={(e) => {
              e.preventDefault()
              login.mutate(new FormData(e.currentTarget))
            }}
          >
            {entrance && (
              <Text
                name="entrance"
                type="password"
                autoComplete="off"
                title="安全入口"
                placeholder="请输入安装时生成的安全入口"
                required
              />
            )}
            <Text name="username" title="账号" autoComplete="username" placeholder="请输入账号" required />
            <div className="relative">
              <Text
                name="password"
                title="密码"
                className="pr-10"
                type={show ? 'text' : 'password'}
                autoComplete="current-password"
                placeholder="请输入密码"
                required
              />
              <Button
                className="absolute bottom-0 right-0"
                size="icon"
                variant="ghost"
                type="button"
                aria-label="切换密码显示"
                onClick={() => toggle(!show)}
              >
                {show ? <EyeOff /> : <Eye />}
              </Button>
            </div>
            {login.error && (
              <p role="alert" className="text-sm text-destructive">
                {login.error.message}
              </p>
            )}
            <Button type="submit" className="w-full" disabled={login.isPending}>
              {login.isPending ? '验证中…' : '登录'}
              <ArrowRight />
            </Button>
          </form>
        </Panel>
      </div>
    </main>
  )
}
function App() {
  const loc = useLocation()
  const path = loc.pathname
  const redirect = path === '/system/base/base' && old[String((loc.search as { type?: number }).type)]
  const logged = !!token() && path !== '/login'
  useEffect(() => {
    if (!logged && path !== '/login') location.replace('#/login')
    else if (logged && (path === '/' || path === '/home')) location.replace('#/wallet')
    else if (logged && redirect) location.replace('#/system/' + redirect)
  }, [path, logged, redirect])
  const account = useQuery({
    queryKey: ['account'],
    enabled: logged,
    queryFn: () => Promise.all([api<Info>('auth/info'), api<MenuItem[]>('auth/menu')]),
  })
  if (!logged) return <Login />
  if (!account.data || redirect) return <Status error={account.error} retry={account.refetch} />
  return (
    <Suspense fallback={<Status />}>
      <Layout path={path} info={account.data[0]} menu={account.data[1]} />
    </Suspense>
  )
}
const root = createRootRoute({
  errorComponent: () => (
    <Status empty>
      <Button onClick={() => location.reload()}>页面加载失败，点击重试</Button>
    </Status>
  ),
})
const router = createRouter({
  history: createHashHistory(),
  routeTree: root.addChildren(
    ['/', '$'].map((path) => createRoute({ path, getParentRoute: () => root, component: App }))
  ),
})
createRoot(document.getElementById('root')!).render(
  <QueryClientProvider client={client}>
    <RouterProvider router={router} />
    <Toaster
      position="top-center"
      richColors
      duration={6000}
      closeButton
      offset={24}
      toastOptions={{
        className: 'sm:min-w-[360px] border-2 px-5 py-4 text-sm font-semibold shadow-xl',
      }}
    />
  </QueryClientProvider>
)
