package task

import (
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil/base58"
	"github.com/tidwall/gjson"
	"smusdt/app/conf"
	"smusdt/app/model"
)

func TestSolanaTransactionSucceededRejectsMetaError(t *testing.T) {
	if solanaTransactionSucceeded(gjson.Parse(`{"meta":{"err":{"InstructionError":[1,"Custom"]}}}`)) {
		t.Fatal("failed Solana transaction reported success")
	}
	if !solanaTransactionSucceeded(gjson.Parse(`{"meta":{"err":null}}`)) {
		t.Fatal("successful Solana transaction was rejected")
	}
	if solanaTransactionSucceeded(gjson.Parse(`{"meta":{}}`)) {
		t.Fatal("transaction without an explicit meta.err result reported success")
	}
	if transfers := parseSolanaTransaction(
		gjson.Parse(`{"meta":{"err":{"InstructionError":[1,"Custom"]}}}`),
		123,
		time.Unix(1, 0),
	); len(transfers) != 0 {
		t.Fatalf("failed transaction produced %d transfers", len(transfers))
	}
}

func TestSolanaVersionedTransactionUsesWritableBeforeReadonlyALTKeys(t *testing.T) {
	data := make([]byte, 9)
	data[0] = 3
	binary.LittleEndian.PutUint64(data[1:], 1_000_000)

	transaction := gjson.Parse(fmt.Sprintf(`{
		"transaction":{
			"signatures":["signature-1"],
			"message":{
				"accountKeys":["static-signer"],
				"instructions":[{
					"programIdIndex":3,
					"accounts":[1,2,0],
					"data":%q
				}]
			}
		},
		"meta":{
			"err":null,
			"loadedAddresses":{
				"writable":["source-token-account","destination-token-account"],
				"readonly":[%q]
			},
			"postTokenBalances":[
				{"accountIndex":1,"mint":%q,"programId":%q,"owner":"source-owner"},
				{"accountIndex":2,"mint":%q,"programId":%q,"owner":"destination-owner"}
			]
		}
	}`, base58.Encode(data), conf.SolSplToken, conf.UsdtSolana, conf.SolSplToken, conf.UsdtSolana, conf.SolSplToken))

	keys := solanaAccountKeys(transaction)
	wantKeys := []string{"static-signer", "source-token-account", "destination-token-account", conf.SolSplToken}
	if fmt.Sprint(keys) != fmt.Sprint(wantKeys) {
		t.Fatalf("account key order = %v, want %v", keys, wantKeys)
	}

	transfers := parseSolanaTransaction(transaction, 123, time.Unix(456, 0))
	if len(transfers) != 1 {
		t.Fatalf("parsed transfers = %d, want 1", len(transfers))
	}
	got := transfers[0]
	if got.FromAddress != "source-owner" || got.RecvAddress != "destination-owner" || got.Amount.String() != "1" {
		t.Fatalf("parsed transfer = from:%q to:%q amount:%s", got.FromAddress, got.RecvAddress, got.Amount)
	}
	if got.TradeType != model.UsdtSolana || got.TxHash != "signature-1" || got.BlockNum != 123 {
		t.Fatalf("parsed transfer metadata = trade:%s hash:%q block:%d", got.TradeType, got.TxHash, got.BlockNum)
	}
}
