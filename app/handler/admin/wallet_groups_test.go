package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/xssnick/tonutils-go/address"
	"gorm.io/gorm"
	applog "smusdt/app/log"
	"smusdt/app/model"
)

const groupEVM = "0xABCDEF1234567890123456789012345678901234"

func walletDB(t *testing.T) *gorm.DB {
	t.Helper()
	if err := applog.Init(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(applog.Close)
	db := newAdminOrderTestDB(t)
	if err := db.AutoMigrate(&model.Wallet{}); err != nil {
		t.Fatal(err)
	}
	return db
}

type walletReply struct {
	Code  int
	Total int
	Data  struct {
		Methods map[string]walletMethod
		Groups  []struct {
			Key      string
			Revision string
			Items    []struct {
				ID                    int64
				Address, Name, Remark string
				Trade                 string `json:"trade_type"`
				Status                uint8
			}
		}
	}
}

func walletCall(t *testing.T, handle gin.HandlerFunc, payload any, want int) walletReply {
	t.Helper()
	buf, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	writer := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(writer)
	c.Request = httptest.NewRequest("POST", "/", bytes.NewReader(buf))
	c.Request.Header.Set("Content-Type", "application/json")
	handle(c)
	var result walletReply
	if err := json.Unmarshal(writer.Body.Bytes(), &result); err != nil || result.Code != want {
		t.Fatalf("want code %d, got %s: %v", want, writer.Body.String(), err)
	}
	return result
}

func TestWalletGroupsPageByOwnerAndPreserveFilteredMethods(t *testing.T) {
	db := walletDB(t)
	lower := strings.ToLower(groupEVM)
	tron := "TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t"
	if err := db.Create(&[]model.Wallet{
		{Address: groupEVM, MatchAddr: lower, TradeType: "usdt.erc20", Name: "A", Remark: "keep"},
		{Address: tron, MatchAddr: tron, TradeType: "tron.trx"},
		{Address: lower, MatchAddr: lower, TradeType: "usdc.bep20", Name: "B"},
		{Address: "12345", MatchAddr: "12345", TradeType: "usdt.binance"},
		{Address: "98765", MatchAddr: "98765", TradeType: "usdt.okx"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	h := Wallet{}
	page := gin.H{"sort": "desc", "page": 1, "size": 1}
	r := walletCall(t, h.Groups, page, 200)
	if r.Total != 2 || len(r.Data.Groups) != 1 || len(r.Data.Methods) != 20 || r.Data.Methods["usdt.bep20"].Family != "evm" {
		t.Fatalf("unexpected first page or methods %+v", r)
	}
	first := r.Data.Groups[0]
	if first.Key != lower || len(first.Items) != 2 || len(first.Revision) != 64 {
		t.Fatalf("group = %+v", first)
	}
	page["page"] = 2
	if next := walletCall(t, h.Groups, page, 200); next.Data.Groups[0].Key != tron {
		t.Fatalf("second page = %+v", next)
	}
	page["page"], page["network"], page["crypto"] = 1, "ethereum", "USDT"
	filtered := walletCall(t, h.Groups, page, 200)
	if filtered.Total != 1 || len(filtered.Data.Groups[0].Items) != 2 || filtered.Data.Groups[0].Revision != first.Revision {
		t.Fatalf("incomplete group: %+v", filtered)
	}
	page["network"] = "bsc"
	if none := walletCall(t, h.Groups, page, 200); none.Total != 0 || len(none.Data.Groups) > 0 {
		t.Fatalf("cross-matched network/asset: %+v", none)
	}

	target := walletTarget{first.Key, first.Revision}
	edit := gin.H{"target": target, "address": groupEVM, "trade_types": []string{"usdc.bep20", "ethereum.eth"}}
	walletCall(t, h.SaveGroup, edit, 200)
	if len(model.GetAvailableWallets(model.UsdtErc20)) != 0 || len(model.GetAvailableWallets(model.UsdcBep20)) != 1 || len(model.GetAvailableWallets(model.EthereumEth)) != 1 {
		t.Fatal("payment method states not applied")
	}
	walletCall(t, h.SaveGroup, edit, 400)
	walletCall(t, h.DeleteGroup, target, 400)
	delete(page, "network")
	delete(page, "crypto")
	saved := walletCall(t, h.Groups, page, 200).Data.Groups[0]
	a, b := saved.Items[0], saved.Items[1]
	if a.ID != first.Items[0].ID || a.Name != "A" || a.Remark != "keep" || a.Status != 0 || b.Name != "B" || b.Status != 1 {
		t.Fatalf("mixed fields changed: %+v", saved.Items)
	}
	edit["target"] = walletTarget{saved.Key, saved.Revision}
	edit["trade_types"] = []string{}
	walletCall(t, h.SaveGroup, edit, 200)
	paused := walletCall(t, h.Groups, page, 200).Data.Groups[0]
	for _, item := range paused.Items {
		if item.Status != 0 {
			t.Fatalf("not paused %+v", item)
		}
	}
	walletCall(t, h.DeleteGroup, walletTarget{paused.Key, paused.Revision}, 200)
	var remaining []model.Wallet
	if err := db.Order("id").Find(&remaining).Error; err != nil || len(remaining) != 3 || remaining[0].Address != tron {
		t.Fatalf("unrelated records changed: %+v, %v", remaining, err)
	}
}

func TestWalletGroupValidationAndRollback(t *testing.T) {
	db := walletDB(t)
	h := Wallet{}
	for _, trades := range [][]string{nil, {}, {"usdt.bep20", "usdt.bep20"}, {"usdt.binance"}, {"usdc.okx"}, {"invalid"}, {"usdt.erc20", "usdt.trc20"}} {
		walletCall(t, h.SaveGroup, gin.H{"trade_types": trades, "address": groupEVM}, 400)
	}
	walletCall(t, h.SaveGroup, gin.H{"address": "T" + strings.Repeat("1", 33), "trade_types": []string{"usdt.trc20"}}, 400)
	req := gin.H{"address": groupEVM, "trade_types": []string{"usdt.erc20", "usdc.bep20", "usdt.plasma"}, "name": "主钱包"}
	if err := db.Exec(`CREATE TRIGGER fail_method BEFORE INSERT ON sm_wallet WHEN NEW.trade_type='usdc.bep20' BEGIN SELECT RAISE(ABORT,'forced failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	walletCall(t, h.SaveGroup, req, 500)
	var total int64
	if err := db.Model(&model.Wallet{}).Count(&total).Error; err != nil || total != 0 {
		t.Fatalf("partial save: %d %v", total, err)
	}
	if err := db.Exec("DROP TRIGGER fail_method").Error; err != nil {
		t.Fatal(err)
	}
	walletCall(t, h.SaveGroup, req, 200)
	walletCall(t, h.SaveGroup, gin.H{"address": strings.ToLower(groupEVM), "trade_types": []string{"usdt.polygon"}}, 400)
	page := gin.H{"sort": "asc", "page": 1, "size": 10}
	group := walletCall(t, h.Groups, page, 200).Data.Groups[0]
	if len(group.Items) != 3 || group.Items[2].Name != "主钱包" {
		t.Fatalf("created %+v", group)
	}
	req["target"] = walletTarget{group.Key, group.Revision}
	req["address"] = "0x" + strings.Repeat("b", 40)
	req["trade_types"] = []string{"usdt.arbitrum"}
	walletCall(t, h.SaveGroup, req, 200)
	got := walletCall(t, h.Groups, page, 200)
	if got.Total != 1 || got.Data.Groups[0].Key != req["address"] || len(got.Data.Groups[0].Items) != 4 {
		t.Fatalf("incomplete address change %+v", got)
	}
}

func TestWalletGroupChainAddresses(t *testing.T) {
	walletDB(t)
	h := Wallet{}
	owner := address.NewAddress(0x51, 0, bytes.Repeat([]byte{1}, 32))
	jetton := address.NewAddress(0x51, 0, bytes.Repeat([]byte{2}, 32))
	model.SetTonJettonWalletResolver(func(context.Context, *address.Address) (*address.Address, error) { return jetton, nil })
	t.Cleanup(func() { model.SetTonJettonWalletResolver(nil) })
	for addr, trades := range map[string][]string{
		owner.String():                                 {"usdt.ton", "ton.gram"},
		"TR7NHqjeKQxGTCi8q8ZY4pL8otSzgjLj6t":           {"usdt.trc20", "tron.trx", "usdc.trc20"},
		strings.Repeat("A", 64):                        {"usdt.aptos", "usdc.aptos"},
		"F7p3dFrjRTbtRp8FRF6qHLomXbKRBzpvBLjtQcfcgmNe": {"usdt.solana", "usdc.solana"},
	} {
		walletCall(t, h.SaveGroup, gin.H{"address": addr, "trade_types": trades}, 200)
	}
	if got := walletCall(t, h.Groups, gin.H{"sort": "desc", "page": 1, "size": 10}, 200); got.Total != 4 {
		t.Fatalf("expected four owners: %+v", got)
	}
	if w := model.GetAvailableWallets(model.UsdtTon)[0]; w.MatchAddr != jetton.String() || w.GetPaymentAddr() != owner.String() {
		t.Fatal("TON owner/jetton mismatch")
	}
	if w := model.GetAvailableWallets(model.UsdtAptos)[0]; w.MatchAddr != "0x"+strings.Repeat("a", 64) {
		t.Fatal("Aptos prefix or case mismatch")
	}
}

func TestExchangeMethodsAreScopedToCurrentAccount(t *testing.T) {
	db := walletDB(t)
	for _, v := range []struct {
		trade model.TradeType
		uid   string
	}{{model.UsdtBinance, "12345"}, {model.UsdcBinance, "12345"}, {model.UsdtOKX, "12345"}, {model.UsdtBinance, "98765"}} {
		if err := model.EnsureExchangeWallet(v.trade, v.uid, "Pay"); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&model.Wallet{}).Where("trade_type = ?", model.UsdcBinance).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	rows, err := exchangeMethods("binance", "12345")
	if err != nil || len(rows) != 2 || rows[0].Crypto != model.USDT || rows[1].Crypto != model.USDC || rows[1].Status != 0 {
		t.Fatalf("exchange settings = %+v, %v", rows, err)
	}
	if reply := walletCall(t, Wallet{}.Groups, gin.H{"page": 1, "size": 10, "sort": "desc"}, 200); reply.Total != 0 || len(reply.Data.Groups) > 0 {
		t.Fatal("exchange UID leaked into the chain wallet list")
	}
}
