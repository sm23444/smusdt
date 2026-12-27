# smusdt 管理后台

后台基于 [Shadcn Admin](https://github.com/satnaing/shadcn-admin/tree/de00d9aecf83d50a2aba9770fdf25c4811b39281) 的侧栏、主题与 shadcn/ui 组件，保留上游 MIT 许可。使用 React、TypeScript、Tailwind CSS、TanStack Router、TanStack Query 和 Recharts。

## 生产构建

在 web 目录执行以下命令，与仓库 CI 使用相同的 pnpm 版本。

    pnpm install --frozen-lockfile --shamefully-hoist
    pnpm exec eslint src
    pnpm run build:prod

构建生成 dist/secure.html 及 dist/assets。将 dist 内容放到仓库的 static/secure 后再编译 Go 程序。由 Go 渲染安全入口标识并提供同源接口，使用原后台专属入口访问。

## 页面与数据

- src/components/layout/admin.tsx 维护菜单分组与按需加载的页面。可见页面取决于登录后返回的菜单。
- src/features 下是业务页面。所有 shadcn/ui 组件位于 src/components/ui。
- src/lib/api.ts 统一处理请求、登录状态和配置读写。仅将登录令牌存入当前标签页的 sessionStorage，密码交给浏览器管理。
- 区块节点页仅在手动检测单个网络或全部网络时每秒读取一次本机进度，检测结束即停止。节点探测与支付扫描的区别见[节点指南](../docs/faq/rpc-endpoint.md)。
- 支付收银台仍由原 Go 服务提供，独立于后台构建。
