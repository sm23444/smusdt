# smusdt 使用手册

这份文档适合第一次部署 smusdt 的用户，覆盖 Docker 部署、首次初始化、后台配置、链上收款、交易所收款、API 对接、升级备份和常见故障处理。

## 1. 项目组成

smusdt 是 Docker-only 的加密货币收款网关。运行时只有一个 `smusdt` 容器，ChainScanner 已经编译进 smusdt 程序，不需要额外启动扫描器容器。

项目包含以下功能：

- 链上收款、收银台和支付回调。
- ChainScanner 区块扫描、交易查询、节点检测、兜底节点切换和手动验单。
- Binance Pay 和 OKX 内部转账收款。
- CNY、USD 法币计价。
- React + Shadcn Admin 管理后台。
- SQLite 主数据库和独立的 ChainScanner 数据库。

支持的链上网络包括 Tron、Ethereum、BSC、Polygon、Arbitrum One、Solana、Aptos、Plasma 和 TON。在钱包管理中配置对应的收款地址后，ChainScanner 会按订单自动选用该网络的节点。

## 2. 部署前准备

部署机器只需要：

- Docker Engine
- 选择 Compose 部署时需要 Docker Compose v2。
- 可以访问 GHCR 和所需区块节点、交易所 API 的网络。

项目不要求宿主机安装 Go、Node.js 或 pnpm。

生产环境需要准备：

- 一个固定的访问地址或域名。
- HTTPS 反向代理。
- 持久化目录的备份位置。
- 需要使用交易所收款时，对应交易所的只读 API 凭据。

## 3. 部署方式

### 3.1 Linux 服务器直接运行镜像

推荐在 Linux x86_64 服务器上直接启动容器。主数据库和 ChainScanner 数据库共用宿主机的 `/opt/smusdt/data` 目录，日志写入 `/opt/smusdt/log`。

```sh
docker run -d --name smusdt --restart=unless-stopped \
  -p 44400:8080 \
  -v /opt/smusdt/data:/var/lib/smusdt \
  -v /opt/smusdt/log:/var/log/smusdt \
  ghcr.io/sm23444/smusdt:latest
```

启动后访问 `http://服务器地址:44400/`，按[第 4 节](#4-首次初始化)获取安装令牌并设置账号密码。公网环境请先配置 HTTPS 反向代理并限制服务端口访问。

iStoreOS 用户可改用 [iStoreOS 示例](docker/docker.md#istoreos-示例)，按实际挂载路径部署，示例端口为 `44407`。

### 3.2 获取 Compose 项目

以下步骤仅供选择 Compose 的用户使用。已经用 `docker run` 部署的用户直接进入第 4 节。

```bash
git clone https://github.com/sm23444/smusdt.git
cd smusdt
```

### 3.3 创建配置文件

```bash
cp .env.example .env
```

Windows PowerShell：

```powershell
Copy-Item .env.example .env
```

默认宿主机端口是 `44400`。需要使用其他端口时修改 `.env`：

```dotenv
SMUSDT_PORT=44407
```

容器内部监听端口固定为 `8080`，只修改 `SMUSDT_PORT` 即可。

### 3.4 使用 Compose 启动 GHCR 镜像

将 `.env` 中的镜像改为：

```dotenv
SMUSDT_IMAGE=ghcr.io/sm23444/smusdt:latest
```

然后启动：

```bash
mkdir -p data log
docker compose config --quiet
docker compose pull
docker compose up -d --no-build
```

### 3.5 从源码构建镜像

需要验证当前源码或使用尚未发布的修改时执行：

```bash
docker compose config --quiet
docker compose up -d --build
```

Dockerfile 会在构建阶段完成后台构建、Go 编译和静态资源嵌入。运行阶段仍然只有一个 smusdt 容器。

## 4. 首次初始化

### 4.1 获取一次性安装令牌

查看容器日志。自定义过容器名时请将 `smusdt` 替换为实际名称。

```bash
docker logs smusdt
```

Compose 用户也可以在项目目录执行 `docker compose logs smusdt`。

找到类似下面的内容：

```text
一次性安装令牌: 64 位大写十六进制字符串
```

一次性安装令牌用于授权第一次创建管理员账号。它只在当前服务启动周期有效，服务重启后会生成新令牌，初始化成功后立即失效。它和 API 对接令牌、管理员密码是三种不同的凭证。

### 4.2 完成初始化

打开部署地址，在初次安装页面填写：

1. 一次性安装令牌。
2. 管理员账号。
3. 管理员密码。
4. 确认管理员密码。

初始化成功后，页面会显示一次 API 对接令牌。请立即保存 API 对接令牌，并保存页面生成的安全入口。

### 4.3 登录后台

已安装实例需要使用安全入口访问后台。后台登录需要管理员账号和密码。

不要把一次性安装令牌、API 对接令牌或安全入口放到公开截图、前端代码、日志分享和 Git 仓库中。

## 5. 后台配置顺序

首次登录后建议按照以下顺序配置。

### 5.1 基本设置

在「系统设置 → 基本设置」确认金额范围、订单默认超时和金额匹配模式。

进入「系统设置 → 应用和收银台」，填写付款人可访问的 smusdt 公网根地址，例如 `https://pay.example.com`。生成付款链接时会用到这个地址。不要附加后台安全入口或 API 路径。对接易支付 Pro 时，应用地址应与插件中的 smusdt 网关地址一致。你也可以在这里设置收银台客服链接和模板。

法币计价只保留 CNY 和 USD。不要在生产环境中使用未验证的汇率源。

### 5.2 钱包管理

进入「收款管理 → 钱包管理」：

1. 添加收款钱包地址。
2. 选择对应网络和币种。
3. 保存并启用收款方式。
4. 确认同一地址、网络和币种没有重复配置。

钱包管理负责收款地址和收款方式。区块节点配置属于「区块网络 → 区块节点」，两者是分开的配置。

### 5.3 区块节点

进入「区块网络 → 区块节点」，在节点清单查看各网络的扫描状态和可用、不可用、超时的节点数量。有扫描数据时，网络行直接显示已扫高度和目标高度。展开网络可查看节点明细。每条收款网络至少保留一个已启用、可扫块的普通节点，无需在收款前点击「检测」。

点击「添加节点」，手动选择区块网络。日常扫块选「普通节点」，用于修复读取失败的区块选「兜底节点」。粘贴供应商提供的完整主网地址，核对自动选择的协议。地址中已包含密钥时，API Key 留空。仅当表单显示「历史接口地址」时才需要配对接口。

保存前可以点击「测试连接」查看高度和耗时。测试会占用供应商请求额度，不会保存节点。点击「保存节点」即可添加，无需先测试。

收银台选定或更换网络后，节点页会自动同步扫描状态，无需刷新网页。排查连接时，点击网络行右侧的「检测」可检查该网络下所有已启用的节点，展开后可单独检测一个节点。「检测全部」会检查所有网络。批量检测时页面每秒更新检测进度。详见[节点配置指南](faq/rpc-endpoint.md)。

ChainScanner 数据保存在 `data/chainscanner.sqlite`。它不使用旧版后台里的逐链 RPC 配置，也不需要单独启动服务。

### 5.4 汇率配置

进入「汇率配置」：

1. 确认 CNY 和 USD 的汇率来源。
2. 设置同步间隔和历史保留天数。
3. 手动执行一次同步。
4. 检查同步记录中是否有成功记录和有效汇率。

汇率同步失败时，订单不会凭空生成有效汇率。应先检查外网访问、接口地址和 API Key。

### 5.5 交易所管理

交易所收款是可选功能。进入「收款管理 → 交易所管理」后配置 Binance Pay 或 OKX 内部转账。

- 只使用只读 API Key。
- 不要开启提现、转账和交易权限。
- 配置收款 UID，并确保 API Key 所属 UID 一致。
- 先使用测试连接验证当前填写内容的最近账单读取权限，再打开对应卡片底部的“保存并启用”开关。只有打开开关后，交易所轮询才会启动。
- 交易所收款使用交易所账单中的交易 ID，不会产生链上交易哈希。

### 5.6 收银台网络排序

进入「系统设置 → 应用和收银台」，在「收银台网络排序」中拖动每行右侧的手柄，调整区块网络和交易所的显示顺序，点击「保存设置」生效。

## 6. 创建和验证第一笔订单

建议先使用小额测试订单验证完整流程：

1. 确认钱包、网络、币种和节点均已启用。
2. 使用 `create-order` 创建收银台订单。
3. 在浏览器打开返回的 `payment_url`。
4. 使用测试钱包完成付款。
5. 在「交易订单」查看订单状态和链上交易哈希。
6. 确认订单达到内置确认深度后变为已支付。
7. 检查商户回调是否收到，并验证回调签名。

API 详细参数、签名方式和回调格式见 [API 接口文档](api/api.md)。交易类型列表见 [交易类型](trade-type.md)。

## 7. API 对接要点

1. 登录后台进入「系统设置 → API 设置」。
2. 复制 API 对接令牌。
3. 按 API 文档生成签名。
4. 使用 `POST /api/v1/order/create-order` 创建收银台订单，或使用 `POST /api/v1/order/create-transaction` 创建指定支付方式的订单。
5. 保存返回的 `trade_id`、`order_id` 和 `payment_url`。
6. 商户回调收到通知后，必须校验签名、订单号、交易金额和状态。
7. 回调处理成功后返回文档要求的成功响应，避免网关重复通知。

协议名称是 `smusdt API v1`。接口路径保留通用的 `/api/v1/order/*` 和 `/api/v1/pay/*` 结构，支付协议标识、环境变量和容器名称使用 smusdt。

## 8. 运维命令

以下命令以容器名 `smusdt` 为例。Compose 用户也可参考[常用运维命令](docker/docker.md#常用运维命令)。

### 查看状态

```bash
docker ps -a --filter name=smusdt
docker logs --tail=100 smusdt
```

### 持续查看日志

```bash
docker logs -f smusdt
```

### 重启

```bash
docker restart smusdt
```

### 停止和启动

```bash
docker stop smusdt
docker start smusdt
```

### 重置管理员密码

先确认容器名称，再执行：

```bash
docker exec -it smusdt smusdt reset
```

### 备份

停止服务后备份以下目录：

```text
data/
log/
```

`data/sqlite.db` 保存主数据库，`data/chainscanner.sqlite` 保存 ChainScanner 节点和扫描状态。两个文件都要备份。

## 9. 升级

使用 `docker run` 部署的实例请按[升级和备份](docker/docker.md#升级和备份)拉取镜像、停服备份并重建容器。保留原端口、挂载目录和自定义参数。

### 使用 Compose 部署的 GHCR 镜像

```bash
docker compose pull
docker compose up -d --no-build
```

### 使用源码构建

```bash
git pull --ff-only
docker compose up -d --build
```

升级前先备份 `data` 和 `log`。不要删除数据目录，也不要让两个 smusdt 实例同时使用同一份 SQLite 数据库。

## 10. 常见问题

### 页面打不开

检查容器状态、端口占用和端口映射：

```bash
docker ps -a --filter name=smusdt
docker port smusdt
```

### 找不到一次性安装令牌

查看当前容器日志。服务重启后旧令牌会失效，需要使用新日志中生成的令牌。

### 网络显示待机或节点显示未检测

同一网络还有有效订单时，网络会继续扫描。最后一笔订单支付成功或过期后，网络可能先显示「收尾中」，待剩余区块、补扫和必要确认处理完毕后进入「待机」。默认 3 小时的扫块回溯时间用于恢复可能遗漏的付款，不会延长订单有效期或让过期订单继续追踪新区块。

单个节点显示「未检测」只表示暂无检测记录。若已有链上待付款订单且长时间没有进度，请核对订单所选网络及收款地址，再展开对应网络检查节点是否已启用、能否正常连接。

### 订单没有到账

依次检查订单状态、收款地址、交易类型、交易金额、节点可用性和确认深度。手动补单也会执行交易证据和确认深度校验。

### 回调没有收到

检查应用地址、商户回调地址、HTTPS、反向代理和商户服务器防火墙。先查看订单详情中的回调记录，再检查 smusdt 日志。

### 交易所收款没有订单

确认 API Key 只读权限、收款 UID、币种收款方式和轮询日志。交易所账单中的 UID 必须与后台配置一致。

## 11. 相关文档

- [Docker 部署指南](docker/docker.md)
- [ChainScanner 节点配置指南](faq/rpc-endpoint.md)
- [交易所收款配置](exchange-payment.md)
- [API 接口文档](api/api.md)
- [执行原理说明](api/how-it-works.md)
- [交易类型](trade-type.md)
- [更新记录](../CHANGELOG.md)
