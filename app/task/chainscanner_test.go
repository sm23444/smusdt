package task

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/btcsuite/btcd/btcutil/base58"
	"smusdt/app/conf"
	"smusdt/app/model"
)

func TestChainScannerNetworkSafetySettings(t *testing.T) {
	if got := chainScannerConfirmations(conf.Ethereum); got != 12 {
		t.Fatalf("Ethereum confirmations = %d, want 12", got)
	}
	if got := chainScannerConfirmations(conf.Tron); got != 20 {
		t.Fatalf("Tron confirmations = %d, want 20", got)
	}
	if got := chainScannerConfirmations(conf.Solana); got != 1 {
		t.Fatalf("Solana confirmations = %d, want 1", got)
	}
}

func TestScannerRegistryOnlyManagesPaymentNetworks(t *testing.T) {
	s := testScannerService(t)
	ctx := t.Context()
	configs := make([]ChainScanner.Network, 0, len(supportedScannerNetworks))
	for _, n := range supportedScannerNetworks {
		configs = append(configs, chainScannerNetworkConfig(n))
	}
	registry, err := ChainScanner.NewScopedNodeRegistry(ctx, s.store, configs)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := registry.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, n := range rows {
		if _, ok := modelNetworkForScannerName(n.Network); !ok {
			t.Fatal("unexpected network", n.Network)
		}
		seen[n.Network] = true
	}
	if len(seen) != 9 {
		t.Fatal(seen)
	}
}

func TestParseChainScannerEVMNativeValue(t *testing.T) {
	activity := testEVMPayment(time.Unix(1, 0), 12)
	var raw map[string]any
	if err := json.Unmarshal(activity.Data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["transaction"].(map[string]any)["value"] = "0x3e8"
	raw["receipt"].(map[string]any)["logs"] = []any{}
	activity.Data, _ = json.Marshal(raw)
	got := parseChainScannerEVM(activity, conf.Ethereum, time.Unix(1, 0))
	if len(got) != 1 || got[0].Amount.String() != "0.000000000000001" {
		t.Fatalf("native transfer parse = %#v", got)
	}
}

func TestParseChainScannerTronTokenLogValidatesTopics(t *testing.T) {
	contract := base58.Decode(model.GetTradeContract(model.UsdtTrc20))
	if len(contract) != 25 || contract[0] != 0x41 {
		t.Fatalf("unexpected USDT TRC20 address encoding")
	}
	contractHex := hex.EncodeToString(contract[:21])
	logAddress := strings.TrimPrefix(contractHex, "41")
	activity := ChainScanner.Activity{
		Network: "tron",
		TxID:    strings.Repeat("a", 64),
		Data:    json.RawMessage(fmt.Sprintf(`{"transaction":{"raw_data":{"contract":[]}},"receipt":{"result":"SUCCESS","log":[{"address":"%s","topics":["%s","0x0000000000000000000000001111111111111111111111111111111111111111","0x0000000000000000000000002222222222222222222222222222222222222222"],"data":"0xf4240"}]}}`, logAddress, evmTransferEvent)),
	}
	got := parseChainScannerTron(activity, time.Unix(1, 0))
	if len(got) != 1 || got[0].TradeType != model.UsdtTrc20 || got[0].Amount.String() != "1" {
		t.Fatalf("TRC20 transfer parse = %#v", got)
	}

	activity.Data = json.RawMessage(fmt.Sprintf(`{"transaction":{"raw_data":{"contract":[]}},"receipt":{"result":"SUCCESS","log":[{"address":"%s","topics":["%s","0x1","0x2"],"data":"0xf4240"}]}}`, logAddress, evmTransferEvent))
	if got := parseChainScannerTron(activity, time.Unix(1, 0)); len(got) != 0 {
		t.Fatalf("malformed topics produced transfers: %#v", got)
	}
}

func TestScannerCatalogNetworkNames(t *testing.T) {
	for _, network := range supportedScannerNetworks {
		t.Run(network.Scanner, func(t *testing.T) {
			cfg := chainScannerNetworkConfig(network)
			got, ok := ChainScannerNetworkName(model.Network(network.Scanner))
			if !ok || got != cfg.Name {
				t.Fatal("admin mapping", got)
			}
			if m, ok := modelNetworkForScannerName(cfg.Name); !ok || m != network.Model || len(model.GetNetworkTrades(m)) == 0 {
				t.Fatal("missing trades", m)
			}
			if cfg.Confirmations <= 0 || cfg.Lookback != 0 {
				t.Fatal(cfg)
			}
			if ChainScanner.IsEVM(cfg.Name) {
				a := testEVMPayment(time.Now(), cfg.Confirmations-1)
				a.Network = cfg.Name
				if _, err := manualChainScannerActivity(network.Model, a.TxID, a.TxID, a.Data); err != errInsufficientDepth {
					t.Fatal("manual depth", err)
				}
				if err := processChainScannerActivity(a); err != errInsufficientDepth {
					t.Fatal("automatic depth", err)
				}
				a = testEVMPayment(time.Now(), cfg.Confirmations)
				if _, err := manualChainScannerActivity(network.Model, a.TxID, a.TxID, a.Data); err != nil {
					t.Fatal("valid depth", err)
				}
			}
		})
	}
	if _, ok := scannerNameForModelNetwork(conf.Binance); ok {
		t.Fatal("exchange treated as BSC")
	}
}

func TestScannerRejectsInvalidEVMReceipt(t *testing.T) {
	for _, field := range []string{"transactionHash", "blockHash", "blockNumber", "status", "logs", "removed", "unknown contract", "log hash", "log block", "empty data", "short topic", "bad padding", "different height", "wrong id"} {
		t.Run(field, func(t *testing.T) {
			a := testEVMPayment(time.Now(), 12)
			var body map[string]any
			if err := json.Unmarshal(a.Data, &body); err != nil {
				t.Fatal(err)
			}
			receipt := body["receipt"].(map[string]any)
			log := receipt["logs"].([]any)[0].(map[string]any)
			switch field {
			case "status":
				receipt["status"] = "0x0"
			case "logs":
				delete(receipt, "logs")
			case "removed":
				log["removed"] = true
			case "unknown contract":
				log["address"] = "0x" + strings.Repeat("f", 40)
			case "log hash":
				log["transactionHash"] = "wrong"
			case "log block":
				log["blockHash"] = "wrong"
			case "empty data":
				log["data"] = "0x"
			case "short topic":
				log["topics"].([]any)[2] = "0x00"
			case "bad padding":
				log["topics"].([]any)[2] = "0x" + strings.Repeat("1", 64)
			case "different height":
				a.Height++
			case "wrong id":
				a.TxID = "wrong"
			default:
				receipt[field] = "wrong"
			}
			a.Data, _ = json.Marshal(body)
			if items := parseChainScannerEVM(a, conf.Ethereum, time.Now()); len(items) != 0 {
				t.Fatal("unexpected transfer", items)
			}
		})
	}
}

func TestRevertedEVMLookupProducesNoTransfer(t *testing.T) {
	a := testEVMPayment(time.Now(), 12)
	var body map[string]any
	if err := json.Unmarshal(a.Data, &body); err != nil {
		t.Fatal(err)
	}
	receipt := body["receipt"].(map[string]any)
	receipt["status"] = "0x0"
	receipt["logs"] = []any{}
	raw, _ := json.Marshal(body)
	verified, err := manualChainScannerActivity(conf.Ethereum, a.TxID, a.TxID, raw)
	if err != nil {
		t.Fatal(err)
	}
	if transfers, err := parseChainScannerActivity(verified); err != nil || len(transfers) != 0 {
		t.Fatal("reverted lookup created payment", err)
	}
}
