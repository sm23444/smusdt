package model

import (
	"testing"

	"smusdt/app/model/migration"
)

func TestWalletMigrationPreservesPaymentSettings(t *testing.T) {
	db := newExchangeReselectionTestDB(t)
	for _, stmt := range []string{
		"ALTER TABLE sm_wallet ADD COLUMN other_notify INTEGER NOT NULL DEFAULT 0",
		"CREATE TABLE sm_notify (id INTEGER PRIMARY KEY, txid TEXT NOT NULL UNIQUE)",
		"INSERT INTO sm_notify (txid) VALUES ('already-seen')",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	w := Wallet{Name: "收款", Address: "12345", MatchAddr: "12345", TradeType: string(UsdtBinance), Remark: "保留"}
	if err := db.Create(&w).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE sm_wallet SET status = 0, other_notify = 1 WHERE id = ?", w.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]Conf{
		{K: "monitor_min_amount", V: "1"},
		{K: PaymentMinAmount, V: "2"},
		{K: NotifierChannel, V: "telegram"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migration.Run(db, []any{&Wallet{}, &Conf{}}); err != nil {
			t.Fatal(err)
		}
		if db.Migrator().HasTable("sm_notify") || db.Migrator().HasColumn("sm_wallet", "other_notify") || GetK("monitor_min_amount") != "" {
			t.Fatal("obsolete wallet notification data remains")
		}
		if GetK(PaymentMinAmount) != "2" || GetK(NotifierChannel) != "telegram" {
			t.Fatal("unrelated settings changed")
		}
		var got Wallet
		if err := db.First(&got, w.ID).Error; err != nil || got.Status != 0 || got.Name != w.Name || got.Address != w.Address ||
			got.MatchAddr != w.MatchAddr || got.TradeType != w.TradeType || got.Remark != w.Remark {
			t.Fatalf("wallet changed: %+v, %v", got, err)
		}
	}
}

func TestMigrationRemovesMQTTConfig(t *testing.T) {
	db := newExchangeReselectionTestDB(t)
	if err := db.Create(&[]Conf{
		{K: "mqtt_host", V: "broker.invalid"},
		{K: "mqtt_port", V: "1883"},
		{K: "mqtt_user", V: "user"},
		{K: "mqtt_pass", V: "old-value"},
		{K: "mqtt_publish_qos", V: "1"},
		{K: "mqtt_topic_prefix", V: "smusdt"},
		{K: "mqtt_networks", V: "tron,solana"},
		{K: NotifierParams, V: "keep"},
		{K: PaymentLookbackHour, V: "6"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migration.Run(db, []any{&Conf{}}); err != nil {
			t.Fatal(err)
		}
		FillDefaultConf()
		var count int64
		if err := db.Model(&Conf{}).Where("k LIKE ?", "mqtt%").Count(&count).Error; err != nil || count != 0 {
			t.Fatal("obsolete configuration remains", count, err)
		}
		if GetK(NotifierParams) != "keep" || GetK(PaymentLookbackHour) != "6" {
			t.Fatal("notification or lookback settings changed")
		}
	}
}
