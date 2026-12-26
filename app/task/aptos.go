package task

import (
	"math/big"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/tidwall/gjson"
	"smusdt/app/conf"
	"smusdt/app/model"
)

type aptEvent struct {
	Action  string
	Amount  decimal.Decimal
	Address string
}

type aptAmount struct {
	Amount string
	Type   model.TradeType
}

func parseAptosTransactions(data gjson.Result) []transfer {
	transfers := make([]transfer, 0)
	for _, trans := range data.Array() {
		if success := trans.Get("success"); success.Type != gjson.True {
			continue
		}
		timestampMicros := trans.Get("timestamp").Int()
		if timestampMicros <= 0 {
			continue
		}
		timestamp := time.Unix(0, timestampMicros*1000)
		version := int(trans.Get("version").Int())
		hash := strings.ToLower(trans.Get("hash").String())
		if version <= 0 || hash == "" {
			continue
		}

		addrOwner := make(map[string]string)
		addrType := make(map[string]model.TradeType)
		amountAddress := map[string]map[aptAmount]string{"deposit": {}, "withdraw": {}}
		events := make([]aptEvent, 0)
		trans.Get("changes").ForEach(func(_, change gjson.Result) bool {
			if change.Get("type").String() != "write_resource" {
				return true
			}
			resource := change.Get("data")
			if resource.Get("type").String() == "0x1::fungible_asset::FungibleStore" {
				store := change.Get("address").String()
				switch resource.Get("data.metadata.inner").String() {
				case conf.UsdtAptos:
					addrType[store] = model.UsdtAptos
				case conf.UsdcAptos:
					addrType[store] = model.UsdcAptos
				}
			}
			if resource.Get("type").String() == "0x1::object::ObjectCore" {
				addrOwner[change.Get("address").String()] = resource.Get("data.owner").String()
			}
			return true
		})
		trans.Get("events").ForEach(func(_, event gjson.Result) bool {
			amountText := event.Get("data.amount").String()
			amount, err := decimal.NewFromString(amountText)
			if err != nil || amount.Sign() <= 0 {
				return true
			}
			store := event.Get("data.store").String()
			tradeType := addrType[store]
			switch event.Get("type").String() {
			case "0x1::fungible_asset::Deposit":
				events = append(events, aptEvent{Amount: amount, Address: store, Action: "deposit"})
				amountAddress["deposit"][aptAmount{Amount: amountText, Type: tradeType}] = store
			case "0x1::fungible_asset::Withdraw":
				events = append(events, aptEvent{Amount: amount, Address: store, Action: "withdraw"})
				amountAddress["withdraw"][aptAmount{Amount: amountText, Type: tradeType}] = store
			}
			return true
		})

		for amountKey, toStore := range amountAddress["deposit"] {
			fromStore, ok := amountAddress["withdraw"][amountKey]
			if !ok || amountKey.Type == "" {
				continue
			}
			rawAmount, ok := new(big.Int).SetString(amountKey.Amount, 10)
			if !ok || rawAmount.Sign() <= 0 {
				continue
			}
			transfers = append(transfers, transfer{
				Network:     conf.Aptos,
				TxHash:      hash,
				Amount:      decimal.NewFromBigInt(rawAmount, model.GetTradeDecimal(amountKey.Type)),
				FromAddress: padAptosAddress(addrOwner[fromStore]),
				RecvAddress: padAptosAddress(addrOwner[toStore]),
				Timestamp:   timestamp,
				TradeType:   amountKey.Type,
				BlockNum:    version,
			})
		}

		for _, tradeType := range []model.TradeType{model.UsdtAptos, model.UsdcAptos} {
			deposits := make([]aptEvent, 0)
			withdraws := make(map[string]aptEvent)
			for _, event := range events {
				if addrType[event.Address] != tradeType {
					continue
				}
				if event.Action == "deposit" {
					deposits = append(deposits, event)
				} else if event.Action == "withdraw" {
					withdraws[event.Amount.String()] = event
				}
			}
			fromByDeposit := make(map[string]string)
			for first := 0; first < len(deposits); first++ {
				for second := first + 1; second < len(deposits); second++ {
					if withdraw, ok := withdraws[deposits[first].Amount.Add(deposits[second].Amount).String()]; ok {
						fromByDeposit[deposits[first].Address] = withdraw.Address
						fromByDeposit[deposits[second].Address] = withdraw.Address
					}
				}
			}
			for _, deposit := range deposits {
				fromStore, ok := fromByDeposit[deposit.Address]
				if !ok {
					continue
				}
				transfers = append(transfers, transfer{
					Network:     conf.Aptos,
					TxHash:      hash,
					Amount:      decimal.NewFromBigInt(deposit.Amount.BigInt(), model.GetTradeDecimal(tradeType)),
					FromAddress: padAptosAddress(addrOwner[fromStore]),
					RecvAddress: padAptosAddress(addrOwner[deposit.Address]),
					Timestamp:   timestamp,
					TradeType:   tradeType,
					BlockNum:    version,
				})
			}
		}
	}
	return transfers
}

func padAptosAddress(addr string) string {
	addr = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(addr), "0x"), "0X")
	if addr == "" || len(addr) > 64 {
		return ""
	}
	addr = strings.Repeat("0", 64-len(addr)) + strings.ToLower(addr)

	return "0x" + addr
}
