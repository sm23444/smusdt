import logo from '@/assets/logo/smusdt.svg'
export function Brand() {
  return (
    <a className="flex items-center gap-3 overflow-hidden" href="#/home">
      <img className="size-8 shrink-0 dark:invert" src={logo} alt="" />
      <span className="text-lg font-bold tracking-tight">smusdt</span>
    </a>
  )
}
