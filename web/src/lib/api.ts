import { QueryClient, useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import aptosNetworkIcon from '@/assets/networks/aptos.png'
import arbitrumNetworkIcon from '@/assets/networks/arbitrum.png'
import bscNetworkIcon from '@/assets/networks/bsc.png'
import ethereumNetworkIcon from '@/assets/networks/ethereum.png'
import ethereumTokenIcon from '@/assets/tokens/ETH.png'
import binanceExchangeIcon from '@/assets/exchanges/binance.png'
import okxExchangeIcon from '@/assets/exchanges/okx.png'
import plasmaNetworkIcon from '@/assets/networks/plasma.png'
import polygonNetworkIcon from '@/assets/networks/polygon.png'
import solanaNetworkIcon from '@/assets/networks/solana.png'
import tonNetworkIcon from '@/assets/networks/ton.png'
import tronNetworkIcon from '@/assets/networks/tron.png'
export type Dict = Record<string, string>
export type Info = {
  admin_username: string
  trade_type: Dict
  trade_network: Dict
  trade_crypto: Dict
  trade_fiat: Record<string, object>
}
export type MenuItem = { name: string; path: string; meta: { hide: boolean; disable: boolean } }
type Reply<T> = { data: T; code: number; total?: number; msg?: string; message?: string }
export const client = new QueryClient({
  defaultOptions: {
    queries: { retry: false, refetchOnWindowFocus: false, gcTime: 0 },
    mutations: {
      gcTime: 0,
      retry: false,
      onError: (e) => {
        toast.error(e.message)
      },
    },
  },
})
const storage = 'smusdt.admin.session'
export function token() {
  return sessionStorage.getItem(storage) || ''
}
export function signIn(value: string) {
  sessionStorage.setItem(storage, value)
  window.location.replace('#/home')
}
export function signOut(entrance = false) {
  sessionStorage.removeItem(storage)
  client.clear()
  if (entrance) document.getElementById('root')!.dataset.entrance = 'yes'
  window.location.replace('#/login')
}
export async function request<T = string>(
  path: string,
  body?: unknown,
  signal?: AbortSignal
): Promise<Reply<T>> {
  const auth = path === 'auth/login' ? '' : token()
  const response = await fetch('/api/' + path, {
    method: body === undefined ? 'GET' : 'POST',
    headers: { 'Content-Type': 'application/json', ...(auth ? { Authorization: auth } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
    cache: 'no-store',
    mode: 'same-origin',
    signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(30000)]) : AbortSignal.timeout(30000),
  }).catch((error: unknown) => {
    if (error instanceof Error && error.name === 'TimeoutError') {
      throw Error('请求超时，请刷新页面查看最新状态')
    }
    throw error
  })
  const payload: Reply<T> = await response
    .json()
    .catch(() => ({ code: response.status === 403 ? 403 : 500, msg: '服务返回异常，请稍后重试' }))
  if (response.status === 403 || payload.code === 403) {
    const entrance = payload.msg === '未授权访问' || path === 'auth/login'
    if (auth && auth === token()) signOut(entrance)
    throw Error(entrance ? '请重新验证安全入口' : '登录已过期，请重新登录')
  }
  if (!response.ok || payload.code !== 200) {
    const d = payload.data as { message?: string } | undefined
    throw Error(payload.msg || d?.message || payload.message || '请求失败，请重试')
  }
  return payload
}
export async function api<T = string>(path: string, body?: unknown, signal?: AbortSignal) {
  return (await request<T>(path, body, signal)).data
}
export function useConfig(keys: string[]) {
  return useQuery({ queryKey: ['config', ...keys], queryFn: () => api<Dict>('conf/gets', { keys }) })
}
export function saveConfig(values: Dict) {
  return api(
    'conf/sets',
    Object.entries(values).map(([key, value]) => ({ key, value }))
  )
}
export function safeURL(url?: string) {
  if (!url) return ''
  try {
    const u = new URL(url)
    if (['http:', 'https:'].includes(u.protocol) && !u.username && !u.password) return u.href
  } catch {
    return ''
  }
  return ''
}
export function time(value?: string) {
  return value ? value.replace('T', ' ').slice(0, 19) : '—'
}
export function asDate(value: string) {
  return value ? value.replace('T', ' ') + (value.length === 16 ? ':00' : '') : ''
}
export function clip(value: string, n = 9) {
  return value?.length > n * 2 + 2 ? value.slice(0, n) + '…' + value.slice(-n) : value || '—'
}
export async function copy(value: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value)
      return true
    } catch {
      // 浏览器可能拒绝写入，继续尝试在本次点击中复制选区。
    }
  }
  const previous = document.activeElement
  const field = document.createElement('textarea')
  field.value = value
  field.readOnly = true
  field.className = 'pointer-events-none fixed top-0 left-0 size-px opacity-0'
  // 弹窗会限制焦点，临时选区必须留在当前弹窗内。
  const container = previous?.closest('[role="dialog"]') ?? document.body
  try {
    container.appendChild(field)
    field.focus({ preventScroll: true })
    field.select()
    return document.activeElement === field && document.execCommand('copy')
  } catch {
    return false
  } finally {
    field.remove()
    if (previous instanceof HTMLElement) previous.focus({ preventScroll: true })
  }
}
export const assets: Record<string, string> = {
  ...import.meta.glob<string>('../assets/{networks,tokens}/*.svg', {
    eager: true,
    import: 'default',
  }),
  '../assets/networks/aptos.png': aptosNetworkIcon,
  '../assets/networks/arbitrum.png': arbitrumNetworkIcon,
  '../assets/networks/bsc.png': bscNetworkIcon,
  '../assets/networks/ethereum.png': ethereumNetworkIcon,
  '../assets/tokens/ETH.png': ethereumTokenIcon,
  '../assets/networks/plasma.png': plasmaNetworkIcon,
  '../assets/networks/polygon.png': polygonNetworkIcon,
  '../assets/networks/solana.png': solanaNetworkIcon,
  '../assets/networks/ton.png': tonNetworkIcon,
  '../assets/networks/tron.png': tronNetworkIcon,
}
const exchanges: Record<string, string> = {
  binance: binanceExchangeIcon,
  okx: okxExchangeIcon,
}
const fiats: Record<string, string> = import.meta.glob<string>('../assets/fiat/*.svg', {
  eager: true,
  import: 'default',
})
const networkIconAliases: Dict = { binance: 'bsc' }
export const icon = (name: string, network = false) => {
  const assetName = network ? networkIconAliases[name] || name : name
  const assetPath = '../assets/' + (network ? 'networks' : 'tokens') + '/' + assetName
  return assets[assetPath + '.png'] || assets[assetPath + '.svg']
}
export const exchangeIcon = (name: string) => exchanges[name.toLowerCase()]
export const fiatIcon = (code: string) => fiats['../assets/fiat/' + code.toUpperCase() + '.svg']
