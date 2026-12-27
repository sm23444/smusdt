package task

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"smusdt/app/log"
	"smusdt/app/model"
)

// Ignore the old distribution's public defaults. User settings stay in the
// original store for rollback, but only ChainScanner routes are used at runtime.
var legacyScannerNodes = []struct {
	key                 model.ConfKey
	network, defaultURL string
}{
	{model.RpcEndpointBsc, "binance", "https://binance-smart-chain-public.nodies.app/"},
	{model.RpcEndpointEthereum, "ethereum", "https://ethereum-public.nodies.app/"},
	{model.RpcEndpointPolygon, "polygon", "https://polygon-public.nodies.app/"},
	{model.RpcEndpointArbitrum, "arbitrum", "https://arb1.arbitrum.io/rpc"},
	{model.RpcEndpointPlasma, "plasma", "https://rpc.plasma.to/"},
	{model.RpcEndpointSolana, "solana", "https://solana-rpc.publicnode.com/"},
	{model.RpcEndpointAptos, "aptos", "https://aptos-rest.publicnode.com/"},
	{model.RpcEndpointTron, "tron", "grpc.trongrid.io:50051"},
	{model.RpcGlobalConfigUrlTon, "ton", "https://ton.org/global-config.json"},
}

func (s *chainScannerService) migrateLegacyNodes(ctx context.Context) error {
	const marker model.ConfKey = "chainscanner_import_store"
	var manifest ChainScanner.MigrationManifest
	if err := s.adminRequest(ctx, http.MethodGet, "/v1/admin/migration-manifest", nil, &manifest); err != nil || manifest.StoreID == "" || manifest.Entries == nil {
		return errors.New("读取 ChainScanner 节点迁移清单失败")
	}
	s.storeID = manifest.StoreID
	if model.GetC(marker) == manifest.StoreID {
		return nil
	}
	keys := strings.FieldsFunc(model.GetC(model.RpcEndpointTronGridApiKey), func(c rune) bool { return c == ',' })
	if len(keys) > 1 {
		log.Warn("ChainScanner 每个节点使用一个 API Key，其余 TronGrid 密钥已保留在原配置中")
	}
	for _, item := range legacyScannerNodes {
		raw := strings.TrimSpace(model.GetC(item.key))
		if raw == "" || !scannerNetworkEnabled(s.networks, item.network) {
			continue
		}
		hasKey := item.network == "tron" && len(keys) > 0
		if strings.TrimSuffix(raw, "/") == strings.TrimSuffix(item.defaultURL, "/") && !hasKey {
			continue
		}
		if item.network == "tron" && !strings.Contains(raw, "://") {
			raw = "grpc://" + raw
		}
		if item.network == "aptos" {
			raw = strings.TrimSuffix(strings.TrimSuffix(raw, "/"), "/v1")
		}
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || (item.network == "ton" && u.Scheme != "adnl") {
			log.Warn("旧节点无法直接导入，原配置已保留，请在区块节点中核对网络 ", item.network)
			continue
		}
		opt := ChainScanner.NodeOptions{NodeEndpoint: ChainScanner.NodeEndpoint{Network: item.network, URL: raw}, Weight: 1, Purpose: "general"}
		if hasKey {
			if strings.EqualFold(u.Hostname(), "grpc.trongrid.io") || strings.EqualFold(u.Hostname(), "api.trongrid.io") {
				opt.APIKey = strings.TrimSpace(keys[0])
			} else {
				log.Warn("未向自定义 TRON 主机迁移 TronGrid 密钥，原密钥已保留")
			}
		}
		endpoint, err := opt.ValidatedEndpoint()
		if err != nil || endpoint.Protocol == "ipc" {
			log.Warn("旧节点协议不兼容，原配置已保留，请在区块节点中核对网络 ", item.network)
			continue
		}
		opt.NodeEndpoint = endpoint
		if previous, exists := manifest.Entries[manifest.Key(endpoint)]; exists {
			// Never re-enable deleted nodes or replace existing credentials and preferences.
			if opt.APIKey != "" && previous == manifest.Settings("regular", "general", true, 1, "") {
				rows, err := s.registry.List(ctx, item.network)
				if err != nil {
					return err
				}
				for _, node := range rows {
					if node.Origin == "builtin" && node.NodeEndpoint.Identity() == endpoint.Identity() {
						if err = s.adminRequest(ctx, http.MethodPatch, fmt.Sprintf("/v1/admin/nodes/%d", node.ID), map[string]string{"api_key": opt.APIKey}, nil); err != nil {
							return errors.New("迁移 TronGrid 密钥失败，已保留原配置")
						}
						break
					}
				}
			}
			continue
		}
		if err = s.adminRequest(ctx, http.MethodPost, "/v1/admin/nodes/import?store_id="+url.QueryEscape(manifest.StoreID), opt, nil); err != nil {
			return fmt.Errorf("迁移 %s 节点失败，已保留原配置", item.network)
		}
	}
	return model.SetK(marker, manifest.StoreID)
}
