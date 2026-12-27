# smusdt 使用手册

这份文档适合第一次部署 smusdt 的用户，覆盖 Docker 部署、首次初始化、后台配置、链上收款、交易所收款、API 对接、升级备份和常见故障处理。

## 1. 项目组成

smusdt 是 Docker-only 的加密货币收款网关。运行时只有一个 `smusdt` 容器，ChainScanner 已经编译进 smusdt 程序，不需要额外启动扫描器容器。

项目包含以下功能：

- 链上收款、收银台和支付回调。
- ChainScanner 区块扫描、交易查询、节点检测、备用节点切换和手动验单。
- Binance Pay 和 OKX 内部转账收款。
- CNY、USD 法币计价。
- React + Shadcn Admin 管理后台。
- SQLite 主数据库和独立的 ChainScanner 数据库。

支持的链上网络包括 Tron、Ethereum、BSC、Polygon、Arbitrum One、Solana、Aptos、Plasma 和 TON。实际使用某条网络前，需要在钱包管理中配置对应的收款地址，并在区块节点页面确认节点可用。

## 2. 部署前准备

部署机器只需要：

- Docker Engine
- 一键安装需要 curl 或 wget，使用 Compose 部署时需要 Docker Compose v2。
- 可以访问 GitHub 和所需区块节点、交易所 API 的网络

项目不要求宿主机安装 Go、Node.js 或 pnpm。

生产环境需要准备：

- 一个固定的访问地址或域名。
- HTTPS 反向代理。
- 持久化目录的备份位置。
- 需要使用交易所收款时，对应交易所的只读 API 凭据。

## 3. 部署方式

首次安装推荐在 Linux x86_64 或 iStoreOS 的 Docker 主机上执行[一键安装](docker/docker.md#一键安装)。成功后保存脚本显示的登录信息和 API 对接令牌，打开完整后台地址登录，直接从第 5 节继续。

```sh
curl -fsSL https://raw.githubusercontent.com/sm23444/smusdt/main/scripts/install.sh | sh
```

下面的 Compose 和 Docker 命令适合希望自行设置账号密码的用户。选择一种方式即可。

### 3.1 获取项目

```bash
git clone https://github.com/sm23444/smusdt.git
cd smusdt
```

### 3.2 创建配置文件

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

### 3.3 使用 GHCR 预构建镜像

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

### 3.4 从源码构建镜像

需要验证当前源码或使用尚未发布的修改时执行：

```bash
docker compose config --quiet
docker compose up -d --build
```

Dockerfile 会在构建阶段完成后台构建、Go 编译和静态资源嵌入。运行阶段仍然只有一个 smusdt 容器。

### 3.5 iStoreOS 示例

iStoreOS 的 Docker 项目目录使用 `/mnt/nvme0n1-4/docker` 时：

```bash
mkdir -p /mnt/nvme0n1-4/docker/smusdt
cd /mnt/nvme0n1-4/docker/smusdt
git clone https://github.com/sm23444/smusdt.git .
cp .env.example .env
sed -i 's#^SMUSDT_IMAGE=.*#SMUSDT_IMAGE=ghcr.io/sm23444/smusdt:latest#' .env
sed -i 's#^SMUSDT_PORT=.*#SMUSDT_PORT=44407#' .env
mkdir -p data log
docker compose pull
docker compose up -d --no-build
```

访问地址：

```text
http://192.168.100.1:44407/
```

### 3.6 不使用 Compose 的 Docker 命令

也可以直接运行预构建镜像。数据卷必须保留，否则删除容器后会丢失订单和配置。

```bash
mkdir -p /mnt/nvme0n1-4/docker/smusdt/data
mkdir -p /mnt/nvme0n1-4/docker/smusdt/log

docker run -d --name smusdt --restart=unless-stopped -p 44407:8080 -e LISTEN=:8080 -e SQLITE=/var/lib/smusdt/sqlite.db -e CHAINSCANNER_DB=/var/lib/smusdt/chainscanner.sqlite -e LOG=/var/log/smusdt/ -v /mnt/nvme0n1-4/docker/smusdt/data:/var/lib/smusdt -v /mnt/nvme0n1-4/docker/smusdt/log:/var/log/smusdt ghcr.io/sm23444/smusdt:latest
```

## 4. 首次初始化

使用一键安装的用户已自动完成这一步。下面的步骤用于手动安装。

### 4.1 获取一次性安装令牌

查看容器日志：

```bash
docker compose logs smusdt
```

或：

```bash
docker logs smusdt
```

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

在「基本设置」确认金额范围、订单默认超时和金额匹配模式。在「API 设置 → 应用与收银台」填写商户可访问的 HTTPS 应用地址，用于生成付款链接。这里也可以设置收银台客服链接。

法币计价只保留 CNY 和 USD。不要在生产环境中使用未验证的汇率源。

### 5.2 钱包管理

进入「收款管理 → 钱包管理」：

1. 添加收款钱包地址。
2. 选择对应网络和币种。
3. 保存并启用收款方式。
4. 确认同一地址、网络和币种没有重复配置。

钱包管理负责收款地址和收款方式。区块节点配置属于「区块网络 → 区块节点」，两者是分开的配置。

### 5.3 区块节点

进入「区块网络 → 区块节点」：

1. 按网络查看 ChainScanner 节点。
2. 先检测内置节点。
3. 节点失败或历史数据不足时，添加备用节点。
4. 使用「手动检测」确认节点状态、最新区块高度和响应延迟。
5. 启用至少一个可用节点后，再创建链上订单。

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

### 5.6 收银台支付方式

在「API 设置」中调整收银台支付方式排序。拖动排序后点击保存，收银台会按保存后的顺序显示。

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

1. 登录后台进入「系统管理 → API 设置」。
2. 复制 API 对接令牌。
3. 按 API 文档生成签名。
4. 使用 `POST /api/v1/order/create-order` 创建收银台订单，或使用 `POST /api/v1/order/create-transaction` 创建指定支付方式的订单。
5. 保存返回的 `trade_id`、`order_id` 和 `payment_url`。
6. 商户回调收到通知后，必须校验签名、订单号、交易金额和状态。
7. 回调处理成功后返回文档要求的成功响应，避免网关重复通知。

协议名称是 `smusdt API v1`。接口路径保留通用的 `/api/v1/order/*` 和 `/api/v1/pay/*` 结构，支付协议标识、环境变量和容器名称使用 smusdt。

## 8. 运维命令

### 查看状态

```bash
docker compose ps
docker compose logs --tail=100 smusdt
```

### 持续查看日志

```bash
docker compose logs -f smusdt
```

### 重启

```bash
docker compose restart smusdt
```

### 停止和启动

```bash
docker compose down
docker compose up -d --no-build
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

### 使用 GHCR 镜像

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
docker compose ps
docker port smusdt
```

### 找不到一次性安装令牌

查看当前容器日志。服务重启后旧令牌会失效，需要使用新日志中生成的令牌。

### 节点页面没有状态

确认钱包管理中已启用对应网络和币种，再到区块节点页面手动检测节点。没有有效收款方式时，ChainScanner 不会为该网络建立实际订单扫描任务。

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
