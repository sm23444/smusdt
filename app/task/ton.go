package task

import (
	"encoding/hex"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tlb"
	tgo "github.com/xssnick/tonutils-go/ton"
	"smusdt/app/conf"
	"smusdt/app/model"
)

const tonOpInternalTransfer = uint32(0x178d4519)

// tonInboundMessage extracts the inbound internal message and ordinary description shared by both transfer parsers.
func tonInboundMessage(tx *tlb.Transaction) (*tlb.InternalMessage, tlb.TransactionDescriptionOrdinary, bool) {
	var description tlb.TransactionDescriptionOrdinary
	if tx.IO.In == nil {
		return nil, description, false
	}
	in, ok := tx.IO.In.Msg.(*tlb.InternalMessage)
	if !ok || in.Bounced || in.Body == nil {
		return nil, description, false
	}
	description, ok = tx.Description.(tlb.TransactionDescriptionOrdinary)
	if !ok {
		return nil, description, false
	}
	if description.BouncePhase != nil {
		if _, ok = description.BouncePhase.Phase.(tlb.BouncePhaseOk); ok {
			return nil, description, false
		}
	}

	return in, description, true
}

func tonAccountAddr(addr *address.Address) string {
	return addr.Bounce(false).String()
}

// https://github.com/ton-blockchain/TEPs/blob/63fc78718dd9930f3e106954ebec743c3ad07993/text/0074-jettons-standard.md?plain=1#L226
// https://github.com/ton-blockchain/token-contract/blob/1182ad99413242f09925d50e70ccb7e0e09f94d4/ft/jetton-wallet.fc#L43
func parseInternalTransfer(shard *tgo.BlockIDExt, tx *tlb.Transaction, blockNum uint32) (transfer, bool) {
	in, description, ok := tonInboundMessage(tx)
	if !ok {
		return transfer{}, false
	}
	s, err := in.Body.BeginParse()
	if err != nil || s.BitsLeft() < 32 {
		return transfer{}, false
	}
	v, err := s.LoadUInt(32)
	if err != nil || uint32(v) != tonOpInternalTransfer {
		return transfer{}, false
	}

	compute, ok := description.ComputePhase.Phase.(tlb.ComputePhaseVM)
	if !ok || !compute.Success {
		return transfer{}, false
	}

	if description.ActionPhase == nil || !description.ActionPhase.Success {
		return transfer{}, false
	}

	if err = s.SkipBits(64); err != nil {
		return transfer{}, false
	}
	amount, err := s.LoadBigCoins()
	if err != nil || amount.Sign() <= 0 {
		return transfer{}, false
	}
	fromOwner, err := s.LoadAddr()
	if err != nil {
		return transfer{}, false
	}
	if fromOwner.Type() != address.StdAddress {
		fromOwner = address.NewAddress(0, byte(fromOwner.Workchain()), fromOwner.Data())
	}

	toJetton := address.NewAddress(0, byte(shard.Workchain), tx.AccountAddr)

	return transfer{
		Network:     conf.Ton,
		TxHash:      hex.EncodeToString(tx.Hash),
		Amount:      decimal.NewFromBigInt(amount, conf.UsdtTonDecimals),
		FromAddress: tonAccountAddr(fromOwner),
		RecvAddress: tonAccountAddr(toJetton),
		Timestamp:   time.Unix(int64(tx.Now), 0),
		TradeType:   model.UsdtTon,
		BlockNum:    int(blockNum),
	}, true
}

func parseTonTransfer(tx *tlb.Transaction, blockNum uint32) (transfer, bool) {
	msg, _, ok := tonInboundMessage(tx)
	if !ok {
		return transfer{}, false
	}
	if msg.Amount.Nano().Sign() <= 0 || msg.Body.BitsSize() != 0 {
		return transfer{}, false
	}

	return transfer{
		Network:     conf.Ton,
		TxHash:      hex.EncodeToString(tx.Hash),
		FromAddress: tonAccountAddr(msg.SrcAddr),
		RecvAddress: tonAccountAddr(msg.DstAddr),
		Timestamp:   time.Unix(int64(tx.Now), 0),
		Amount:      decimal.NewFromBigInt(msg.Amount.Nano(), conf.TonTonDecimals),
		TradeType:   model.TonGram,
		BlockNum:    int(blockNum),
	}, true
}
