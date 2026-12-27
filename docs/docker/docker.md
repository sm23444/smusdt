# Docker 部署指南

本项目只支持 Docker 部署。无需安装 Go、Node.js 或 pnpm。只有使用 Compose 时才需要 Docker Compose v2。

## Linux 服务器

在 Linux x86_64 服务器上使用 Docker Engine 直接运行 GHCR 镜像。镜像已内置 ChainScanner。以下命令适用于首次部署，已有实例请先看[升级和备份](#升级和备份)。

~~~sh
docker run -d --name smusdt --restart=unless-stopped \
  -p 44400:8080 \
  -v /opt/smusdt/data:/var/lib/smusdt \
  -v /opt/smusdt/log:/var/log/smusdt \
  ghcr.io/sm23444/smusdt:latest
~~~

`-p 44400:8080` 将宿主机的 44400 端口映射到容器的 8080 端口。需要更换端口时只修改左侧数字。公网部署请通过 HTTPS 反向代理访问，限制外部直接访问服务端口。同机反向代理可将端口映射改为 `-p 127.0.0.1:44400:8080`。

## iStoreOS 示例

以下示例适用于 x86_64 设备。先确认数据盘已挂载，并将 `/mnt/nvme0n1-4/docker` 换成设备实际使用的 Docker 目录。

~~~sh
docker run -d --name smusdt --restart=unless-stopped \
  -p 44407:8080 \
  -v /mnt/nvme0n1-4/docker/smusdt/data:/var/lib/smusdt \
  -v /mnt/nvme0n1-4/docker/smusdt/log:/var/log/smusdt \
  ghcr.io/sm23444/smusdt:latest
~~~

## 首次初始化

1. 执行 `docker logs smusdt`，复制最近一次启动生成的“一次性安装令牌”。如果容器名称不同，请替换命令中的 `smusdt`。
2. 在可信内网打开 `http://服务器地址:44400/`。iStoreOS 示例使用 `http://路由器地址:44407/`。在网页填写令牌，自行设置管理员账号和密码。
3. 保存安装成功页显示的安全入口及 API 对接令牌，点击页面上的后台入口登录。后续请直接访问带安全入口的完整地址。
4. 按[使用手册](../usage.md#5-后台配置顺序)配置应用地址和收款方式。

初始化前重启容器会更换一次性安装令牌，初始化成功后令牌立即失效。已经启动但未完成初始化时，可直接按以上步骤继续，无需重新创建容器。请勿公开含有令牌的日志或截图。

以下 Compose 方案可按需选择。已经用 `docker run` 启动的实例无需重复部署。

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

## 使用 Docker Compose 部署 GHCR 镜像

GitHub Actions 会在 main 分支和正式版本标签上构建 linux/amd64 镜像。镜像地址使用以下格式。

~~~text
ghcr.io/sm23444/smusdt:latest
~~~

按上方步骤获取源码并创建 .env，跳过构建步骤，在 .env 中设置镜像地址。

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

### 使用 docker run 的实例

1. 运行 `docker pull ghcr.io/sm23444/smusdt:latest`。拉取成功后，核对原容器的端口、挂载目录和自定义配置。
2. 执行 `docker stop smusdt`，备份宿主机上的 `data` 和 `log` 目录。确认备份包含 `sqlite.db` 和 `chainscanner.sqlite`。
3. 确认数据已持久化到宿主机并完成备份后，执行 `docker rm smusdt` 移除旧容器。使用原部署的 `docker run` 命令重建，保持端口、挂载目录和自定义参数不变。
4. 使用原安全入口登录。如果再次出现初始化页面，先检查数据目录挂载，不要重新初始化。

### 使用 Docker Compose 的实例

停服备份 data 和 log 后，使用源码构建的实例执行以下命令。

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

使用 `docker run` 部署时，分别用 `docker ps -a --filter name=smusdt` 查看状态、`docker logs -f smusdt` 跟踪日志、`docker restart smusdt` 重启容器。

使用 Compose 部署时，在项目目录中按需执行以下命令。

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
