package task

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	ChainScanner "github.com/GMWalletApp/ChainScanner"
	"github.com/btcsuite/btcd/btcutil/base58"
	"github.com/shopspring/decimal"
	"github.com/tidwall/gjson"
	"smusdt/app/conf"
	"smusdt/app/model"
)

const manualPaymentTimeout = 20 * time.Second

var (
	ErrManualPaymentInvalidOrder    = errors.New("manual payment order is invalid")
	ErrManualPaymentNotEligible     = errors.New("order is not eligible for manual payment recovery")
	ErrManualPaymentExchangeOrder   = errors.New("exchange orders do not support transaction hash submission")
	ErrManualPaymentNetworkDisabled = errors.New("order network is not configured")
	ErrManualPaymentInvalidTxID     = errors.New("invalid transaction id")
	ErrManualPaymentTxUsed          = errors.New("transaction id has already been used")
	ErrManualPaymentMismatch        = errors.New("transaction does not match the order")
)

type ManualPaymentResult struct {
	TradeID string `json:"trade_id"`
	TxHash  string `json:"tx_hash"`
	Status  int    `json:"status"`
}

// ManualPaymentVerification is a verified on-chain transfer returned by the
// ChainScanner lookup routes. It is intentionally separate from order
// mutation so review approval can verify first and claim atomically later.
type ManualPaymentVerification struct {
	Network     string
	TxHash      string
	Amount      decimal.Decimal
	FromAddress string
	RecvAddress string
	Timestamp   time.Time
	TradeType   model.TradeType
	BlockNum    int
}

type manualPaymentVerifier func(context.Context, *model.Order, string) (transfer, error)

func SubmitManualPayment(ctx context.Context, order *model.Order, txID string) (ManualPaymentResult, error) {
	return submitManualPaymentWithVerifiers(ctx, order, txID, nil)
}

// VerifyManualPayment validates a user-supplied on-chain transaction against
// the order without changing order or claim state.
func VerifyManualPayment(ctx context.Context, order *model.Order, txID string) (ManualPaymentVerification, error) {
	trans, err := verifyManualPaymentWithVerifiers(ctx, order, txID, nil)
	if err != nil {
		return ManualPaymentVerification{}, err
	}
	return ManualPaymentVerification{
		Network:     trans.Network,
		TxHash:      trans.TxHash,
		Amount:      trans.Amount,
		FromAddress: trans.FromAddress,
		RecvAddress: trans.RecvAddress,
		Timestamp:   trans.Timestamp,
		TradeType:   trans.TradeType,
		BlockNum:    trans.BlockNum,
	}, nil
}

func ManualPaymentAvailable(order *model.Order) bool {
	if order == nil || order.ID == 0 || order.TradeType == "" || order.CreatedAt == nil {
		return false
	}
	if model.IsExchangeTradeType(order.TradeType) {
		return false
	}
	if order.Status != model.OrderStatusWaiting && order.Status != model.OrderStatusExpired && order.Status != model.OrderStatusConfirming {
		return false
	}
	if order.Status == model.OrderStatusExpired && order.ExpiredAt.Before(time.Now().Add(model.GetLookbackHour())) {
		return false
	}
	trade, ok := model.GetTradeConfig(order.TradeType)
	if !ok {
		return false
	}
	if scannerService == nil {
		return false
	}
	_, supported := scannerNameForModelNetwork(trade.Network)
	return supported
}

func submitManualPaymentWithVerifiers(ctx context.Context, order *model.Order, txID string, verifiers map[model.Network]manualPaymentVerifier) (ManualPaymentResult, error) {
	var result ManualPaymentResult
	if order == nil || order.ID == 0 || order.CreatedAt == nil || order.TradeType == "" {
		return result, ErrManualPaymentInvalidOrder
	}
	if model.IsExchangeTradeType(order.TradeType) {
		return result, ErrManualPaymentExchangeOrder
	}
	if order.Status != model.OrderStatusWaiting && order.Status != model.OrderStatusExpired && order.Status != model.OrderStatusConfirming {
		return result, ErrManualPaymentNotEligible
	}
	if order.Status == model.OrderStatusExpired && order.ExpiredAt.Before(time.Now().Add(model.GetLookbackHour())) {
		return result, ErrManualPaymentNotEligible
	}

	trade, ok := model.GetTradeConfig(order.TradeType)
	if !ok {
		return result, ErrManualPaymentInvalidOrder
	}
	network := trade.Network
	if (verifiers == nil && !ManualPaymentAvailable(order)) || (verifiers != nil && verifiers[network] == nil) {
		return result, fmt.Errorf("%w: %s", ErrManualPaymentNetworkDisabled, network)
	}
	canonicalTxID, err := canonicalManualTransactionID(network, txID)
	if err != nil {
		return result, fmt.Errorf("%w: %v", ErrManualPaymentInvalidTxID, err)
	}
	caseInsensitive := manualTransactionIDCaseInsensitive(network)
	if order.Status == model.OrderStatusConfirming && model.NormalizeManualPaymentReference(order.RefHash, caseInsensitive) != canonicalTxID {
		return result, ErrManualPaymentNotEligible
	}
	used, err := model.ManualPaymentTransactionUsed(string(network), canonicalTxID, caseInsensitive, order.ID, order.TradeId)
	if err != nil {
		return result, err
	}
	if used {
		return result, ErrManualPaymentTxUsed
	}

	trans, err := verifyManualPaymentWithVerifiers(ctx, order, txID, verifiers)
	if err != nil {
		return result, err
	}

	if err = model.ClaimManualPayment(order, string(network), trans.TxHash, trans.BlockNum, trans.FromAddress, trans.Timestamp, trans.Amount, caseInsensitive); err != nil {
		if errors.Is(err, model.ErrManualPaymentAlreadyClaimed) {
			return result, ErrManualPaymentTxUsed
		}
		if errors.Is(err, model.ErrManualPaymentOrderChanged) {
			current, found := model.GetTradeOrder(order.TradeId)
			if found && current.Status == model.OrderStatusSuccess && model.NormalizeManualPaymentReference(current.RefHash, caseInsensitive) == trans.TxHash {
				return ManualPaymentResult{TradeID: current.TradeId, TxHash: current.RefHash, Status: current.Status}, nil
			}
			return result, ErrManualPaymentNotEligible
		}
		return result, err
	}

	notifyOrderSuccess(*order)
	return ManualPaymentResult{TradeID: order.TradeId, TxHash: order.RefHash, Status: order.Status}, nil
}

func verifyManualPaymentWithVerifiers(ctx context.Context, order *model.Order, txID string, verifiers map[model.Network]manualPaymentVerifier) (transfer, error) {
	if order == nil || order.ID == 0 || order.CreatedAt == nil || order.TradeType == "" {
		return transfer{}, ErrManualPaymentInvalidOrder
	}
	if model.IsExchangeTradeType(order.TradeType) {
		return transfer{}, ErrManualPaymentExchangeOrder
	}
	if order.Status != model.OrderStatusWaiting && order.Status != model.OrderStatusExpired && order.Status != model.OrderStatusConfirming {
		return transfer{}, ErrManualPaymentNotEligible
	}
	if order.Status == model.OrderStatusExpired && order.ExpiredAt.Before(time.Now().Add(model.GetLookbackHour())) {
		return transfer{}, ErrManualPaymentNotEligible
	}
	trade, ok := model.GetTradeConfig(order.TradeType)
	if !ok {
		return transfer{}, ErrManualPaymentInvalidOrder
	}
	network := trade.Network
	if (verifiers == nil && !ManualPaymentAvailable(order)) || (verifiers != nil && verifiers[network] == nil) {
		return transfer{}, fmt.Errorf("%w: %s", ErrManualPaymentNetworkDisabled, network)
	}
	canonicalTxID, err := canonicalManualTransactionID(network, txID)
	if err != nil {
		return transfer{}, fmt.Errorf("%w: %v", ErrManualPaymentInvalidTxID, err)
	}
	verifyCtx, cancel := context.WithTimeout(ctx, manualPaymentTimeout)
	defer cancel()
	var trans transfer
	var verifyErr error
	if verifiers == nil {
		trans, verifyErr = verifyManualChainScannerPayment(verifyCtx, order, canonicalTxID, strings.TrimSpace(txID))
	} else {
		trans, verifyErr = verifiers[network](verifyCtx, order, strings.TrimSpace(txID))
	}
	if verifyErr != nil {
		return transfer{}, verifyErr
	}
	if trans.Network != string(network) || trans.TradeType != order.TradeType ||
		model.NormalizeManualPaymentReference(trans.TxHash, manualTransactionIDCaseInsensitive(network)) != canonicalTxID ||
		trans.BlockNum <= 0 || trans.Amount.Sign() <= 0 || !orderTransferMatch(*order, trans) {
		return transfer{}, ErrManualPaymentMismatch
	}
	return trans, nil
}

func verifyManualChainScannerPayment(ctx context.Context, order *model.Order, txID, input string) (transfer, error) {
	trade, ok := model.GetTradeConfig(order.TradeType)
	if !ok {
		return transfer{}, ErrManualPaymentInvalidOrder
	}
	raw, err := ChainScannerLookup(ctx, trade.Network, txID)
	if err != nil {
		return transfer{}, fmt.Errorf("ChainScanner transaction lookup: %w", err)
	}
	activity, err := manualChainScannerActivity(trade.Network, txID, input, raw)
	if err != nil {
		return transfer{}, err
	}
	transfers, err := parseChainScannerActivity(activity)
	if err != nil {
		return transfer{}, err
	}
	return findManualOrderTransfer(order, transfers)
}

// Only convert evidence obtained from the managed lookup routes. In particular,
// getTransaction on Solana is finalized and the TON route returns a LiteServer proof.
func manualChainScannerActivity(network model.Network, txID, input string, raw json.RawMessage) (ChainScanner.Activity, error) {
	name, ok := scannerNameForModelNetwork(network)
	if !ok {
		return ChainScanner.Activity{}, ErrManualPaymentNetworkDisabled
	}
	activity := ChainScanner.Activity{Network: name, TxID: txID, Data: raw, Confirmations: 1}
	v := gjson.ParseBytes(raw)
	switch network {
	case conf.Ethereum, conf.Bsc, conf.Polygon, conf.Arbitrum, conf.Plasma:
		activity.Confirmations = v.Get("confirmations").Int()
		r := v.Get("receipt")
		activity.Height, _ = parseEVMQuantity(r.Get("blockNumber").Str)
		activity.TimeMS = v.Get("block_time").Int() * 1000
		// Validate reverted receipts too before retiring a queued transaction.
		// Only a successful receipt can produce a payment transfer.
		if ChainScanner.ValidateEVMActivity(activity) != nil {
			return activity, ErrManualPaymentMismatch
		}
	case conf.Tron:
		activity.Confirmations = v.Get("confirmations").Int()
		r := v.Get("receipt")
		if !strings.EqualFold(r.Get("id").Str, txID) {
			return activity, ErrManualPaymentMismatch
		}
		activity.Height = r.Get("blockNumber").Int()
		activity.TimeMS = r.Get("blockTimeStamp").Int()
	case conf.Solana:
		if !solanaTransactionSucceeded(v) || v.Get("transaction.signatures.0").Str != txID {
			return activity, ErrManualPaymentMismatch
		}
		activity.Height = v.Get("slot").Int()
		activity.TimeMS = v.Get("blockTime").Int() * 1000
	case conf.Aptos:
		if v.Get("type").Str != "user_transaction" || v.Get("success").Type != gjson.True ||
			!strings.EqualFold(v.Get("hash").Str, txID) {
			return activity, ErrManualPaymentMismatch
		}
		activity.Height = v.Get("version").Int()
		activity.TimeMS = v.Get("timestamp").Int() / 1000
	case conf.Ton:
		ref, err := parseManualTonTxRef(input)
		if err != nil || (ref.HasLT && ref.LT != v.Get("lt").Uint()) ||
			v.Get("transaction_boc").Str == "" || v.Get("block_root_hash").Str == "" {
			return activity, ErrManualPaymentMismatch
		}
		activity.Height = v.Get("mc_block_seqno").Int()
		activity.TimeMS = v.Get("now").Int() * 1000
	}
	if activity.Height <= 0 || activity.TimeMS <= 0 {
		return activity, errors.New("ChainScanner transaction has no confirmed block or block time")
	}
	if activity.Confirmations < chainScannerConfirmations(network) {
		return activity, errInsufficientDepth
	}
	return activity, nil
}

func canonicalManualTransactionID(network model.Network, input string) (string, error) {
	switch network {
	case conf.Tron:
		return normalizeHexTransactionID(input, false)
	case conf.Solana:
		input = strings.TrimSpace(input)
		if len(base58.Decode(input)) != 64 {
			return "", errors.New("invalid Solana transaction signature")
		}
		return input, nil
	case conf.Ton:
		ref, err := parseManualTonTxRef(input)
		if err != nil {
			return "", err
		}
		return ref.HashHex, nil
	case conf.Aptos:
		return normalizeHexTransactionID(input, true)
	default:
		return normalizeHexTransactionID(input, true)
	}
}

func normalizeHexTransactionID(input string, withPrefix bool) (string, error) {
	value := strings.TrimSpace(input)
	value = strings.TrimPrefix(strings.TrimPrefix(value, "0x"), "0X")
	if len(value) != 64 {
		return "", errors.New("transaction id must contain 64 hexadecimal characters")
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", errors.New("transaction id is not hexadecimal")
	}
	value = strings.ToLower(value)
	if withPrefix {
		value = "0x" + value
	}
	return value, nil
}

func manualTransactionIDCaseInsensitive(network model.Network) bool {
	return network != conf.Solana
}

func findManualOrderTransfer(order *model.Order, transfers []transfer) (transfer, error) {
	for _, trans := range transfers {
		if trans.Final && orderTransferMatch(*order, trans) {
			return trans, nil
		}
	}
	return transfer{}, ErrManualPaymentMismatch
}

type manualTonTxRef struct {
	LT      uint64
	HashHex string
	HasLT   bool
}

func parseManualTonTxRef(input string) (manualTonTxRef, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return manualTonTxRef{}, errors.New("transaction id is required")
	}
	if idx := strings.Index(raw, ":"); idx > 0 {
		lt, ok := new(big.Int).SetString(strings.TrimSpace(raw[:idx]), 10)
		if !ok || lt.Sign() <= 0 || !lt.IsUint64() {
			return manualTonTxRef{}, errors.New("invalid TON transaction logical time")
		}
		hash, err := normalizeHexTransactionID(raw[idx+1:], false)
		if err != nil {
			return manualTonTxRef{}, err
		}
		return manualTonTxRef{LT: lt.Uint64(), HashHex: hash, HasLT: true}, nil
	}
	hash, err := normalizeHexTransactionID(raw, false)
	if err != nil {
		return manualTonTxRef{}, err
	}
	return manualTonTxRef{HashHex: hash}, nil
}
