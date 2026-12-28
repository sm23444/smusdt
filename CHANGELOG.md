# 更新记录

## 未发布

本节记录 `main` 上尚未打版本标签的变更。

- 只发布 `linux/amd64` Docker 镜像。部署和升级见[使用手册](docs/usage.md)。
- 修复订单有效期、交易哈希展示、代理下收银台地址、后台补单认领和链上事件重试，并统一管理后台布局。
- 链上扫描改用 ChainScanner。没有待支付订单时，完成剩余扫描和确认后进入待机。保留重启补扫，支持按网络检测节点。
- 重做管理后台和首次安装页。钱包按地址管理，收银台网络可拖动排序。
- 币安和欧易支持先测试连接再启用。法币计价只保留 CNY 和 USD。
- 移除 Base、X Layer、MQTT 和非订单转账通知。
- 对接统一使用 [`smusdt API v1`](docs/api/api.md)。从旧版升级前请核对商户插件，升级后通过原安全入口重新登录后台。

[早期更新记录](https://github.com/sm23444/smusdt/blob/1f8c51ddf0f343ceae2e6526dead6b7bc3c1a9da/CHANGELOG.md#v0050)
