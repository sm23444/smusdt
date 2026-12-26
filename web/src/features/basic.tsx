import { type ReactNode, type ComponentProps } from 'react'
import { FileSearch, LoaderCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import { Card, CardContent, CardHeader, CardTitle, CardDescription, CardAction } from '@/components/ui/card'
export { Button }
type Child = { children?: ReactNode }
export function Panel({
  title,
  description,
  action,
  children,
  className,
  flush,
}: {
  title?: ReactNode
  description?: ReactNode
  action?: ReactNode
  className?: string
  flush?: boolean
} & Child) {
  return (
    <Card className={cn('min-w-0 gap-4 py-5 shadow-xs', className)}>
      {title && (
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">{title}</CardTitle>
          {description && <CardDescription>{description}</CardDescription>}
          {action && <CardAction>{action}</CardAction>}
        </CardHeader>
      )}
      {flush ? children : <CardContent>{children}</CardContent>}
    </Card>
  )
}
export function Field({
  title,
  hint,
  children,
  className,
}: { title: string; hint?: ReactNode; className?: string } & Child) {
  return (
    <div className={cn('min-w-0 space-y-2', className)}>
      <Label className="flex flex-col items-stretch gap-2 leading-5">
        {title}
        {children}
      </Label>
      {hint && <div className="muted">{hint}</div>}
    </div>
  )
}
export function Text({
  title,
  hint,
  ...props
}: ComponentProps<typeof Input> & { title: string; hint?: ReactNode }) {
  return (
    <Field title={title} hint={hint}>
      <Input {...props} />
    </Field>
  )
}
export function Status({
  error,
  retry,
  empty,
  children,
}: { error?: Error | null; retry?: () => void; empty?: boolean } & Child) {
  return (
    <div
      role="status"
      className="flex min-h-32 flex-col items-center justify-center gap-3 p-4 text-sm text-muted-foreground"
    >
      {error ? (
        <>
          {error.message}
          {retry && (
            <Button type="button" variant="outline" onClick={retry}>
              重新加载
            </Button>
          )}
        </>
      ) : empty ? (
        <>
          <FileSearch className="size-6" />
          {children || '暂无记录'}
        </>
      ) : (
        <LoaderCircle className="animate-spin" />
      )}
    </div>
  )
}
