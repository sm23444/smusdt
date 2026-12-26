package task

import (
	"bytes"
	"testing"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/tidwall/gjson"
	"smusdt/app/model"
)

func scanSolanaTestBlock(t *testing.T, block []byte) []transfer {
	t.Helper()

	var result []transfer
	for _, tx := range gjson.GetBytes(block, "result.transactions").Array() {
		items, err := parseChainScannerActivity(ChainScanner.Activity{Network: "solana", Data: []byte(tx.Raw), TimeMS: gjson.GetBytes(block, "result.blockTime").Int() * 1000, Height: int64(solanaFixtureSlot(block)), Confirmations: 1, TxID: tx.Get("transaction.signatures.0").Str})
		if err != nil {
			t.Fatal(err)
		}
		result = append(result, items...)
	}
	return result
}

func TestSolanaTxSucceeded(t *testing.T) {
	tests := []struct {
		name string
		tx   string
		want bool
	}{
		{name: "succeeded", tx: `{"meta":{"err":null}}`, want: true},
		{name: "instruction error", tx: `{"meta":{"err":{"InstructionError":[1,{"Custom":6001}]}}}`},
		{name: "missing err", tx: `{"meta":{}}`},
		{name: "missing meta", tx: `{"meta":null}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := solanaTransactionSucceeded(gjson.Parse(tt.tx)); got != tt.want {
				t.Fatalf("solanaTxSucceeded = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSolanaSlotParseSkipsFailedTransactions(t *testing.T) {
	tests := []struct {
		fixture string
		// 把 meta.err 改为 null 后应解析出的转账数，证明没有转账只是因为交易失败
		transfersIfSucceeded int
	}{
		{fixture: "failed_v1_transfer.json", transfersIfSucceeded: 3},
		{fixture: "failed_v0_inner_transfer.json", transfersIfSucceeded: 1},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			block := readSolanaFixture(t, tt.fixture)
			if got := scanSolanaTestBlock(t, block); len(got) != 0 {
				t.Fatalf("failed transaction produced %d transfers: %+v", len(got), got)
			}

			errRaw := gjson.GetBytes(block, "result.transactions.0.meta.err").Raw
			succeeded := bytes.Replace(block, []byte(`"err":`+errRaw), []byte(`"err":null`), 1)
			if bytes.Equal(succeeded, block) {
				t.Fatalf("fixture has no meta.err to clear")
			}
			if got := scanSolanaTestBlock(t, succeeded); len(got) != tt.transfersIfSucceeded {
				t.Fatalf("transfers = %d, want %d", len(got), tt.transfersIfSucceeded)
			}
		})
	}
}

func TestSolanaSlotParseKeepsSucceededTransactions(t *testing.T) {
	got := scanSolanaTestBlock(t, readSolanaFixture(t, "success_v0_inner_transfer.json"))
	if len(got) != 1 {
		t.Fatalf("transfers = %d, want 1", len(got))
	}

	tr := got[0]
	if tr.TxHash != "DohbsAfxAerDTAX9XS1b9jXY5XYMXQsCnyY3qu42eEEcTeJ6UzMbFs3JTdY14QgNKQPdy6yezdgbqLbnRVj6YB6" ||
		tr.TradeType != model.UsdcSolana ||
		tr.RecvAddress != "F7p3dFrjRTbtRp8FRF6qHLomXbKRBzpvBLjtQcfcgmNe" ||
		tr.Amount.String() != "390.990618" {
		t.Fatalf("unexpected transfer: %+v", tr)
	}
}
