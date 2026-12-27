# Docker 部署指南

本项目只支持 Docker 部署。无需安装 Go、Node.js 或 pnpm。只有使用 Compose 时才需要 Docker Compose v2。

## 一键安装

适用于全新的 Linux x86_64 主机和 iStoreOS。请在 Docker 所在主机的私人终端执行，确保可以访问 GitHub 和 GHCR。命令会下载并执行[安装脚本](../../scripts/install.sh)，也可先检查脚本再在仓库根目录执行 `sh scripts/install.sh`。

~~~sh
curl -fsSL https://raw.githubusercontent.com/sm23444/smusdt/main/scripts/install.sh | sh
~~~

主机没有 curl 时可改用 `wget -O - https://raw.githubusercontent.com/sm23444/smusdt/main/scripts/install.sh | sh`。脚本使用本机 Docker，自动拉取 `ghcr.io/sm23444/smusdt:latest`。容器名为 `smusdt`，重启策略为 `unless-stopped`。

| 可选参数 | 常规 Linux | iStoreOS / OpenWrt |
| --- | --- | --- |
| `SMUSDT_DIR` | `/opt/smusdt` | `/mnt/nvme0n1-4/docker/smusdt` |
| `SMUSDT_PORT` | `44400` | `44407` |
| `SMUSDT_HOST` | 优先使用 SSH 连接的服务器地址 | 优先使用 LAN 地址 |

使用其他磁盘或端口时，在首次执行时指定参数。例如，以下命令将后台地址显示为 `http://192.168.100.1:44407/安全入口`。

~~~sh
curl -fsSL https://raw.githubusercontent.com/sm23444/smusdt/main/scripts/install.sh | SMUSDT_DIR=/mnt/nvme0n1-4/docker/smusdt SMUSDT_PORT=44407 SMUSDT_HOST=192.168.100.1 sh
~~~

先确认数据盘已经挂载。主数据库和 ChainScanner 数据库放在安装目录的 `data/` 下，程序日志放在 `log/` 下。`SMUSDT_HOST` 只控制终端显示的地址，不能限制访问来源。Docker 会发布宿主机端口，公网部署请先配置防火墙和 HTTPS 反向代理，再通过 HTTPS 登录。

### 保存首次部署结果

脚本在新容器内通过本地安装表单验证一次性安装令牌，成功后在终端显示以下信息。示例中的尖括号代表实际生成的值。

~~~text
后台地址        http://192.168.100.1:44407/<随机入口>
安全入口        /<随机入口>
管理员账号      sm_<随机账号>
管理员密码      <随机密码>
API 对接令牌    <商户对接使用的令牌>
易支付 PID      1000
一次性安装令牌  <本次安装令牌>（已失效）
持久化目录      /mnt/nvme0n1-4/docker/smusdt
~~~

1. 将登录信息保存到密码管理器。脚本不另存明文凭据文件，也不会在重跑时找回密码。请勿公开终端输出。
2. 打开完整后台地址，用生成的账号和密码登录。如果自动识别的主机地址不对，只替换主机地址，保留端口和安全入口。
3. 在「安全设置」修改密码，在「API 设置 → 应用与收银台」填写应用地址，然后按[使用手册](../usage.md#5-后台配置顺序)配置收款方式。
4. 对接商户时使用 API 对接令牌。一次性安装令牌已经失效，不参与登录和支付签名。

### 安装中断与恢复

- 提示容器已存在或数据目录非空时，脚本不会替换容器或重置账号。先用 `docker ps -a --filter name=smusdt` 和 `docker port smusdt` 核对现有部署。
- 启动超时或安装响应异常时，保留数据目录。若首页仍显示安装表单，使用 `docker logs smusdt` 中最近一次启动生成的令牌[手动完成初始化](../usage.md#4-首次初始化)。
- 已完成初始化但遗失登录信息时，先确认容器和数据卷，再按[重置说明](../faq/login-reset.md)恢复账号。重置会更换账号、密码和安全入口。API 对接令牌可以登录后在「API 设置」查看。
- 一键安装的容器使用 `docker logs smusdt` 和 `docker restart smusdt` 查看日志和重启。更新时先拉取新镜像，停服备份后沿用原端口和两个目录[重建容器](../usage.md#36-不使用-compose-的-docker-命令)，无需再次初始化。

## 从 GitHub 源码部署

### 1. 获取源码

~~~bash
git clone https://github.com/sm23444/smusdt.git
cd smusdt
~~~

### 2. 创建环境文件

~~~bash
cp .env.example .env
~~~

Windows PowerShell 使用以下命令。

~~~powershell
Copy-Item .env.example .env
~~~

默认配置使用 SQLite，服务端口是 44400。需要交易所收款时，在 .env 填写 Binance 或 OKX 的配置。

### 3. 构建并启动

~~~bash
docker compose up -d --build
~~~

Dockerfile 会自动构建 React 后台、编译 Go 服务，并把后台资源嵌入最终镜像。

### 4. 查看服务

~~~bash
docker compose ps
docker compose logs -f smusdt
~~~

浏览器打开 http://服务器地址:44400/。首次启动时，从日志获取一次性安装令牌并完成初始化。

## 使用已发布的 GHCR 镜像

GitHub Actions 会在 main 分支和正式版本标签上构建 linux/amd64 镜像。镜像地址使用以下格式。

~~~text
ghcr.io/sm23444/smusdt:latest
~~~

在 .env 中设置镜像地址。

~~~dotenv
SMUSDT_IMAGE=ghcr.io/sm23444/smusdt:latest
~~~

拉取并启动镜像。

~~~bash
docker compose pull
docker compose up -d --no-build
~~~

私有镜像需要先登录 GHCR。

~~~bash
docker login ghcr.io
~~~

## 配置和持久化

Compose 会挂载以下目录。

| 宿主机路径 | 容器路径 | 用途 |
| --- | --- | --- |
| ./data | /var/lib/smusdt | 主数据库和 ChainScanner 数据库 |
| ./log | /var/log/smusdt | 程序日志 |

主要环境变量如下。

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| SMUSDT_PORT | 44400 | 宿主机访问端口 |
| SMUSDT_IMAGE | smusdt:local | Compose 使用的镜像名称 |
| SMUSDT_VERSION | dev | 源码构建时写入前端和程序的版本标记 |
| SMUSDT_TRUSTED_PROXIES | 空 | 可信反向代理地址或网段 |
| CHAINSCANNER_DB | /var/lib/smusdt/chainscanner.sqlite | ChainScanner 节点数据库路径 |

交易所环境变量见[交易所内部转账收款](../exchange-payment.md)。

## 升级和备份

升级前先备份 data 和 log。使用源码构建时执行。

~~~bash
docker compose down
docker compose up -d --build
~~~

使用 GHCR 镜像时执行。

~~~bash
docker compose pull
docker compose up -d --no-build
~~~

不要删除 data 目录。主数据库、管理员配置、订单和 ChainScanner 节点数据都保存在这里。

## 常用运维命令

~~~bash
docker compose ps
docker compose logs -f smusdt
docker compose restart smusdt
docker compose down
~~~

重置管理员密码时，先确认容器名称，再执行。

~~~bash
docker exec -it smusdt smusdt reset
~~~

## 发布到 GitHub

1. 提交源码、Dockerfile、Compose 文件、.env.example、工作流、文档和许可文件。
2. 不要提交 .env、data、log、数据库、构建产物和 node_modules。
3. 推送 main 后，CI 会检查前端、Go、ChainScanner 和 Docker 构建。
4. 将根目录 VERSION 改为语义化版本，例如 0.0.51。
5. 创建匹配的标签 v0.0.51 并推送，Docker 工作流会发布对应 GHCR 镜像。
6. 将 GitHub Packages 中的容器包设置为公开，部署者就能使用 docker compose pull。
