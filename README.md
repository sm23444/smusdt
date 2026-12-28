# smusdt 收款网关

smusdt 支持 USDT、USDC 等加密货币收款，按 CNY 或 USD 计价。只需一个 Docker 容器即可运行收银台、管理后台和 ChainScanner，支持订单管理与支付回调。

- **链上收款**支持 Tron、Ethereum、BSC、Polygon、Arbitrum One、Solana、Aptos、Plasma 和 TON。
- **交易所收款**支持 Binance Pay 和 OKX 内部转账。

## 文档

- [**完整使用手册**](docs/usage.md) · [Docker 部署指南](docs/docker/docker.md) · [Docker Compose](docs/docker/docker.md#使用-docker-compose-部署-ghcr-镜像) · [更新记录](CHANGELOG.md)
- [区块节点](docs/faq/rpc-endpoint.md) · [交易所收款](docs/exchange-payment.md) · [API 对接](docs/api/api.md) · [交易类型](docs/trade-type.md)

## 项目来源、致谢与许可

smusdt 基于 [BEpusdt](https://github.com/v03413/bepusdt) 的订单处理和支付回调逻辑独立重构，参考了 [EPUSDT / GM Pay](https://github.com/GMWalletApp/epusdt) 的多链收款、收银台、插件对接和扫块方案。

感谢 ChainScanner 团队的开源贡献。smusdt 内置 ChainScanner，用于链上扫块和交易识别。 [ChainScanner 仓库](https://github.com/GMWalletApp/ChainScanner)

- smusdt 沿用 [GPL-3.0](LICENSE)，后台基于 [Shadcn Admin](https://github.com/satnaing/shadcn-admin)（[MIT](web/LICENSE)）。
- ChainScanner 源码保留 [AGPL-3.0](third_party/ChainScanner/LICENSE) 和[版权声明](third_party/ChainScanner/NOTICE)。

再发布前请核对 GPL-3.0 和 AGPL-3.0 第 13 条及第三方品牌图标的许可。
