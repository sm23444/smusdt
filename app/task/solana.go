package task

import (
	"encoding/binary"
	"math/big"
	"strconv"
	"time"

	"github.com/btcsuite/btcd/btcutil/base58"
	"github.com/shopspring/decimal"
	"github.com/tidwall/gjson"
	"smusdt/app/conf"
	"smusdt/app/model"
)

type solanaTokenOwner struct {
	TradeType model.TradeType
	Address   string
}

func parseSolanaTransaction(trans gjson.Result, slot int, timestamp time.Time) []transfer {
	if !solanaTransactionSucceeded(trans) {
		return nil
	}

	accountKeys := solanaAccountKeys(trans)

	tokenAccountMap := make(map[string]solanaTokenOwner)
	for _, kind := range []string{"postTokenBalances", "preTokenBalances"} {
		for _, item := range trans.Get("meta." + kind).Array() {
			tradeType, ok := model.GetNetworkContractTrade(conf.Solana, item.Get("mint").String())
			index := item.Get("accountIndex").Int()
			if !ok || item.Get("programId").String() != conf.SolSplToken || index < 0 || index >= int64(len(accountKeys)) {
				continue
			}
			tokenAccountMap[accountKeys[index]] = solanaTokenOwner{
				TradeType: tradeType,
				Address:   item.Get("owner").String(),
			}
		}
	}

	hash := trans.Get("transaction.signatures.0").String()
	var result []transfer
	parse := func(instruction gjson.Result) {
		var item transfer
		if instruction.Get("programId").String() == conf.SolSplToken {
			item = parseSolanaParsedTransfer(instruction, tokenAccountMap)
		} else if idx := instruction.Get("programIdIndex"); idx.Type == gjson.Number &&
			idx.Int() >= 0 && idx.Int() < int64(len(accountKeys)) && accountKeys[idx.Int()] == conf.SolSplToken {
			item = parseSolanaTransfer(instruction, accountKeys, tokenAccountMap)
		}
		if item.FromAddress == "" || item.RecvAddress == "" || item.Amount.Sign() <= 0 {
			return
		}
		item.TxHash = hash
		item.Network = conf.Solana
		item.BlockNum = slot
		item.Timestamp = timestamp
		result = append(result, item)
	}
	for _, instruction := range trans.Get("transaction.message.instructions").Array() {
		parse(instruction)
	}
	for _, inner := range trans.Get("meta.innerInstructions").Array() {
		for _, instruction := range inner.Get("instructions").Array() {
			parse(instruction)
		}
	}
	return result
}

// Versioned Solana transactions index static keys first, then ALT writable and readonly keys.
func solanaAccountKeys(trans gjson.Result) []string {
	keys := make([]string, 0)
	for _, key := range trans.Get("transaction.message.accountKeys").Array() {
		if key.IsObject() {
			keys = append(keys, key.Get("pubkey").String())
		} else {
			keys = append(keys, key.String())
		}
	}
	for _, kind := range []string{"writable", "readonly"} {
		for _, key := range trans.Get("meta.loadedAddresses." + kind).Array() {
			keys = append(keys, key.String())
		}
	}

	return keys
}

func solanaTransactionSucceeded(trans gjson.Result) bool {
	txErr := trans.Get("meta.err")
	return txErr.Exists() && txErr.Type == gjson.Null
}

func parseSolanaParsedTransfer(instruction gjson.Result, owners map[string]solanaTokenOwner) transfer {
	parsed := instruction.Get("parsed")
	info := parsed.Get("info")
	from, fromOK := owners[info.Get("source").String()]
	to, toOK := owners[info.Get("destination").String()]
	if !fromOK || !toOK || from.TradeType != to.TradeType {
		return transfer{}
	}
	amount := info.Get("amount").Str
	switch parsed.Get("type").Str {
	case "transfer":
	case "transferChecked":
		if info.Get("mint").Str != model.GetTradeContract(to.TradeType) ||
			info.Get("tokenAmount.decimals").Type != gjson.Number ||
			info.Get("tokenAmount.decimals").Int() != -int64(model.GetTradeDecimal(to.TradeType)) {
			return transfer{}
		}
		amount = info.Get("tokenAmount.amount").Str
	default:
		return transfer{}
	}
	value, err := strconv.ParseUint(amount, 10, 64)
	if err != nil || value == 0 {
		return transfer{}
	}
	return transfer{FromAddress: from.Address, RecvAddress: to.Address, TradeType: to.TradeType,
		Amount: decimal.NewFromBigInt(new(big.Int).SetUint64(value), model.GetTradeDecimal(to.TradeType))}
}

func parseSolanaTransfer(instr gjson.Result, accountKeys []string, tokenAccountMap map[string]solanaTokenOwner) transfer {
	accounts := instr.Get("accounts").Array()
	trans := transfer{}
	if len(accounts) < 3 { // from to singer，至少存在3个账户索引，如果是多签则 > 3

		return trans
	}

	data := base58.Decode(instr.Get("data").String())
	dLen := len(data)
	if dLen < 9 {

		return trans
	}

	isTransfer := data[0] == 3 && dLen == 9
	isTransferChecked := data[0] == 12 && dLen == 10
	if !isTransfer && !isTransferChecked {

		return trans
	}

	var exp int32 = -6
	if isTransferChecked {
		exp = int32(data[9]) * -1
	}

	keyAt := func(index int64) (string, bool) {
		if index < 0 || index >= int64(len(accountKeys)) {
			return "", false
		}
		return accountKeys[index], true
	}

	fromKey, ok := keyAt(accounts[0].Int())
	if !ok {
		return trans
	}
	from, ok := tokenAccountMap[fromKey]
	if !ok {

		return trans
	}

	trans.FromAddress = from.Address
	recvAccount := accounts[1].Int()
	if isTransferChecked {
		recvAccount = accounts[2].Int()
	}
	recvKey, ok := keyAt(recvAccount)
	if !ok {
		return transfer{}
	}
	recv, ok := tokenAccountMap[recvKey]
	if !ok || from.TradeType != recv.TradeType || exp != model.GetTradeDecimal(recv.TradeType) {
		return transfer{}
	}
	if isTransferChecked {
		mint, ok := keyAt(accounts[1].Int())
		if !ok || mint != model.GetTradeContract(recv.TradeType) {
			return transfer{}
		}
	}
	trans.RecvAddress = recv.Address

	buf := make([]byte, 8)
	copy(buf[:], data[1:9])
	number := binary.LittleEndian.Uint64(buf)
	b := new(big.Int)
	b.SetUint64(number)
	trans.TradeType = from.TradeType
	trans.Amount = decimal.NewFromBigInt(b, exp)

	return trans
}
