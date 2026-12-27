package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"smusdt/app/conf"
	"smusdt/app/model"
)

func testScannerService(t *testing.T) *chainScannerService {
	t.Helper()
	store, err := ChainScanner.Open(filepath.Join(t.TempDir(), "scanner.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return &chainScannerService{store: store, consumer: chainScannerConsumer}
}

func TestScannerWatchDemandAndRetry(t *testing.T) {
	initTaskTestEnv(t, nil)
	s := testScannerService(t)
	ctx := t.Context()
	name := "ethereum"
	cfg := chainScannerNetworkConfig(scannerNetwork{Model: conf.Ethereum, Scanner: name})
	attempts := 0
	ChainScanner.ConfigureNetworks(s.store, map[string]ChainScanner.Network{name: cfg}, func(context.Context, string) (int64, error) {
		attempts++
		if attempts == 1 {
			return 0, errors.New("offline")
		}
		return 100, nil
	})
	o := newManualPaymentTestOrder("migrate-open", model.UsdtErc20)
	wallet := model.Wallet{TradeType: string(o.TradeType), Address: o.Address, MatchAddr: o.Address, Status: model.WaStatusEnable}
	if err := model.Db.Create(&wallet).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.reconcile(ctx); err != nil || attempts != 0 || s.store.Watching(name) {
		t.Fatal("idle wallet scanned", err, attempts)
	}
	wallet.SetStatus(model.WaStatusDisable)
	o.ID = 0
	createTestOrder(t, o, time.Now().Add(-time.Minute))
	if err := s.reconcile(ctx); err == nil || !strings.Contains(err.Error(), name) || s.store.Watching(name) {
		t.Fatal("failed subscription hidden", err)
	}
	if err := s.reconcile(ctx); err != nil || attempts != 2 || !s.store.Watching(name) {
		t.Fatal("order not watched", err, attempts)
	}
	if h, err := s.store.Height(ctx, name); err != nil || h >= 100 {
		t.Fatal("no historical work", h, err)
	}
	if err := s.reconcile(ctx); err != nil || attempts != 2 {
		t.Fatal("extra head lookup", err, attempts)
	}
	injected := errors.New("database unavailable")
	const callback = "test:order_query"
	if err := model.Db.Callback().Query().Before("gorm:query").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == (&model.Order{}).TableName() {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	err := s.reconcile(ctx)
	model.Db.Callback().Query().Remove(callback)
	if !errors.Is(err, injected) || !s.store.Watching(name) {
		t.Fatal("order read failure discarded coverage", err)
	}
}

func TestScannerProgressWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		old := scannerService
		s := &chainScannerService{}
		scannerService = s
		defer func() { scannerService = old }()
		wait := func(ctx context.Context, idle bool) <-chan error {
			done := make(chan error, 1)
			go func() { done <- WaitChainScannerProgress(ctx, idle) }()
			synctest.Wait()
			return done
		}
		idle := wait(t.Context(), true)
		active := wait(t.Context(), false)
		second := wait(t.Context(), false)
		s.notifyProgress(false)
		synctest.Wait()
		if len(idle) != 0 || len(active) != 1 || len(second) != 1 || <-active != nil || <-second != nil {
			t.Fatal("only active pages should wake on an idle cycle")
		}
		time.Sleep(20 * time.Second)
		synctest.Wait()
		if len(idle) != 1 || <-idle != nil {
			t.Fatal("idle request did not finish before HTTP timeout")
		}
		ctx, cancel := context.WithCancel(t.Context())
		closed := wait(ctx, true)
		cancel()
		if !errors.Is(<-closed, context.Canceled) {
			t.Fatal("closing the page did not cancel the wait")
		}
		stopping := wait(t.Context(), true)
		s.notifyProgress(true)
		if !errors.Is(<-stopping, context.Canceled) {
			t.Fatal("shutdown did not release the idle request")
		}
	})
}

func TestScannerProgressAfterPaymentReselection(t *testing.T) {
	initTaskTestEnv(t, nil)
	s := testScannerService(t)
	old := scannerService
	scannerService = s
	defer func() { scannerService = old }()
	s.networks = []scannerNetwork{{Model: conf.Plasma, Scanner: "plasma"}, {Model: conf.Ethereum, Scanner: "ethereum"}}
	cfg := make(map[string]ChainScanner.Network)
	for _, n := range s.networks {
		cfg[n.Scanner] = chainScannerNetworkConfig(n)
	}
	ChainScanner.ConfigureNetworks(s.store, cfg, func(context.Context, string) (int64, error) { return 100, nil })
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	wake := make(chan error, 1)
	go func() { wake <- WaitChainScannerProgress(ctx, true) }()
	order := newManualPaymentTestOrder("switch-chain", model.UsdtPlasma)
	order.ID = 0
	order = createTestOrder(t, order, time.Now().Add(-time.Minute))
	if err := s.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-wake; err != nil || !s.store.Watching("plasma") || s.store.Watching("ethereum") {
		t.Fatal("idle page did not pick up the first payment network", err)
	}
	if err := model.Db.Create(&model.Rate{Rate: "7", RawRate: 7, Fiat: string(model.CNY), Crypto: string(model.USDT)}).Error; err != nil {
		t.Fatal(err)
	}
	_, err := model.RebuildOrder(order, model.OrderParams{
		OrderId: order.OrderId, TradeType: model.UsdtErc20, Money: decimal.NewFromInt(70),
		Fiat: order.Fiat, Address: order.Address, Timeout: 1200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := s.store.ScanProgress(ctx)
	if err != nil || len(rows) != 2 || rows[0].Network != "ethereum" || rows[0].Status == "idle" {
		t.Fatal("new network still idle after payment reselection", rows, err)
	}
}

func TestScannerRetiresLegacyWalletWatchWithoutOrders(t *testing.T) {
	initTaskTestEnv(t, nil)
	s := testScannerService(t)
	headReads := 0
	ChainScanner.ConfigureNetworks(s.store, map[string]ChainScanner.Network{"solana": {Name: "solana"}}, func(context.Context, string) (int64, error) {
		headReads++
		return 10, nil
	})
	wallet := model.Wallet{TradeType: string(model.UsdtSolana), Address: scanSolOwner, MatchAddr: scanSolOwner, Status: model.WaStatusEnable}
	if err := model.Db.Create(&wallet).Error; err != nil {
		t.Fatal(err)
	}
	watches := []ChainScanner.Watch{{Network: "solana", Address: wallet.MatchAddr}}
	if _, err := s.store.Subscribe(t.Context(), s.consumer, watches); err != nil || !s.store.Watching("solana") {
		t.Fatal("failed to seed legacy wallet watch", err)
	}
	if err := s.reconcile(t.Context()); err != nil || s.store.Watching("solana") {
		t.Fatal("wallet without orders still watched", err)
	}
	before := headReads
	if err := s.reconcile(t.Context()); err != nil || s.store.Watching("solana") || headReads != before {
		t.Fatal("idle wallet restarted scanning", err, headReads)
	}
}

func TestLegacyNodesImportedOnceAndSecretsPreserved(t *testing.T) {
	initTaskTestEnv(t, nil)
	ctx := t.Context()
	original := scannerService
	scannerService = nil
	t.Cleanup(func() {
		if scannerService != nil {
			scannerService.store.Close()
		}
		scannerService = original
	})
	t.Setenv("CHAINSCANNER_DB", filepath.Join(t.TempDir(), "scanner.sqlite"))
	const custom = "https://custom.invalid/path/project-key?auth=secret"
	for k, v := range map[model.ConfKey]string{model.RpcEndpointPolygon: custom, model.RpcEndpointTron: "grpc.trongrid.io:50051", model.RpcEndpointTronGridApiKey: "first-key,second-key", model.RpcGlobalConfigUrlTon: "https://custom.invalid/global-config.json", model.RpcEndpointAptos: "https://aptos.invalid/v1", model.RpcEndpointSolana: "https://solana-rpc.publicnode.com/"} {
		if err := model.SetK(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := initChainScanner(); err != nil {
		t.Fatal(err)
	}
	s := scannerService
	nodes, err := ChainScannerAllNodes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	var found int
	for _, n := range nodes {
		if n.Origin != "custom" {
			continue
		}
		found++
		switch n.URL {
		case custom:
			id = n.ID
		case "https://aptos.invalid":
		default:
			t.Fatal("unexpected imported endpoint", n.Network)
		}
	}
	if found != 2 || id == 0 || model.GetK(model.RpcEndpointPolygon) != custom || model.GetK(model.RpcEndpointTronGridApiKey) != "first-key,second-key" {
		t.Fatal("settings lost or duplicates", found)
	}
	var manifest ChainScanner.MigrationManifest
	if err := s.adminRequest(ctx, http.MethodGet, "/v1/admin/migration-manifest", nil, &manifest); err != nil {
		t.Fatal(err)
	}
	tr := ChainScanner.NodeEndpoint{Network: "tron", Protocol: "grpc", URL: "grpc://grpc.trongrid.io:50051"}
	if manifest.Entries[manifest.Key(tr)] != manifest.Settings("regular", "general", true, 1, "first-key") {
		t.Fatal("TronGrid key not migrated")
	}
	if err = s.registry.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = s.migrateLegacyNodes(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := s.registry.List(ctx, "polygon")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range rows {
		if n.URL == custom {
			t.Fatal("deleted node restored")
		}
	}
}

func testEVMPayment(at time.Time, depth int64) ChainScanner.Activity {
	hash := "0x" + strings.Repeat("a", 64)
	block := "0x" + strings.Repeat("c", 64)
	from := "0x" + strings.Repeat("2", 40)
	to := "0x" + strings.Repeat("1", 40)
	data, _ := json.Marshal(map[string]any{
		"transaction": map[string]any{"hash": hash, "blockNumber": "0x64", "blockHash": block, "from": from, "to": conf.UsdtErc20, "value": "0x0", "input": "0x"},
		"receipt":     map[string]any{"transactionHash": hash, "blockNumber": "0x64", "blockHash": block, "status": "0x1", "logs": []any{map[string]any{"address": conf.UsdtErc20, "topics": []string{evmTransferEvent, "0x" + strings.Repeat("0", 24) + from[2:], "0x" + strings.Repeat("0", 24) + to[2:]}, "data": fmt.Sprintf("0x%064x", 10000000)}}},
		"block_time":  at.Unix(), "confirmations": depth,
	})
	return ChainScanner.Activity{Network: "ethereum", Height: 100, TxID: hash, TimeMS: at.UnixMilli(), Confirmations: depth, Addresses: []string{to}, Data: data}
}

func TestScannerEVMShallowAndLogOnlyDeliveries(t *testing.T) {
	for _, scenario := range []string{"old delivery", "logs only"} {
		t.Run(scenario, func(t *testing.T) {
			initTaskTestEnv(t, nil)
			ctx := t.Context()
			s := testScannerService(t)
			at := time.Now().Truncate(time.Second)
			order := newManualPaymentTestOrder("recovered", model.UsdtErc20)
			order.ID = 0
			order = createTestOrder(t, order, at.Add(-time.Minute))
			a := testEVMPayment(at, 1)
			cfg := ChainScanner.Network{Name: a.Network, Confirmations: 1}
			ChainScanner.ConfigureNetworks(s.store, map[string]ChainScanner.Network{a.Network: cfg}, func(context.Context, string) (int64, error) { return 99, nil })
			if _, err := s.store.Subscribe(ctx, s.consumer, []ChainScanner.Watch{{Network: a.Network, Address: order.Address}}); err != nil {
				t.Fatal(err)
			}
			if scenario == "logs only" {
				a.Data = []byte(`{"logs":[]}`)
				cfg.Confirmations = 12
			}
			src := evmPaymentSource{a, 99 + cfg.Confirmations}
			if _, err := s.store.Step(ctx, cfg, src); err != nil {
				t.Fatal(err)
			}
			pending := func() *ChainScanner.Delivery {
				d, err := s.store.PendingNetwork(ctx, s.consumer, a.Network, 0)
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
			d := pending()
			if d == nil {
				t.Fatal("no delivery")
			}
			old := scannerService
			scannerService = s
			t.Cleanup(func() { scannerService = old })
			var depth int64
			var invalidReceipt bool
			s.adminHTTP = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if depth == 0 {
					w.WriteHeader(503)
					return
				}
				raw := testEVMPayment(at, depth).Data
				if invalidReceipt {
					var body map[string]any
					json.Unmarshal(raw, &body)
					rec := body["receipt"].(map[string]any)
					rec["status"] = "0x0"
					rec["blockHash"] = "0x" + strings.Repeat("d", 64)
					raw, _ = json.Marshal(body)
				}
				json.NewEncoder(w).Encode(map[string]json.RawMessage{"result": raw})
			})
			if err := s.processDelivery(ctx, d); err == nil || pending() == nil {
				t.Fatal("provider failure lost delivery", err)
			}
			depth = 11
			if err := s.processDelivery(ctx, d); !errors.Is(err, errInsufficientDepth) || pending() == nil {
				t.Fatal("premature ACK", err)
			}
			if _, err := VerifyManualPayment(ctx, &order, a.TxID); !errors.Is(err, errInsufficientDepth) {
				t.Fatal("manual depth bypass", err)
			}
			if getTestOrder(t, order.TradeId).Status != model.OrderStatusWaiting {
				t.Fatal("premature payment")
			}
			depth = 12
			invalidReceipt = true
			if err := s.processDelivery(ctx, d); err == nil || pending() == nil {
				t.Fatal("inconsistent failure evidence lost delivery", err)
			}
			invalidReceipt = false
			if _, err := VerifyManualPayment(ctx, &order, a.TxID); err != nil {
				t.Fatal(err)
			}
			if err := s.processDelivery(ctx, d); err != nil || pending() != nil || getTestOrder(t, order.TradeId).Status != model.OrderStatusSuccess {
				t.Fatal("confirmed payment not committed", err)
			}
			waitOrderNotifyAttempt(t, order.TradeId)
		})
	}
}

type evmPaymentSource struct {
	a    ChainScanner.Activity
	head int64
}

func (s evmPaymentSource) Head(context.Context) (int64, error) { return s.head, nil }
func (s evmPaymentSource) Read(context.Context, int64, int64) (int64, []ChainScanner.Activity, error) {
	return s.a.Height, []ChainScanner.Activity{s.a}, nil
}
func (evmPaymentSource) Close() {}

func TestScannerUnmatchedTransferLeavesOrderUnchanged(t *testing.T) {
	initTaskTestEnv(t, nil)
	at := time.Now().Truncate(time.Second)
	order := newManualPaymentTestOrder("amount-mismatch", model.UsdtErc20)
	order.Amount = "12"
	createTestOrder(t, order, at.Add(-time.Minute))
	if err := processChainScannerActivity(testEVMPayment(at, 12)); err != nil {
		t.Fatal(err)
	}
	got := getTestOrder(t, order.TradeId)
	if got.Status != model.OrderStatusWaiting || got.NotifyNum != 0 || got.RefHash != order.RefHash {
		t.Fatalf("unmatched transfer changed order: %+v", got)
	}
	var claims int64
	if err := model.Db.Model(&model.PaymentTransactionClaim{}).Count(&claims).Error; err != nil || claims != 0 {
		t.Fatalf("unexpected claims for unmatched transfer: %d, %v", claims, err)
	}
}
