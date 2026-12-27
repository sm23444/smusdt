# smusdt 收款网关

smusdt 是独立维护的收款网关，提供 smusdt 原生支付接口。支持链上收款、币安与欧易交易所内部转账收款，并提供收银台、订单管理和支付回调。法币计价支持 CNY 和 USD。

后台基于 [Shadcn Admin](https://github.com/satnaing/shadcn-admin) 的 React 与 TypeScript 界面。链上扫描、节点检测、备用节点切换和手动验单统一使用 [ChainScanner](https://github.com/GMWalletApp/ChainScanner)。

程序内部命令、容器路径、数据库表、环境变量和支付协议均使用 smusdt 命名。部署只支持 Docker，不要求安装 Go、Node.js 或 pnpm。

## 支持范围

- 链上网络包括 Tron、Ethereum、BSC、Polygon、Arbitrum One、Solana、Aptos、Plasma 和 TON。
- 法币计价仅支持 CNY 和 USD。
- 区块节点按网络分组，支持内置节点、备用节点、节点检测和手动检测。
- 交易所收款支持 Binance Pay 和 OKX 内部转账配置。

## Docker 快速部署

在安装了 Docker Engine 的 Linux x86_64 服务器上执行以下命令。镜像已包含后台、收银台和 ChainScanner，无需下载源码或安装 Docker Compose。

~~~sh
docker run -d --name smusdt --restart=unless-stopped \
  -p 44400:8080 \
  -v /opt/smusdt/data:/var/lib/smusdt \
  -v /opt/smusdt/log:/var/log/smusdt \
  ghcr.io/sm23444/smusdt:latest
~~~

### 首次登录

1. 执行 `docker logs smusdt`，复制本次启动生成的**一次性安装令牌**，不要公开日志。
2. 在可信内网打开 `http://服务器地址:44400/`，填入令牌并自行设置管理员账号和密码。公网部署请先配置 HTTPS 反向代理并限制端口访问。
3. 保存安装成功页显示的**安全入口和 API 对接令牌**。今后用带安全入口的完整地址登录，根地址不会再显示安装页。

数据和日志分别保存在 `/opt/smusdt/data` 和 `/opt/smusdt/log`。已有实例请先查看[升级和备份](docs/docker/docker.md#升级和备份)，沿用原来的端口和挂载目录。

其他部署方式可选 [iStoreOS 示例](docs/docker/docker.md#istoreos-示例)或下方的 Docker Compose。完成一种部署后，直接按[使用手册](docs/usage.md#5-后台配置顺序)配置收款。

## 使用 Docker Compose 从源码部署

### 1. 获取源码

在准备部署的服务器上安装 Docker Engine 和 Docker Compose v2，然后获取仓库。

~~~bash
git clone https://github.com/sm23444/smusdt.git
cd smusdt
~~~

### 2. 创建配置文件

Linux、macOS 或 iStoreOS 使用以下命令。

~~~bash
cp .env.example .env
~~~

Windows PowerShell 使用以下命令。

~~~powershell
Copy-Item .env.example .env
~~~

首次启动可以直接使用 .env 的默认值。需要使用交易所收款时，再填写 Binance 或 OKX 的环境变量。

### 3. 构建并启动

~~~bash
docker compose up -d --build
~~~

这个命令会在 Docker 构建阶段自动完成后台前端构建、Go 编译和资源嵌入。宿主机不需要安装 Go、Node.js 或 pnpm。

默认访问地址是 http://服务器地址:44400/。端口可以在 .env 中通过 SMUSDT_PORT 修改。

### 4. 查看状态和日志

~~~bash
docker compose ps
docker compose logs -f smusdt
~~~

首次启动时，从日志中获取一次性安装令牌，完成管理员初始化并保存生成的安全入口。已安装实例使用原安全入口登录。

## 使用 Docker Compose 部署 GHCR 镜像

推送到 GitHub 后，仓库中的工作流会构建 linux/amd64 镜像并推送到 GHCR。当前仓库的镜像地址是 `ghcr.io/sm23444/smusdt:latest`。

把 .env 中的 SMUSDT_IMAGE 改成实际镜像地址，例如下面的形式。

~~~dotenv
SMUSDT_IMAGE=ghcr.io/sm23444/smusdt:latest
~~~

然后执行以下命令。使用已经发布的镜像时不再重新构建源码。

~~~bash
docker compose pull
docker compose up -d --no-build
~~~

私有 GHCR 包需要先登录。公开 GHCR 包可以直接拉取。

~~~bash
docker login ghcr.io
~~~

## 数据、日志和升级

上面的 `docker run` 示例将数据保存在 `/opt/smusdt` 下，Compose 默认保存在仓库目录下。

- data/sqlite.db 保存主数据库。
- data/chainscanner.sqlite 保存 ChainScanner 节点、检测结果和扫描状态。
- log 保存程序日志。

使用 `docker run` 部署的实例请按[升级指南](docs/docker/docker.md#升级和备份)重建容器。下面的命令仅适用于 Compose 部署，操作前请停止服务并备份 data 和 log。

~~~bash
docker compose down
docker compose up -d --build
~~~

使用 GHCR 镜像时改用下面的命令。

~~~bash
docker compose pull
docker compose up -d --no-build
~~~

不要删除 data 目录，否则会丢失订单、管理员配置和 ChainScanner 节点数据。

## GitHub 发布流程

1. 在 GitHub 创建空仓库，不要自动生成 README、License 或 .gitignore。
2. 在本地检查工作区，只提交源码、前端锁文件、Docker 文件、工作流、文档、第三方源码和许可文件。
3. 确认 data、log、.env、数据库、日志、node_modules、web/dist 和可执行文件没有进入提交。
4. 推送 main 分支。CI 会运行前端检查、Go 测试、ChainScanner 测试和 Docker 构建检查。
5. 发布正式版本时，先把根目录 VERSION 改成语义化版本，例如 0.0.51，再提交并推送 main。
6. 创建匹配的标签并推送，例如 v0.0.51。Docker 工作流会把镜像推送到 GHCR，并生成对应版本标签。
7. 在 GitHub Packages 中把容器包设置为公开，其他人就能直接拉取镜像部署。

本仓库已配置 GitHub 远程地址 `https://github.com/sm23444/smusdt`，主分支为 `main`。发布新版本时，先在本地完成测试和提交，再推送对应提交或版本标签。

## 文档

- [完整使用手册](docs/usage.md)
- [Docker 部署指南](docs/docker/docker.md)
- [区块节点与备用节点](docs/faq/rpc-endpoint.md)
- [交易所内部转账收款](docs/exchange-payment.md)
- [API 接口](docs/api/api.md)
- [交易类型](docs/trade-type.md)
- [更新记录](CHANGELOG.md)

## 项目来源与致谢

smusdt 是在 [BEpusdt](https://github.com/v03413/bepusdt) 项目基础上独立重构和持续维护的版本。项目沿用了 BEpusdt 在收款网关、订单处理、支付回调和 Docker 部署方面的业务基础，并对后台、区块扫描、配置模型、协议标识、环境变量、容器路径和品牌进行了重新设计。

项目同时参考了 [EPUSDT / GM Pay](https://github.com/GMWalletApp/epusdt) 的多链收款、收银台、支付插件对接和链上扫描方案。当前运行时的协议、环境变量、容器名称、数据路径和品牌均以 smusdt 为准，历史项目名称仅用于说明来源和演进关系。

直接纳入仓库的 ChainScanner 源码位于 `third_party/ChainScanner`，其许可证和版权声明按该目录中的文件保留。

## 上游与许可

- smusdt 衍生源码保留 [GPL-3.0](LICENSE) 许可。
- ChainScanner 源码保留 [AGPL-3.0](third_party/ChainScanner/LICENSE) 与[版权声明](third_party/ChainScanner/NOTICE)。发布集成版本时应核对 GPL-3.0 与 AGPL-3.0 第 13 条对组合分发和网络使用的要求。
- Shadcn Admin 的代码保留 [MIT 许可](web/LICENSE)。公开分发前，应另外核对使用的第三方品牌图标及其来源许可。
