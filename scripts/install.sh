#!/bin/sh
# 仅用于首次安装。完整读取函数后再执行，避免下载中断时执行半截脚本。
fail() {
    printf '安装中止。%s\n' "$1" >&2
    exit 1
}

server_host() {
    if [ -n "${SMUSDT_HOST:-}" ]; then
        printf '%s\n' "$SMUSDT_HOST"
    elif command -v uci >/dev/null 2>&1; then
        uci -q get network.lan.ipaddr | cut -d/ -f1
    elif [ -n "${SSH_CONNECTION:-}" ]; then
        printf '%s\n' "$SSH_CONNECTION" | awk '{print $3}'
    else
        hostname -I 2>/dev/null | awk '{print $1}'
    fi
}

install_smusdt() {
    set +x
    set -eu
    umask 077
    name=${SMUSDT_NAME:-smusdt}
    image=${SMUSDT_IMAGE:-ghcr.io/sm23444/smusdt:latest}
    if [ -f /etc/openwrt_release ]; then
        dir=${SMUSDT_DIR:-/mnt/nvme0n1-4/docker/smusdt}
        port=${SMUSDT_PORT:-44407}
        [ -n "${SMUSDT_DIR:-}" ] || [ -d /mnt/nvme0n1-4/docker ] ||
            fail '请先确认磁盘已挂载，或指定 SMUSDT_DIR 安装目录。'
    else
        dir=${SMUSDT_DIR:-/opt/smusdt}
        port=${SMUSDT_PORT:-44400}
    fi
    case "$port" in 0*|*[!0-9]*) fail '端口应为 1 至 65535 的整数。' ;; esac
    [ "$port" -le 65535 ] || fail '端口超出范围。'
    case "$dir" in /|*,*|*:*) fail '安装目录无效。' ;; /*) ;; *) fail '请使用绝对路径。' ;; esac
    case "$name" in [!a-zA-Z0-9]*|*[!a-zA-Z0-9_.-]*) fail '容器名称无效。' ;; esac
    case "$image" in -*) fail '镜像名称无效。' ;; esac
    host=$(server_host)
    host=${host:-127.0.0.1}
    case "$host" in
        *[!a-zA-Z0-9.:-]*) fail 'SMUSDT_HOST 只填写 IP 或域名。' ;;
        *:*:*) host="[$host]" ;;
        *:*) fail '请用 SMUSDT_PORT 单独指定端口。' ;;
    esac

    command -v docker >/dev/null 2>&1 || fail '请先安装 Docker。'
    docker info >/dev/null 2>&1 || fail '无法连接本机 Docker，请检查服务和权限。'
    if docker container inspect "$name" >/dev/null 2>&1; then
        fail "容器 $name 已存在，未做任何更改。更新请参阅升级指南。"
    fi
    if [ -d "$dir/data" ]; then
        existing=$(ls -A "$dir/data") || fail '无法检查数据目录。'
        [ -z "$existing" ] || fail "数据目录 $dir/data 非空，已保留原有数据。"
    fi

    printf '正在启动 %s …\n' "$image" >&2
    if [ -z "${SMUSDT_IMAGE:-}" ]; then
        docker pull "$image" >&2 || fail '拉取镜像失败。'
    fi
    mkdir -p "$dir/data" "$dir/log" || fail '无法创建数据和日志目录。'
    id=$(docker run -d --name "$name" --restart=unless-stopped \
        -p "$port:8080" \
        --mount "type=bind,src=$dir/data,dst=/var/lib/smusdt" \
        --mount "type=bind,src=$dir/log,dst=/var/log/smusdt" \
        "$image") || fail '启动失败，请检查端口和目录权限。'

    # 只读取本次创建的容器，等待同一次启动的令牌和服务就绪消息。
    attempts=0
    while :; do
        token=$(docker logs --tail 100 "$id" 2>&1 | awk '
            /^一次性安装令牌: / { token=$2; ready=0 }
            /^smusdt 启动成功/ { ready=1 }
            END { if (ready) print token }' | tr -d '\r')
        case "$token" in *[!0-9A-F]*) fail '安装令牌格式异常。' ;; esac
        [ "${#token}" -eq 64 ] && break
        attempts=$((attempts + 1))
        [ "$attempts" -lt 60 ] || fail "未等到初始化就绪。请用 docker logs $name 检查并手动完成安装。"
        sleep 1
    done

    # 前 6 字节用于账号，后 18 字节用于密码。通过标准输入提交，避免在命令行暴露凭据。
    random=$(docker exec "$id" od -An -N24 -tx1 /dev/urandom | tr -d '[:space:]')
    case "$random" in *[!0-9a-f]*) fail '生成随机账号密码失败，请手动完成安装。' ;; esac
    [ "${#random}" -eq 48 ] || fail '生成随机账号密码失败，请手动完成安装。'
    username="sm_$(printf '%s' "$random" | cut -c1-12)"
    password=$(printf '%s' "$random" | cut -c13-)
    result=$(printf 'install_token=%s&username=%s&password=%s&confirm_password=%s' \
        "$token" "$username" "$password" "$password" |
        docker exec -i "$id" wget -qO- -T 20 -Y off --post-file /dev/stdin http://127.0.0.1:8080/install) ||
        fail "自动初始化未收到成功响应。请检查 docker logs $name 和安装页面，勿删除数据目录。"

    api=$(printf '%s\n' "$result" | sed -n 's/.*id="api_token"[^>]*>\([0-9A-F]*\)<.*/\1/p')
    entrance=$(printf '%s\n' "$result" | sed -n 's/.*class="back-button" href="\(\/[0-9A-F]*\)".*/\1/p')
    if [ "${#api}" -ne 64 ] || [ "${#entrance}" -ne 33 ]; then
        fail '无法确认初始化结果，请参阅部署指南中的恢复步骤，勿删除数据目录。'
    fi
    printf '\nsmusdt 已完成首次部署，请立即将以下信息保存到密码管理器。\n'
    printf '后台地址        http://%s:%s%s\n' "$host" "$port" "$entrance"
    printf '安全入口        %s\n管理员账号      %s\n管理员密码      %s\n' "$entrance" "$username" "$password"
    printf 'API 对接令牌    %s\n易支付 PID      1000\n' "$api"
    printf '一次性安装令牌  %s（已失效）\n' "$token"
    printf '持久化目录      %s\n\n' "$dir"
    printf '请勿分享终端截图。首次登录后请修改密码，并在「API 设置」中填写应用地址。\n'
    if [ "$host" = 127.0.0.1 ]; then
        printf '从其他设备访问时，请将 127.0.0.1 替换为服务器实际地址。\n'
    fi
}

install_smusdt
