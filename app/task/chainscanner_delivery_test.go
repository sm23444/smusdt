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
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/btcsuite/btcd/btcutil/base58"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"smusdt/app/conf"
	"smusdt/app/model"
)

const scanSolOwner = "F7p3dFrjRTbtRp8FRF6qHLomXbKRBzpvBLjtQcfcgmNe"
const scanSolSignature = "DohbsAfxAerDTAX9XS1b9jXY5XYMXQsCnyY3qu42eEEcTeJ6UzMbFs3JTdY14QgNKQPdy6yezdgbqLbnRVj6YB6"

func parsedSolanaActivity(trade model.TradeType, at time.Time, inner, failed bool) ChainScanner.Activity {
	mint := model.GetTradeContract(trade)
	source, destination := base58.Encode([]byte(strings.Repeat("s", 32))), base58.Encode([]byte(strings.Repeat("d", 32)))
	sender := base58.Encode([]byte(strings.Repeat("f", 32)))
	keys := fmt.Sprintf("[{\"pubkey\":%q,\"signer\":false,\"source\":\"transaction\",\"writable\":true},{\"pubkey\":%q,\"signer\":false,\"source\":\"lookupTable\",\"writable\":true}]", source, destination)
	balances := fmt.Sprintf("[{\"accountIndex\":0,\"mint\":%q,\"owner\":%q,\"programId\":%q},{\"accountIndex\":1,\"mint\":%q,\"owner\":%q,\"programId\":%q}]", mint, sender, conf.SolSplToken, mint, scanSolOwner, conf.SolSplToken)
	instruction := fmt.Sprintf("{\"program\":\"spl-token\",\"programId\":%q,\"parsed\":{\"type\":\"transfer\",\"info\":{\"source\":%q,\"destination\":%q,\"authority\":%q,\"amount\":\"10000000\"}}}", conf.SolSplToken, source, destination, sender)
	outer, inside := "["+instruction+"]", "[]"
	if inner {
		instruction = fmt.Sprintf("{\"program\":\"spl-token\",\"programId\":%q,\"parsed\":{\"type\":\"transferChecked\",\"info\":{\"source\":%q,\"destination\":%q,\"mint\":%q,\"tokenAmount\":{\"amount\":\"10000000\",\"decimals\":6}}}}", conf.SolSplToken, source, destination, mint)
		outer, inside = "[]", "[{\"index\":0,\"instructions\":["+instruction+"]}]"
	}
	txError := "null"
	if failed {
		txError = "{\"InstructionError\":[0,\"InvalidAccountData\"]}"
	}
	raw := fmt.Sprintf("{\"slot\":42,\"blockTime\":%d,\"transaction\":{\"signatures\":[%q],\"message\":{\"accountKeys\":%s,\"instructions\":%s}},\"meta\":{\"err\":%s,\"preTokenBalances\":%s,\"postTokenBalances\":%s,\"innerInstructions\":%s}}", at.Unix(), scanSolSignature, keys, outer, txError, balances, balances, inside)
	return ChainScanner.Activity{Network: "solana", Height: 42, TxID: scanSolSignature, TimeMS: at.UnixMilli(), Confirmations: 1, Addresses: []string{scanSolOwner}, Data: json.RawMessage(raw)}
}

func TestChainScannerParsedSolanaTransfers(t *testing.T) {
	for _, tc := range []struct {
		trade         model.TradeType
		inner, failed bool
	}{
		{model.UsdtSolana, false, false},
		{model.UsdcSolana, true, false},
		{model.UsdtSolana, false, true},
	} {
		at := time.Now().Truncate(time.Second)
		got, err := parseChainScannerActivity(parsedSolanaActivity(tc.trade, at, tc.inner, tc.failed))
		if err != nil {
			t.Fatal(err)
		}
		if tc.failed {
			if len(got) != 0 {
				t.Fatal("failed transaction produced transfers")
			}
		} else if len(got) != 1 || got[0].TradeType != tc.trade || got[0].RecvAddress != scanSolOwner ||
			got[0].Amount.String() != "10" || !got[0].Timestamp.Equal(at) || !got[0].Final {
			t.Fatalf("parsed %s transfer = %+v", tc.trade, got)
		}
	}
}

type deliveryTestSource struct{ activity ChainScanner.Activity }

func (s deliveryTestSource) Head(context.Context) (int64, error) { return s.activity.Height, nil }
func (s deliveryTestSource) Read(_ context.Context, next, _ int64) (int64, []ChainScanner.Activity, error) {
	return next, []ChainScanner.Activity{s.activity}, nil
}
func (deliveryTestSource) Close() {}

func TestChainScannerDeliveryPersistsUntilOrderCommit(t *testing.T) {
	initTaskTestEnv(t, nil)
	ctx := t.Context()
	at := time.Now().Add(-5 * time.Minute).Truncate(time.Second)
	order := newManualPaymentTestOrder("scanner-paid", model.UsdtSolana)
	order.ID, order.Status = 0, model.OrderStatusExpired
	order.Address, order.MatchAddress = scanSolOwner, scanSolOwner
	order.ExpiredAt = at.Add(time.Minute)
	order = createTestOrder(t, order, at.Add(-time.Minute))
	activity := parsedSolanaActivity(order.TradeType, at, false, false)
	path := filepath.Join(t.TempDir(), "scanner.sqlite")
	open := func() *ChainScanner.Store {
		s, err := ChainScanner.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	store := open()
	defer func() { _ = store.Close() }()
	network := ChainScanner.Network{Name: activity.Network, Confirmations: 1}
	ChainScanner.ConfigureNetworks(store, map[string]ChainScanner.Network{activity.Network: network}, func(context.Context, string) (int64, error) {
		return activity.Height - 1, nil
	})
	if _, err := store.Subscribe(ctx, chainScannerConsumer, []ChainScanner.Watch{{Network: activity.Network, Address: scanSolOwner}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Step(ctx, network, deliveryTestSource{activity}); err != nil {
		t.Fatal(err)
	}
	pending := func() *ChainScanner.Delivery {
		d, err := store.PendingNetwork(ctx, chainScannerConsumer, activity.Network, 0)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	delivery := pending()
	if delivery == nil {
		t.Fatal("event was not stored")
	}
	injected := errors.New("temporary order write failure")
	const callback = "delivery_test:write_failure"
	if err := model.Db.Callback().Update().Before("gorm:update").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == (&model.Order{}).TableName() {
			tx.AddError(injected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	service := chainScannerService{store: store, consumer: chainScannerConsumer}
	err := service.processDelivery(ctx, delivery)
	if removeErr := model.Db.Callback().Update().Remove(callback); removeErr != nil {
		t.Fatal(removeErr)
	}
	if !errors.Is(err, injected) || pending() == nil || getTestOrder(t, order.TradeId).Status != model.OrderStatusExpired {
		t.Fatalf("failed delivery was lost or order changed: %v", err)
	}
	var claims int64
	if err := model.Db.Model(&model.PaymentTransactionClaim{}).Count(&claims).Error; err != nil || claims != 0 {
		t.Fatalf("failed write persisted a claim: %d, %v", claims, err)
	}

	// Commit the payment, then reopen the scanner before the acknowledgement.
	if err := processChainScannerActivity(delivery.Activity); err != nil {
		t.Fatal(err)
	}
	waitOrderNotifyAttempt(t, order.TradeId)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	service.store = store
	replayed := pending()
	if replayed == nil || replayed.ID != delivery.ID {
		t.Fatal("unacknowledged event was not replayed after restart")
	}
	if err := service.processDelivery(ctx, replayed); err != nil || pending() != nil {
		t.Fatalf("replay did not acknowledge: %v", err)
	}
	result := getTestOrder(t, order.TradeId)
	if result.Status != model.OrderStatusSuccess || result.ConfirmedAt == nil || !result.ConfirmedAt.Equal(at) ||
		result.RefBlockNum != 42 || result.RefHash != activity.TxID || result.NotifyNum != 1 {
		t.Fatalf("unexpected order after replay: %+v", result)
	}
	if err := model.Db.Model(&model.PaymentTransactionClaim{}).Count(&claims).Error; err != nil || claims != 1 {
		t.Fatalf("claims after replay: %d, %v", claims, err)
	}
}

func TestManualChainScannerUsesPaymentTimeAndRecoversOldClaims(t *testing.T) {
	initTaskTestEnv(t, nil)
	at := time.Now().Add(-5 * time.Minute).Truncate(time.Second)
	old := scannerService
	t.Cleanup(func() { scannerService = old })
	current := parsedSolanaActivity(model.UsdtSolana, at, false, true)
	scannerService = &chainScannerService{adminHTTP: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("payment_evidence") != "true" {
			t.Error("lookup did not request payment evidence")
		}
		_ = json.NewEncoder(w).Encode(map[string]json.RawMessage{"result": current.Data})
	})}
	makeOrder := func(id string, created time.Time, status int) model.Order {
		o := newManualPaymentTestOrder(id, model.UsdtSolana)
		o.ID, o.Status = 0, status
		o.Address, o.MatchAddress = scanSolOwner, scanSolOwner
		o.ExpiredAt = created.Add(2 * time.Minute)
		return createTestOrder(t, o, created)
	}
	order := makeOrder("old-manual-claim", at.Add(-time.Minute), model.OrderStatusExpired)
	if _, err := SubmitManualPayment(t.Context(), &order, scanSolSignature); !errors.Is(err, ErrManualPaymentMismatch) {
		t.Fatalf("failed transaction: %v", err)
	}
	current = parsedSolanaActivity(model.UsdtSolana, at, false, false)
	tooLate := makeOrder("too-late", at.Add(time.Second), model.OrderStatusExpired)
	if _, err := SubmitManualPayment(t.Context(), &tooLate, scanSolSignature); !errors.Is(err, ErrManualPaymentMismatch) {
		t.Fatalf("out-of-window transaction: %v", err)
	}

	if err := order.MarkConfirming(0, "legacy", scanSolSignature, at.Add(time.Second), decimal.NewFromInt(10)); err != nil {
		t.Fatal(err)
	}
	if err := model.Db.Create(&model.ManualPaymentClaim{Network: conf.Solana, TxHash: scanSolSignature, TradeID: order.TradeId}).Error; err != nil {
		t.Fatal(err)
	}
	result, err := SubmitManualPayment(t.Context(), &order, scanSolSignature)
	if err != nil || result.Status != model.OrderStatusSuccess || order.RefBlockNum != 42 || !order.ConfirmedAt.Equal(at) {
		t.Fatalf("legacy claim was not completed with chain evidence: %+v, %v", result, err)
	}
	waitOrderNotifyAttempt(t, order.TradeId)
	duplicate := makeOrder("duplicate", at.Add(-time.Minute), model.OrderStatusExpired)
	if _, err := SubmitManualPayment(t.Context(), &duplicate, scanSolSignature); !errors.Is(err, ErrManualPaymentTxUsed) {
		t.Fatalf("reused transaction: %v", err)
	}
}
