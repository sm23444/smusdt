package task

import (
	"smusdt/app/model"
	"testing"
	"time"
)

func TestSolanaConfirmationRequiresFinalizedStatus(t *testing.T) {
	initTaskTestEnv(t, nil)
	at := time.Now().Truncate(time.Second)
	order := newManualPaymentTestOrder("solana-confirm", model.UsdtSolana)
	order.ID, order.Address, order.MatchAddress = 0, scanSolOwner, scanSolOwner
	order = createTestOrder(t, order, at.Add(-time.Minute))
	e := parsedSolanaActivity(order.TradeType, at, false, false)
	e.Confirmations = 0
	if err := processChainScannerActivity(e); err == nil || getTestOrder(t, order.TradeId).Status != model.OrderStatusWaiting {
		t.Fatalf("unconfirmed transfer: %v", err)
	}
	e.Confirmations = 1
	if err := processChainScannerActivity(e); err != nil || getTestOrder(t, order.TradeId).Status != model.OrderStatusSuccess {
		t.Fatalf("finalized transfer: %v", err)
	}
	waitOrderNotifyAttempt(t, order.TradeId)
}
