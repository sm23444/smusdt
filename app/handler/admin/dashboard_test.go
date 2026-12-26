package admin

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"smusdt/app/model"
)

func TestDashboardGroupsPaidFiatByCrypto(t *testing.T) {
	db := newAdminOrderTestDB(t)
	now := time.Now()
	for _, row := range []struct {
		id            string
		asset         model.Crypto
		amount, money string
		fiat          model.Fiat
		status        int
	}{
		{"first", model.USDT, "10", "70.01", "CNY", model.OrderStatusSuccess},
		{"second", model.USDT, "5", "35.19", "CNY", model.OrderStatusSuccess},
		{"third", model.ETH, "0.01", "200.00", "CNY", model.OrderStatusSuccess},
		{"pending", model.USDT, "40", "280.00", "CNY", model.OrderStatusWaiting},
		{"dollar", model.USDT, "15", "15.00", "USD", model.OrderStatusSuccess},
	} {
		order := model.Order{OrderId: row.id, TradeId: row.id, Fiat: row.fiat, Crypto: row.asset, Amount: row.amount, Money: row.money, Status: row.status, ExpiredAt: now.Add(time.Hour), ConfirmedAt: &now}
		if err := db.Create(&order).Error; err != nil {
			t.Fatal(err)
		}
	}
	result := buildDashboardHome(homeReq{Fiat: "CNY"}, "today", dayStart(now, time.Local), dayEnd(now), time.Local)
	totals := result["gmv_by_crypto"].(map[model.Crypto]decimal.Decimal)
	if len(totals) != 2 || totals[model.USDT].StringFixed(2) != "105.20" || totals[model.ETH].StringFixed(2) != "200.00" {
		t.Fatalf("unexpected fiat totals: %v", totals)
	}
	if result["token_map"].(map[model.Crypto]float64)[model.USDT] != 15 {
		t.Error("USDT unit total changed")
	}
}
