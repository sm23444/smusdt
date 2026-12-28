package task

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/btcsuite/btcd/btcutil/base58"
	"github.com/shopspring/decimal"
	"github.com/tidwall/gjson"
	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/liteclient"
	"github.com/xssnick/tonutils-go/tlb"
	tgo "github.com/xssnick/tonutils-go/ton"
	"github.com/xssnick/tonutils-go/ton/jetton"
	"github.com/xssnick/tonutils-go/tvm/cell"
	"smusdt/app/conf"
	"smusdt/app/log"
	"smusdt/app/model"
)

const chainScannerConsumer = "smusdt"

var errInsufficientDepth = errors.New("ChainScanner 交易确认数不足")

type scannerNetwork struct {
	Model   model.Network
	Scanner string
}

var supportedScannerNetworks = []scannerNetwork{
	{Model: conf.Tron, Scanner: "tron"},
	{Model: conf.Ethereum, Scanner: "ethereum"},
	{Model: conf.Bsc, Scanner: "binance"},
	{Model: conf.Polygon, Scanner: "polygon"},
	{Model: conf.Arbitrum, Scanner: "arbitrum"},
	{Model: conf.Plasma, Scanner: "plasma"},
	{Model: conf.Aptos, Scanner: "aptos"},
	{Model: conf.Solana, Scanner: "solana"},
	{Model: conf.Ton, Scanner: "ton"},
}

type chainScannerService struct {
	store         *ChainScanner.Store
	storeID       string
	lastSync      time.Time
	registry      *ChainScanner.NodeRegistry
	networks      []scannerNetwork
	consumer      string
	consumerToken string
	adminToken    string
	adminHTTP     http.Handler
	nodeTests     nodeTestBatch
	progressMu    sync.Mutex
	progressTick  chan struct{}
	progressDone  bool
	closeOnce     sync.Once
	startedOnce   sync.Once
}

// chainScannerConfirmations delays automatic matching until the scanner has
// observed enough subsequent heights. This replaces the removed UI-level block
// offset with a per-network safety rule owned by the scanner integration.
func chainScannerConfirmations(network model.Network) int64 {
	switch network {
	case conf.Ethereum:
		return 12
	case conf.Bsc:
		return 3
	case conf.Polygon, conf.Arbitrum, conf.Plasma:
		return 20
	case conf.Tron:
		return 20
	default:
		return 1
	}
}

func chainScannerNetworkConfig(network scannerNetwork) ChainScanner.Network {
	return ChainScanner.Network{
		Name:            network.Scanner,
		Confirmations:   chainScannerConfirmations(network.Model),
		IntervalSeconds: 5,
	}
}

var scannerService *chainScannerService

func initChainScanner() error {
	if scannerService != nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	networks := make([]scannerNetwork, 0, len(supportedScannerNetworks))
	configs := make([]ChainScanner.Network, 0, len(supportedScannerNetworks))
	for _, item := range supportedScannerNetworks {
		if len(model.GetNetworkTrades(item.Model)) == 0 || !ChainScanner.Supported(item.Scanner) {
			continue
		}
		config := chainScannerNetworkConfig(item)
		networks = append(networks, item)
		configs = append(configs, config)
	}

	path := strings.TrimSpace(os.Getenv("CHAINSCANNER_DB"))
	if path == "" {
		if model.DatabasePath != "" {
			path = filepath.Join(filepath.Dir(model.DatabasePath), "chainscanner.sqlite")
		} else {
			path = "chainscanner.sqlite"
		}
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("创建 ChainScanner 数据库目录失败：%w", err)
		}
	}
	store, err := ChainScanner.Open(path)
	if err != nil {
		return fmt.Errorf("打开 ChainScanner 数据库失败：%w", err)
	}
	registry, err := ChainScanner.NewScopedNodeRegistry(ctx, store, configs)
	if err != nil {
		_ = store.Close()
		return fmt.Errorf("初始化 ChainScanner 节点失败：%w", err)
	}
	adminToken, err := randomScannerToken()
	if err != nil {
		_ = store.Close()
		return fmt.Errorf("生成 ChainScanner 管理令牌失败：%w", err)
	}
	consumerToken, err := randomScannerToken()
	if err != nil {
		_ = store.Close()
		return fmt.Errorf("生成 ChainScanner 消费令牌失败：%w", err)
	}
	adminHTTP, err := registry.Handler(map[string]string{chainScannerConsumer: consumerToken}, adminToken)
	if err != nil {
		_ = store.Close()
		return fmt.Errorf("初始化 ChainScanner 管理处理器失败：%w", err)
	}

	service := &chainScannerService{
		store:         store,
		registry:      registry,
		networks:      networks,
		consumer:      chainScannerConsumer,
		consumerToken: consumerToken,
		adminToken:    adminToken,
		adminHTTP:     adminHTTP,
	}
	if err := service.migrateLegacyNodes(ctx); err != nil {
		_ = store.Close()
		return err
	}
	scannerService = service
	return nil
}

// ChainScannerLookup reads a transaction through the scanner's managed node
// pool. It is used by manual payment verification so payment recovery follows
// the same node selection and fallback rules as block scanning.
func ChainScannerLookup(ctx context.Context, network model.Network, txID string) (json.RawMessage, error) {
	if scannerService == nil {
		return nil, errors.New("ChainScanner 未初始化")
	}
	return scannerService.lookup(ctx, network, txID, true)
}

func (s *chainScannerService) lookup(ctx context.Context, network model.Network, txID string, manual bool) (json.RawMessage, error) {
	name, ok := scannerNameForModelNetwork(network)
	if !ok || s.adminHTTP == nil {
		return nil, fmt.Errorf("不支持的 ChainScanner 网络：%q", network)
	}
	path := "/v1/transactions/" + url.PathEscape(name) + "/" + url.PathEscape(txID) + "?manual=" + strconv.FormatBool(manual) + "&payment_evidence=true"
	req := httptest.NewRequest(http.MethodGet, "http://chainscanner"+path, nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+s.consumerToken)
	res := httptest.NewRecorder()
	s.adminHTTP.ServeHTTP(res, req)
	if res.Code < 200 || res.Code >= 300 {
		return nil, fmt.Errorf("ChainScanner 交易查询失败：HTTP %d：%s", res.Code, strings.TrimSpace(res.Body.String()))
	}
	var payload struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil || len(payload.Result) == 0 {
		return nil, errors.New("ChainScanner 交易响应无效")
	}
	return payload.Result, nil
}

func randomScannerToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func runChainScanner(ctx context.Context) {
	s := scannerService
	if s == nil {
		return
	}
	defer s.notifyProgress(true)
	s.startedOnce.Do(func() {
		for _, network := range s.networks {
			item := network
			go s.registry.Run(ctx, chainScannerNetworkConfig(item))
			go s.consume(ctx, item)
		}
	})

	if err := s.reconcile(ctx); err != nil && ctx.Err() == nil {
		log.Task.Warn("ChainScanner subscription sync failed:", err)
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.reconcile(ctx); err != nil && ctx.Err() == nil {
				log.Task.Warn("ChainScanner subscription sync failed:", err)
			}
		}
	}
}

// Only the subscription loop advances lastSync. On startup or after a failed
// sync, include missed expirations within the configured recovery window.
func (s *chainScannerService) reconcile(ctx context.Context) error {
	defer s.notifyProgress(false)
	now := time.Now()
	since := now.Add(min(model.GetLookbackHour(), 0))
	if s.lastSync.After(since) && !s.lastSync.After(now) {
		since = s.lastSync
	}
	// Adjacent passes can share a timestamp. Include the boundary and let
	// the durable expiry cursor skip work that was already scheduled.
	var orders []model.Order
	if err := model.Db.WithContext(ctx).
		Select("trade_type, address, match_address, created_at, expired_at, status").
		Where("status IN (?) AND expired_at >= ?", receivableOrderStatuses(), since).
		Find(&orders).Error; err != nil {
		return err
	}
	live := map[ChainScanner.Watch]bool{}
	history := map[ChainScanner.Watch]time.Time{}
	covered := map[string]int64{}
	expirations := map[string]int64{}
	// Keep matching orders even when an operator has disabled or removed the wallet.
	for _, o := range orders {
		trade, ok := model.GetTradeConfig(o.TradeType)
		if !ok || model.IsExchangeTradeType(o.TradeType) {
			continue
		}
		name, ok := scannerNameForModelNetwork(trade.Network)
		addr := strings.TrimSpace(orderMatchAddress(o))
		if !ok || addr == "" {
			continue
		}
		w := ChainScanner.Watch{Network: name, Address: addr}
		if o.ExpiredAt.After(now) {
			if o.Status == model.OrderStatusExpired {
				continue
			}
			live[w] = true
		} else {
			// An expired order can require history, but never a live subscription.
			if _, ok := covered[name]; !ok {
				position, _, err := model.LoadScanCursor(s.expiryCursorKey(name))
				if err != nil {
					return err
				}
				covered[name] = position
			}
			expiry := o.ExpiredAt.UnixNano()
			if expiry <= covered[name] {
				continue
			}
			expirations[name] = max(expirations[name], expiry)
		}
		if o.CreatedAt == nil || o.CreatedAt.Time().IsZero() {
			return errors.New("ChainScanner 订单缺少创建时间")
		}
		if first, exists := history[w]; !exists || first.After(o.CreatedAt.Time()) {
			history[w] = o.CreatedAt.Time()
		}
	}
	result, err := s.store.Reconcile(ctx, s.consumer, slices.Collect(maps.Keys(history)))
	if err != nil {
		return err
	}
	for _, network := range result.RetryNetworks {
		delete(expirations, network)
		for w := range history {
			if w.Network == network {
				delete(history, w)
			}
		}
	}
	if err = s.store.RecoverSince(ctx, s.consumer, history); err != nil {
		return fmt.Errorf("安排历史支付扫描失败：%w", err)
	}
	// RecoverSince has durably reserved any missing ranges. Checkpoint before
	// closing watches so a restart can resume the drain without reopening it.
	for network, expiry := range expirations {
		if err := model.SaveScanCursor(s.expiryCursorKey(network), expiry); err != nil {
			return fmt.Errorf("记录 %s 过期订单补扫进度失败：%w", network, err)
		}
	}
	if len(result.RetryNetworks) == 0 && len(live) < len(history) {
		// Closing fixes the final height. ChainScanner keeps gaps and waits for
		// confirmations through that height, then releases the network.
		result, err = s.store.Reconcile(ctx, s.consumer, slices.Collect(maps.Keys(live)))
		if err != nil {
			return err
		}
	}
	if len(result.RetryNetworks) > 0 {
		return fmt.Errorf("等待节点恢复后重试订阅 %s", strings.Join(result.RetryNetworks, ", "))
	}
	s.lastSync = now
	return nil
}

func (s *chainScannerService) expiryCursorKey(network string) string {
	return "chainscanner:expiry:" + s.storeID + ":" + network
}

func (s *chainScannerService) consume(ctx context.Context, network scannerNetwork) {
	for ctx.Err() == nil {
		delivery, err := s.store.PendingNetwork(ctx, s.consumer, network.Scanner, 2*time.Second)
		if err != nil {
			if ctx.Err() == nil {
				log.Task.Warn("ChainScanner event read failed:", network.Scanner, err)
				time.Sleep(time.Second)
			}
			continue
		}
		if delivery == nil {
			continue
		}
		if err := s.processDelivery(ctx, delivery); err != nil {
			log.Task.Warn("ChainScanner event processing failed:", network.Scanner, delivery.ID, err)
			if retryErr := s.store.RetryLater(ctx, s.consumer, delivery.ID, time.Now().Add(15*time.Second)); retryErr == nil {
				continue
			} else if ctx.Err() == nil {
				log.Task.Warn("ChainScanner event retry failed:", retryErr)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Second):
			}
			continue
		}
	}
}

func (s *chainScannerService) processDelivery(ctx context.Context, delivery *ChainScanner.Delivery) error {
	a := delivery.Activity
	network, ok := modelNetworkForScannerName(a.Network)
	if !ok {
		return errors.New("不支持的扫描器事件")
	}
	// Some EVM routes deliver logs without a receipt. Re-read only watched
	// transactions and old, shallow deliveries using the managed lookup pool.
	if a.Confirmations < chainScannerConfirmations(network) || (ChainScanner.IsEVM(a.Network) && ChainScanner.ValidateEVMActivity(a) != nil) {
		verify, cancel := context.WithTimeout(ctx, manualPaymentTimeout)
		defer cancel()
		raw, err := s.lookup(verify, network, a.TxID, false)
		if err != nil {
			return err
		}
		a, err = manualChainScannerActivity(network, a.TxID, a.TxID, raw)
		if err != nil {
			return err
		}
	}
	if err := processChainScannerActivity(a); err != nil {
		return err
	}
	return s.store.Ack(ctx, s.consumer, delivery.ID)
}

func processChainScannerActivity(activity ChainScanner.Activity) error {
	network, ok := modelNetworkForScannerName(activity.Network)
	if !ok || activity.Confirmations < chainScannerConfirmations(network) {
		return errInsufficientDepth
	}
	transfers, err := parseChainScannerActivity(activity)
	if err != nil || len(transfers) == 0 {
		return err
	}
	orders, err := getReceivableOrders(transfers)
	if err != nil {
		return err
	}
	for _, t := range transfers {
		if !t.Final || !model.IsAmountValid(t.TradeType, t.Amount) {
			continue
		}
		key := t.RecvAddress + string(t.TradeType)
		for i, o := range orders[key] {
			if o.Status == model.OrderStatusConfirming &&
				model.NormalizePaymentTransactionReference(t.Network, o.RefHash) != model.NormalizePaymentTransactionReference(t.Network, t.TxHash) {
				continue
			}
			if !orderTransferMatch(o, t) {
				continue
			}
			if err := o.CompleteChainPayment(t.BlockNum, t.FromAddress, t.TxHash, t.Timestamp, t.Amount); err != nil {
				if errors.Is(err, model.ErrPaymentTransactionAlreadyClaimed) {
					break
				}
				if errors.Is(err, model.ErrOrderNoLongerReceivable) {
					continue
				}
				return err
			}
			orders[key] = append(orders[key][:i], orders[key][i+1:]...)
			notifyOrderSuccess(o)
			break
		}
	}
	return nil
}

func CloseChainScanner() {
	if scannerService == nil {
		return
	}
	scannerService.closeOnce.Do(func() {
		scannerService.nodeTests.stop()
		if err := scannerService.store.Close(); err != nil {
			log.Warn("close ChainScanner database failed:", err)
		}
	})
}

func scannerNameForModelNetwork(network model.Network) (string, bool) {
	for _, item := range supportedScannerNetworks {
		if item.Model == network && ChainScanner.Supported(item.Scanner) {
			return item.Scanner, true
		}
	}
	return "", false
}

func modelNetworkForScannerName(network string) (model.Network, bool) {
	for _, item := range supportedScannerNetworks {
		if item.Scanner == network {
			return item.Model, true
		}
	}
	return "", false
}

func ChainScannerNetworkName(network model.Network) (string, bool) {
	// Node management uses the scanner catalog identifier for BSC. Payment
	// methods still distinguish the Binance exchange from on-chain BSC.
	if network == "binance" {
		network = conf.Bsc
	}
	return scannerNameForModelNetwork(network)
}

func ChainScannerNodes(ctx context.Context, network model.Network) ([]ChainScanner.Node, error) {
	if scannerService == nil {
		return nil, errors.New("ChainScanner 未初始化")
	}
	name, ok := scannerNameForModelNetwork(network)
	if !ok {
		return []ChainScanner.Node{}, nil
	}
	return scannerService.registry.List(ctx, name)
}

func ChainScannerAllNodes(ctx context.Context) ([]ChainScanner.Node, error) {
	if scannerService == nil {
		return nil, errors.New("ChainScanner 未初始化")
	}
	return scannerService.registry.List(ctx, "")
}

func ChainScannerProgress(ctx context.Context) (any, error) {
	if scannerService == nil {
		return nil, errors.New("ChainScanner 未初始化")
	}
	store := scannerService.store
	rows, err := store.ScanProgress(ctx)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		if (row.Status == "ok" || row.Status == "warming") && store.Draining(row.Network) {
			rows[i].Status = "draining"
		}
	}
	return rows, nil
}

// Reuse the subscription cycle. A slow or disconnected admin page never blocks scanning.
func (s *chainScannerService) notifyProgress(done bool) {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	s.progressDone = done
	if s.progressTick != nil {
		close(s.progressTick)
		s.progressTick = nil
	}
}

// When every network is idle, wait for a watch instead of sending empty updates.
func WaitChainScannerProgress(ctx context.Context, idle bool) error {
	s := scannerService
	if s == nil {
		return errors.New("ChainScanner 未初始化")
	}
	timeout := time.NewTimer(20 * time.Second)
	defer timeout.Stop()
	for {
		s.progressMu.Lock()
		if s.progressDone {
			s.progressMu.Unlock()
			return context.Canceled
		}
		if s.progressTick == nil {
			s.progressTick = make(chan struct{})
		}
		tick := s.progressTick
		s.progressMu.Unlock()
		if idle {
			for _, n := range s.networks {
				if s.store.Watching(n.Scanner) {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return nil
		case <-tick:
			if !idle {
				return nil
			}
		}
	}
}

func ChainScannerTestNode(ctx context.Context, id int64) (ChainScanner.Node, error) {
	if scannerService == nil {
		return ChainScanner.Node{}, errors.New("ChainScanner 未初始化")
	}
	return scannerService.registry.Test(ctx, id)
}

func scannerNetworkEnabled(networks []scannerNetwork, name string) bool {
	for _, network := range networks {
		if network.Scanner == name {
			return true
		}
	}
	return false
}

// resolveChainScannerTONJettonWallet derives the USDT Jetton wallet through a
// TON LiteServer already managed by ChainScanner. No legacy global-config URL
// or standalone RPC setting is consulted.
func resolveChainScannerTONJettonWallet(ctx context.Context, owner *address.Address) (*address.Address, error) {
	if owner == nil {
		return nil, errors.New("TON 所有者地址为空")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	nodes, err := ChainScannerNodes(ctx, conf.Ton)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, node := range nodes {
		if node.Protocol != "lite" || !node.Enabled || !strings.HasPrefix(node.URL, "adnl://") {
			continue
		}
		probeCtx, probeCancel := context.WithTimeout(ctx, 8*time.Second)
		pool := liteclient.NewConnectionPool()
		if err := ChainScanner.ConnectTONPeer(probeCtx, pool, node.URL); err != nil {
			probeCancel()
			pool.Stop()
			lastErr = err
			continue
		}
		api := tgo.NewAPIClient(pool, tgo.ProofCheckPolicyFast).WithRetry(2).WithTimeout(15 * time.Second)
		wallet, err := jetton.NewJettonMasterClient(api, address.MustParseAddr(conf.UsdtTon)).GetJettonWallet(probeCtx, owner)
		probeCancel()
		pool.Stop()
		if err == nil {
			return wallet.Address(), nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的 ChainScanner TON LiteServer")
	}
	return nil, lastErr
}

func ChainScannerAddNode(ctx context.Context, options ChainScanner.NodeOptions, fallback bool) (ChainScanner.Node, error) {
	if scannerService == nil {
		return ChainScanner.Node{}, errors.New("ChainScanner 未初始化")
	}
	path := "/v1/admin/nodes"
	if fallback {
		path += "/fallback"
	}
	var node ChainScanner.Node
	err := scannerService.adminRequest(ctx, http.MethodPost, path, options, &node)
	return node, err
}

func ChainScannerDeleteNode(ctx context.Context, id int64) error {
	if scannerService == nil {
		return errors.New("ChainScanner 未初始化")
	}
	return scannerService.registry.Delete(ctx, id)
}

func ChainScannerPatchNode(ctx context.Context, id int64, patch map[string]any) (ChainScanner.Node, error) {
	if scannerService == nil {
		return ChainScanner.Node{}, errors.New("ChainScanner 未初始化")
	}
	var node ChainScanner.Node
	err := scannerService.adminRequest(ctx, http.MethodPatch, "/v1/admin/nodes/"+strconv.FormatInt(id, 10), patch, &node)
	return node, err
}

func (s *chainScannerService) adminRequest(ctx context.Context, method, path string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req := httptest.NewRequest(method, "http://chainscanner"+path, strings.NewReader(string(payload))).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer "+s.adminToken)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	s.adminHTTP.ServeHTTP(res, req)
	if res.Code < 200 || res.Code >= 300 {
		return fmt.Errorf("ChainScanner 管理请求失败：HTTP %d：%s", res.Code, strings.TrimSpace(res.Body.String()))
	}
	if out != nil && res.Body.Len() > 0 {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}

func parseChainScannerActivity(activity ChainScanner.Activity) ([]transfer, error) {
	network, ok := modelNetworkForScannerName(activity.Network)
	if !ok {
		return nil, fmt.Errorf("不支持的 ChainScanner 网络：%q", activity.Network)
	}
	timestamp := time.UnixMilli(activity.TimeMS)
	if activity.TimeMS <= 0 || activity.Height <= 0 || activity.TxID == "" {
		return nil, errors.New("ChainScanner 缺少区块高度、交易标识或时间")
	}
	var transfers []transfer
	switch network {
	case conf.Ethereum, conf.Bsc, conf.Polygon, conf.Arbitrum, conf.Plasma:
		transfers = parseChainScannerEVM(activity, network, timestamp)
	case conf.Tron:
		transfers = parseChainScannerTron(activity, timestamp)
	case conf.Solana:
		transfers = parseSolanaTransaction(gjson.ParseBytes(activity.Data), int(activity.Height), timestamp)
	case conf.Aptos:
		wrapped := append([]byte{'['}, activity.Data...)
		wrapped = append(wrapped, ']')
		transfers = parseAptosTransactions(gjson.ParseBytes(wrapped))
	case conf.Ton:
		var err error
		transfers, err = parseChainScannerTON(activity, timestamp)
		if err != nil {
			return nil, err
		}
	default:
		return nil, nil
	}
	for i := range transfers {
		if transfers[i].TxHash == "" {
			transfers[i].TxHash = activity.TxID
		}
		if transfers[i].BlockNum == 0 {
			transfers[i].BlockNum = int(activity.Height)
		}
		if transfers[i].Timestamp.IsZero() {
			transfers[i].Timestamp = timestamp
		}
		transfers[i].Final = activity.Confirmations >= chainScannerConfirmations(network)
	}
	return transfers, nil
}

func parseChainScannerEVM(activity ChainScanner.Activity, network model.Network, timestamp time.Time) []transfer {
	data := gjson.ParseBytes(activity.Data)
	tx := data.Get("transaction")
	receipt := data.Get("receipt")
	if ChainScanner.ValidateEVMActivity(activity) != nil {
		return nil
	}
	if status, err := parseEVMQuantity(receipt.Get("status").String()); err != nil || status != 1 {
		return nil
	}
	result := make([]transfer, 0)
	if native, ok := nativeTradeType(network); ok {
		value := tx.Get("value").String()
		if value != "" && value != "0x0" && tx.Get("to").String() != "" {
			amount, err := parseHexBigInt(value)
			if err == nil && amount.Sign() > 0 {
				result = append(result, transfer{
					Network: string(network), TxHash: activity.TxID, Amount: decimal.NewFromBigInt(amount, model.GetTradeDecimal(native)),
					FromAddress: strings.ToLower(tx.Get("from").String()), RecvAddress: strings.ToLower(tx.Get("to").String()), Timestamp: timestamp,
					TradeType: native, BlockNum: int(activity.Height), Final: true,
				})
			}
		}
	}
	for _, item := range receipt.Get("logs").Array() {
		if item.Get("removed").Bool() {
			continue
		}
		topics := item.Get("topics").Array()
		if len(topics) != 3 || !strings.EqualFold(topics[0].String(), evmTransferEvent) {
			continue
		}
		tradeType, ok := model.GetNetworkContractTrade(network, item.Get("address").String())
		if !ok {
			continue
		}
		from, err := parseEVMTopicAddress(topics[1].String())
		if err != nil {
			continue
		}
		to, err := parseEVMTopicAddress(topics[2].String())
		if err != nil {
			continue
		}
		amount, err := parseEVMAmount(item.Get("data").String())
		if err != nil || amount.Sign() <= 0 {
			continue
		}
		result = append(result, transfer{
			Network: string(network), TxHash: activity.TxID, Amount: decimal.NewFromBigInt(amount, model.GetTradeDecimal(tradeType)),
			FromAddress: from, RecvAddress: to, Timestamp: timestamp, TradeType: tradeType,
			BlockNum: int(activity.Height), Final: true,
		})
	}
	return result
}

func nativeTradeType(network model.Network) (model.TradeType, bool) {
	switch network {
	case conf.Ethereum:
		return model.EthereumEth, true
	case conf.Bsc:
		return model.BscBnb, true
	default:
		return "", false
	}
}

func parseChainScannerTron(activity ChainScanner.Activity, timestamp time.Time) []transfer {
	data := gjson.ParseBytes(activity.Data)
	tx := data.Get("transaction")
	receipt := data.Get("receipt")
	if !successfulTronActivity(data) {
		return nil
	}
	result := make([]transfer, 0)
	for _, c := range tx.Get("raw_data.contract").Array() {
		if c.Get("type").String() != "TransferContract" {
			continue
		}
		v := c.Get("parameter.value")
		amount := v.Get("amount").Int()
		from := tronHexAddress(v.Get("owner_address").String())
		to := tronHexAddress(v.Get("to_address").String())
		if amount > 0 && from != "" && to != "" {
			result = append(result, transfer{Network: conf.Tron, TxHash: activity.TxID,
				Amount: decimal.NewFromBigInt(decimal.NewFromInt(amount).BigInt(), -6), FromAddress: from,
				RecvAddress: to, Timestamp: timestamp, TradeType: model.TronTrx, BlockNum: int(activity.Height), Final: true})
		}
	}
	for _, item := range receipt.Get("log").Array() {
		address := strings.TrimPrefix(strings.TrimPrefix(item.Get("address").String(), "0x"), "0X")
		if len(address) != 40 {
			continue
		}
		if _, err := hex.DecodeString(address); err != nil {
			continue
		}
		contract := tronHexAddress("41" + address)
		tradeType, ok := model.GetNetworkContractTrade(conf.Tron, contract)
		if !ok {
			continue
		}
		topics := item.Get("topics").Array()
		if len(topics) != 3 || !strings.EqualFold(strings.TrimPrefix(strings.ToLower(topics[0].String()), "0x"), strings.TrimPrefix(evmTransferEvent, "0x")) {
			continue
		}
		from, err := parseTronTopicAddress(topics[1].String())
		if err != nil {
			continue
		}
		to, err := parseTronTopicAddress(topics[2].String())
		if err != nil {
			continue
		}
		rawAmount := strings.TrimPrefix(item.Get("data").String(), "0x")
		amount, ok := new(big.Int).SetString(rawAmount, 16)
		if !ok || amount.Sign() <= 0 || from == "" || to == "" {
			continue
		}
		result = append(result, transfer{Network: conf.Tron, TxHash: activity.TxID,
			Amount: decimal.NewFromBigInt(amount, model.GetTradeDecimal(tradeType)), FromAddress: from,
			RecvAddress: to, Timestamp: timestamp, TradeType: tradeType, BlockNum: int(activity.Height), Final: true})
	}
	return result
}

func parseTronTopicAddress(topic string) (string, error) {
	address, err := parseEVMTopicAddress("0x" + strings.TrimPrefix(strings.ToLower(topic), "0x"))
	if err != nil {
		return "", err
	}
	return tronHexAddress("41" + strings.TrimPrefix(address, "0x")), nil
}

func tronHexAddress(raw string) string {
	b, err := hex.DecodeString(strings.TrimPrefix(raw, "0x"))
	if err != nil {
		return ""
	}
	if len(b) == 20 {
		b = append([]byte{0x41}, b...)
	}
	if len(b) != 21 || b[0] != 0x41 {
		return ""
	}
	return base58.CheckEncode(b[1:], b[0])
}

func parseChainScannerTON(activity ChainScanner.Activity, timestamp time.Time) ([]transfer, error) {
	var data struct {
		Account        string `json:"Account"`
		AccountLower   string `json:"account"`
		BOC            []byte `json:"BOC"`
		TransactionBOC []byte `json:"transaction_boc"`
	}
	if err := json.Unmarshal(activity.Data, &data); err != nil {
		return nil, err
	}
	if data.Account == "" {
		data.Account = data.AccountLower
	}
	if len(data.BOC) == 0 {
		data.BOC = data.TransactionBOC
	}
	if data.Account == "" || len(data.BOC) == 0 {
		return nil, errors.New("TON 事件缺少账户或交易 BOC")
	}
	root, err := cell.FromBOC(data.BOC)
	if err != nil {
		return nil, err
	}
	var transaction tlb.Transaction
	slice, err := root.BeginParse()
	if err != nil {
		return nil, err
	}
	if err := tlb.LoadFromCell(&transaction, slice); err != nil {
		return nil, err
	}
	if hash, err := hex.DecodeString(activity.TxID); err == nil {
		transaction.Hash = hash
	}
	seqno := int(activity.Height)
	result := make([]transfer, 0, 2)
	if item, ok := parseTonTransfer(&transaction, uint32(seqno)); ok {
		item.Timestamp = timestamp
		result = append(result, item)
	}
	account, accountErr := address.ParseAddr(data.Account)
	if accountErr != nil {
		account, accountErr = address.ParseRawAddr(data.Account)
	}
	if accountErr == nil {
		shard := &tgo.BlockIDExt{Workchain: int32(account.Workchain())}
		if item, ok := parseInternalTransfer(shard, &transaction, uint32(seqno)); ok {
			item.Timestamp = timestamp
			result = append(result, item)
		}
	}
	return result, nil
}
