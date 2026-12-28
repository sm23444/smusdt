import { restrictDebugShortcuts } from '@/lib/debug-prevention'
import { lazy, Suspense, useEffect, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Status, Button, Confirm } from '@/features/common'
import { api, signOut, type Info, type MenuItem } from '@/lib/api'
import { Brand } from './brand'
import {
  Wallet,
  ReceiptText,
  SquarePlus,
  Network,
  ChartNoAxesCombined,
  Coins,
  Settings,
  Bell,
  Store,
  CodeXml,
  Building2,
  ShieldCheck,
  LogOut,
  UserRound,
  Maximize,
} from 'lucide-react'
import {
  Sidebar,
  SidebarProvider,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarInset,
  SidebarTrigger,
  SidebarHeader,
  SidebarContent,
  SidebarFooter,
  useSidebar,
} from '@/components/ui/sidebar'
import { Main } from '@/components/layout/main'
const system = () => import('@/features/settings')
const pages = [
  ['/wallet', '收款管理', '钱包管理', Wallet, lazy(() => import('@/features/wallet'))],
  ['/system/exchange', '收款管理', '交易所管理', Building2, lazy(() => import('@/features/exchange'))],
  ['/order', '收款管理', '交易订单', ReceiptText, lazy(() => import('@/features/orders'))],
  ['/create-order', '收款管理', '创建订单', SquarePlus, lazy(() => import('@/features/create'))],
  ['/nodes', '区块网络', '区块节点', Network, lazy(() => import('@/features/nodes'))],
  ['/rate/list', '汇率管理', '同步记录', ChartNoAxesCombined, lazy(() => import('@/features/rates'))],
  ['/rate/syntax', '汇率管理', '汇率配置', Coins, lazy(() => import('@/features/rules'))],
  ['/system/base/base', '系统设置', '基本设置', Settings, lazy(system)],
  ['/system/notifier', '系统设置', '交易通知', Bell, lazy(system)],
  ['/system/checkout', '系统设置', '应用和收银台', Store, lazy(system)],
  ['/system/api', '系统设置', 'API 设置', CodeXml, lazy(() => import('@/features/api-settings'))],
  ['/system/security', '系统设置', '安全设置', ShieldCheck, lazy(system)],
] as const
export default function Admin(props: { path: string; info: Info; menu: MenuItem[] }) {
  return (
    <SidebarProvider open>
      <Layout {...props} />
    </SidebarProvider>
  )
}
function Layout({ path, info, menu }: { path: string; info: Info; menu: MenuItem[] }) {
  const { setOpenMobile, isMobile } = useSidebar()
  const [confirmLogout, setConfirmLogout] = useState(false)
  useEffect(restrictDebugShortcuts, [])
  const logout = useMutation({ mutationFn: () => api('auth/logout', {}), onSuccess: () => signOut(true) })
  const visible = pages.filter(([id]) => menu.some((m) => m.path === id && !m.meta.hide && !m.meta.disable))
  const page = visible.find(([id]) => id === path)
  const Page = page?.[4]
  useEffect(() => {
    document.title = (page?.[2] || '管理控制台') + ' · smusdt'
    window.scrollTo(0, 0)
  }, [page])
  return (
    <>
      <Sidebar>
        <SidebarHeader className="h-16 justify-center group-data-[state=expanded]:pl-5">
          <Brand />
        </SidebarHeader>
        <SidebarContent>
          {[...new Set(visible.map((p) => p[1]))].map((group) => (
            <SidebarGroup key={group} className="py-1">
              <SidebarGroupLabel>{group}</SidebarGroupLabel>
              <SidebarMenu>
                {visible
                  .filter((p) => p[1] === group)
                  .map(([id, , title, Icon]) => (
                    <SidebarMenuItem key={id}>
                      <SidebarMenuButton
                        asChild
                        isActive={id === path}
                        className="h-9 gap-3 data-[active=true]:bg-primary data-[active=true]:text-primary-foreground"
                      >
                        <a href={'#' + id} onClick={() => setOpenMobile(false)}>
                          <Icon />
                          <span>{title}</span>
                        </a>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  ))}
              </SidebarMenu>
            </SidebarGroup>
          ))}
        </SidebarContent>
        <SidebarFooter className="border-t py-3">
          <SidebarMenuButton asChild>
            <a href="#/system/security" onClick={() => setOpenMobile(false)}>
              <UserRound />
              <span>{info.admin_username}</span>
            </a>
          </SidebarMenuButton>
        </SidebarFooter>
      </Sidebar>
      <SidebarInset className="min-w-0 bg-muted/30">
        <header className="sticky top-0 z-20 flex h-16 items-center gap-2 border-b bg-background/95 px-4 backdrop-blur md:px-6">
          {isMobile && <SidebarTrigger aria-label="切换菜单" />}
          <nav aria-label="面包屑" className="mr-auto flex min-w-0 items-center gap-2 text-sm">
            {page && <span className="shrink-0 text-muted-foreground">{page[1]} /</span>}
            <span aria-current="page" className="truncate font-medium">{page?.[2]}</span>
          </nav>
          <Button
            size="icon"
            variant="ghost"
            aria-label="全屏"
            className="hidden sm:flex"
            onClick={() =>
              document.fullscreenElement
                ? document.exitFullscreen()
                : document.documentElement.requestFullscreen()
            }
          >
            <Maximize />
          </Button>
          <Button size="icon" variant="ghost" aria-label="退出登录" onClick={() => setConfirmLogout(true)}>
            <LogOut />
          </Button>
        </header>
        <Main className="mx-auto w-full max-w-7xl space-y-5 md:px-7">
          <Suspense fallback={<Status />}>
            {Page ? (
              <div key={path} className="page-transition-enter">
                <Page path={path} info={info} />
              </div>
            ) : (
              <Status empty>页面不可用，请从菜单选择其他页面</Status>
            )}
          </Suspense>
        </Main>
        <footer className="mt-auto border-t px-6 py-4 text-center text-sm text-muted-foreground">
          smusdt · 收款管理后台
        </footer>
      </SidebarInset>
      {confirmLogout && (
        <Confirm
          title="退出登录"
          detail="下次登录需要重新验证安全入口。"
          busy={logout.isPending}
          run={() => logout.mutate()}
          close={() => setConfirmLogout(false)}
        />
      )}
    </>
  )
}
