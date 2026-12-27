package task

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"smusdt/app/conf"
	"smusdt/app/model"
)

type expirySource struct {
	head, highest int64
	headCalls     int
	payment       ChainScanner.Activity
}

func (s *expirySource) Head(context.Context) (int64, error) {
	s.headCalls++
	return s.head, nil
}

func (s *expirySource) Read(_ context.Context, from, to int64) (int64, []ChainScanner.Activity, error) {
	s.highest = max(s.highest, to)
	if s.payment.Height >= from && s.payment.Height <= to {
		return to, []ChainScanner.Activity{s.payment}, nil
	}
	// Time evidence before the order bounds the historical scan.
	return to, []ChainScanner.Activity{{Height: from, TimeMS: 1}}, nil
}

func (*expirySource) Close() {}

func (s *expirySource) scan(t *testing.T, store *ChainScanner.Store, cfg ChainScanner.Network) {
	t.Helper()
	for range 10 {
		more, err := store.Step(t.Context(), cfg, s)
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
	t.Fatal("scan did not settle")
}

func TestScannerLastOrderDrainsToConfirmedBoundary(t *testing.T) {
	for _, end := range []string{"expired", "past deadline before status update", "paid"} {
		t.Run(end, func(t *testing.T) {
			initTaskTestEnv(t, nil)
			ctx := t.Context()
			s := testScannerService(t)
			old := scannerService
			scannerService = s
			t.Cleanup(func() { scannerService = old })
			cfg := chainScannerNetworkConfig(scannerNetwork{Model: conf.Arbitrum, Scanner: "arbitrum"})
			src := &expirySource{head: 100}
			ChainScanner.ConfigureNetworks(s.store, map[string]ChainScanner.Network{cfg.Name: cfg}, func(ctx context.Context, _ string) (int64, error) {
				return src.Head(ctx)
			})
			order := createTestOrder(t, newManualPaymentTestOrder("arb", model.UsdtArbitrum), time.Now().Add(-time.Minute))
			check := func(want string) {
				t.Helper()
				if err := s.reconcile(ctx); err != nil {
					t.Fatal(err)
				}
				rows, err := ChainScannerProgress(ctx)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := json.Marshal(rows)
				var status []struct{ Status string }
				if err != nil || json.Unmarshal(raw, &status) != nil || len(status) != 1 || status[0].Status != want {
					t.Fatalf("progress %s, want %s", raw, want)
				}
			}
			check("warming")
			src.head = 125
			s.store.RecordScanHead(ctx, cfg.Name, 106, time.Now())
			src.scan(t, s.store, cfg)
			check("ok")
			status := model.OrderStatusExpired
			if end == "paid" {
				status = model.OrderStatusSuccess
			} else if end == "past deadline before status update" {
				status = model.OrderStatusWaiting
			}
			// Exercise an expiry exactly on the previous sync boundary.
			expiry := s.lastSync
			if err := model.Db.Model(&order).Updates(map[string]any{"expired_at": expiry, "status": status}).Error; err != nil {
				t.Fatal(err)
			}
			check("draining")
			if status != model.OrderStatusSuccess {
				if cursor, ok, err := model.LoadScanCursor(s.expiryCursorKey(cfg.Name)); err != nil || !ok || cursor != expiry.UnixNano() {
					t.Fatalf("expiry %v not persisted: %v %v %v", expiry, cursor, ok, err)
				}
			}
			src.head = 125 + cfg.Confirmations - 2
			src.scan(t, s.store, cfg)
			if src.highest != 124 || !s.store.Draining(cfg.Name) {
				t.Fatal("stopped before final confirmation or scanned an unconfirmed block", src.highest)
			}
			check("draining")
			src.head = 200
			src.scan(t, s.store, cfg)
			before := src.headCalls
			for range 3 {
				check("idle")
				src.scan(t, s.store, cfg)
			}
			if src.highest != 125 || src.headCalls != before {
				t.Fatal("kept following the tip after the last order", src.highest, src.headCalls, before)
			}
		})
	}
}

func TestScannerSharedAddressKeepsLiveOrder(t *testing.T) {
	initTaskTestEnv(t, nil)
	s := testScannerService(t)
	ctx := t.Context()
	const name = "ethereum"
	ChainScanner.ConfigureNetworks(s.store, map[string]ChainScanner.Network{name: {Name: name}}, func(context.Context, string) (int64, error) {
		return 100, nil
	})
	now := time.Now()
	expired := newManualPaymentTestOrder("old", model.UsdtErc20)
	expired.Status, expired.ExpiredAt = model.OrderStatusExpired, now.Add(-time.Minute)
	createTestOrder(t, expired, now.Add(-20*time.Minute))
	live := newManualPaymentTestOrder("live", model.UsdcErc20)
	live.ID, live.Status = 0, model.OrderStatusConfirming
	live = createTestOrder(t, live, now.Add(-time.Minute))
	for range 2 {
		if err := s.reconcile(ctx); err != nil || !s.store.Watching(name) || s.store.Draining(name) {
			t.Fatal("expired order interrupted a shared watch", err)
		}
	}
	if err := live.SetSuccess(); err != nil {
		t.Fatal(err)
	}
	if err := s.reconcile(ctx); err != nil || !s.store.Draining(name) {
		t.Fatal("last live order did not release the address", err)
	}
}

func TestScannerExpiryWindowAndRetryIsolation(t *testing.T) {
	initTaskTestEnv(t, map[model.ConfKey]string{model.PaymentLookbackHour: "1"})
	ctx := t.Context()
	s := testScannerService(t)
	now := time.Now()
	for _, tc := range []struct {
		trade model.TradeType
		age   time.Duration
	}{
		{model.UsdtErc20, 30 * time.Minute},
		{model.UsdtArbitrum, 10 * time.Minute},
		{model.UsdtPolygon, 2 * time.Hour},
		{model.UsdtBinance, 5 * time.Minute},
	} {
		order := newManualPaymentTestOrder(string(tc.trade), tc.trade)
		order.ID, order.Status, order.ExpiredAt = 0, model.OrderStatusExpired, now.Add(-tc.age)
		createTestOrder(t, order, order.ExpiredAt.Add(-time.Minute))
	}
	cfg := map[string]ChainScanner.Network{}
	for _, network := range []string{"ethereum", "arbitrum", "polygon", "binance"} {
		cfg[network] = ChainScanner.Network{Name: network}
	}
	offline := true
	ChainScanner.ConfigureNetworks(s.store, cfg, func(_ context.Context, network string) (int64, error) {
		if network == "arbitrum" && offline {
			return 0, errors.New("offline")
		}
		return 100, nil
	})
	for range 2 {
		if err := s.reconcile(ctx); err == nil {
			t.Fatal("missing retry for unavailable network")
		}
	}
	if !s.store.Draining("ethereum") || s.store.Watching("polygon") || s.store.Watching("binance") {
		t.Fatal("unrelated outage delayed retirement or activated an ineligible order")
	}
	src := &expirySource{head: 200}
	src.scan(t, s.store, cfg["ethereum"])
	offline = false
	if err := s.reconcile(ctx); err != nil || !s.store.Draining("arbitrum") || s.store.Watching("ethereum") {
		t.Fatal("retry missed pending recovery or restarted the healthy network", err)
	}
}

func TestScannerExpiredRecoverySurvivesRestart(t *testing.T) {
	for _, paid := range []bool{true, false} {
		name := "on time"
		if !paid {
			name = "after expiry"
		}
		t.Run(name, func(t *testing.T) {
			initTaskTestEnv(t, nil)
			ctx := t.Context()
			at := time.Now().Truncate(time.Second).Add(-10 * time.Minute)
			order := newManualPaymentTestOrder("offline", model.UsdtErc20)
			order.Status, order.ExpiredAt = model.OrderStatusExpired, at
			order = createTestOrder(t, order, at.Add(-20*time.Minute))
			cfg := chainScannerNetworkConfig(scannerNetwork{Model: conf.Ethereum, Scanner: "ethereum"})
			paymentTime := at.Add(-time.Second)
			if !paid {
				paymentTime = at.Add(time.Second)
			}
			src := &expirySource{head: 105, payment: testEVMPayment(paymentTime, cfg.Confirmations)}
			path := filepath.Join(t.TempDir(), "scanner.sqlite")
			calls := 0
			open := func() *chainScannerService {
				store, err := ChainScanner.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				ChainScanner.ConfigureNetworks(store, map[string]ChainScanner.Network{cfg.Name: cfg}, func(context.Context, string) (int64, error) {
					calls++
					if calls == 1 {
						return 0, errors.New("offline")
					}
					return src.head, nil
				})
				return &chainScannerService{store: store, storeID: "same-db", consumer: chainScannerConsumer}
			}
			s := open()
			defer func() { s.store.Close() }()
			restart := func() {
				t.Helper()
				if err := s.store.Close(); err != nil {
					t.Fatal(err)
				}
				s = open()
				if err := s.reconcile(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.reconcile(ctx); err == nil || s.store.Watching(cfg.Name) {
				t.Fatal("unavailable head was not retried")
			}
			if err := s.reconcile(ctx); err != nil || !s.store.Draining(cfg.Name) {
				t.Fatal("missing bounded recovery after node came back", err)
			}
			before := calls
			restart()
			if !s.store.Draining(cfg.Name) || calls != before {
				t.Fatal("restart reopened an unfinished drain")
			}
			src.head = 200
			src.scan(t, s.store, cfg)
			d, err := s.store.PendingNetwork(ctx, s.consumer, cfg.Name, 0)
			if err != nil || d == nil || src.highest != 105 || s.store.Watching(cfg.Name) {
				t.Fatal("missing final delivery or unbounded recovery", err, src.highest)
			}
			if err := s.processDelivery(ctx, d); err != nil {
				t.Fatal(err)
			}
			want := model.OrderStatusExpired
			if paid {
				want = model.OrderStatusSuccess
				waitOrderNotifyAttempt(t, order.TradeId)
			}
			if got := getTestOrder(t, order.TradeId); got.Status != want {
				t.Fatal("wrong payment outcome", got.Status)
			}
			restart()
			if calls != before || s.store.Watching(cfg.Name) {
				t.Fatal("restart replayed an already covered expiry")
			}
		})
	}
}
