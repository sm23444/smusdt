# Docker 部署指南

本项目只支持 Docker 部署。部署机器只需要 Docker Engine 和 Docker Compose v2，不需要安装 Go、Node.js、pnpm 或手动编译程序。

## 从 GitHub 源码部署

### 1. 获取源码

~~~bash
git clone YOUR_GITHUB_REPO_URL
cd YOUR_REPO_DIR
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
docker compose logs -f smusdt-exchange
~~~

浏览器打开 http://服务器地址:44400/。首次启动时，从日志获取一次性安装令牌并完成初始化。

## 使用已发布的 GHCR 镜像

GitHub Actions 会在 main 分支和正式版本标签上构建 linux/amd64 镜像。镜像地址使用以下格式。

~~~text
ghcr.io/OWNER/REPO:latest
~~~

在 .env 中设置镜像地址。

~~~dotenv
SMUSDT_IMAGE=ghcr.io/OWNER/REPO:latest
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
docker compose logs -f smusdt-exchange
docker compose restart smusdt-exchange
docker compose down
~~~

重置管理员密码时，先确认容器名称，再执行。

~~~bash
docker exec -it smusdt-exchange smusdt reset
~~~

## 发布到 GitHub

1. 提交源码、Dockerfile、Compose 文件、.env.example、工作流、文档和许可文件。
2. 不要提交 .env、data、log、数据库、构建产物和 node_modules。
3. 推送 main 后，CI 会检查前端、Go、ChainScanner 和 Docker 构建。
4. 将根目录 VERSION 改为语义化版本，例如 0.0.51。
5. 创建匹配的标签 v0.0.51 并推送，Docker 工作流会发布对应 GHCR 镜像。
6. 将 GitHub Packages 中的容器包设置为公开，部署者就能使用 docker compose pull。
