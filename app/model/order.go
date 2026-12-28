package model

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/spf13/cast"
	"gorm.io/gorm"
	"smusdt/app/conf"
	"smusdt/app/log"
	"smusdt/app/utils"
)

const (
	OrderNotifyStateSucc = 1 // 回调成功
	OrderNotifyStateFail = 0 // 回调失败

	OrderStatusWaiting    = 1 // 等待支付
	OrderStatusSuccess    = 2 // 交易确认成功
	OrderStatusExpired    = 3 // 订单过期
	OrderStatusCanceled   = 4 // 订单取消
	OrderStatusConfirming = 5 // 等待交易确认
	OrderStatusFailed     = 6 // 交易确认失败

	notifyClaimDuration = 30 * time.Second

	BscBnb      TradeType = "bsc.bnb"
	EthereumEth TradeType = "ethereum.eth"
	TronTrx     TradeType = "tron.trx"
	TonGram     TradeType = "ton.gram"

	UsdtTrc20    TradeType = "usdt.trc20"
	UsdcTrc20    TradeType = "usdc.trc20"
	UsdtPolygon  TradeType = "usdt.polygon"
	UsdcPolygon  TradeType = "usdc.polygon"
	UsdtArbitrum TradeType = "usdt.arbitrum"
	UsdcArbitrum TradeType = "usdc.arbitrum"
	UsdtErc20    TradeType = "usdt.erc20"
	UsdcErc20    TradeType = "usdc.erc20"
	UsdtBep20    TradeType = "usdt.bep20"
	UsdcBep20    TradeType = "usdc.bep20"
	UsdtSolana   TradeType = "usdt.solana"
	UsdcSolana   TradeType = "usdc.solana"
	UsdtAptos    TradeType = "usdt.aptos"
	UsdcAptos    TradeType = "usdc.aptos"
	UsdtPlasma   TradeType = "usdt.plasma"
	UsdtTon      TradeType = "usdt.ton"
	UsdtBinance  TradeType = "usdt.binance"
	UsdtOKX      TradeType = "usdt.okx"
	UsdcBinance  TradeType = "usdc.binance"
	UsdcOKX      TradeType = "usdc.okx"
)

var ErrOrderNoLongerReceivable = errors.New("订单已不再接收交易")

const (
	OrderApiTypeSmusdt      = "smusdt"
	OrderApiTypeSmusdtOrder = "smusdt_order"
	OrderApiTypeEpay        = "epay"  // 彩虹易支付
	OrderApiTypeAdmin       = "admin" // 管理后台
)

type Order struct {
	Id
	OrderId           string     `gorm:"column:order_id;type:varchar(128);not null;index;comment:商户ID" json:"order_id"`
	TradeId           string     `gorm:"column:trade_id;type:varchar(128);not null;uniqueIndex;comment:本地ID" json:"trade_id"`
	TradeType         TradeType  `gorm:"column:trade_type;type:varchar(20);not null;index;comment:交易类型" json:"trade_type"`
	Fiat              Fiat       `gorm:"column:fiat;type:varchar(16);not null;index;default:CNY;comment:法定货币" json:"fiat"`
	Crypto            Crypto     `gorm:"column:crypto;type:varchar(16);not null;index;default:USDT;comment:加密货币" json:"crypto"`
	CurrencyLimit     string     `gorm:"column:currency_limit;type:varchar(255);not null;default:'';comment:限定币种" json:"currency_limit"`
	Rate              string     `gorm:"column:rate;type:varchar(10);not null;comment:交易汇率" json:"rate"`
	Amount            string     `gorm:"column:amount;type:varchar(32);not null;default:0.00;comment:交易数额" json:"amount"`
	Money             string     `gorm:"column:money;type:varchar(32);not null;default:0.00;comment:交易金额" json:"money"`
	Address           string     `gorm:"column:address;type:varchar(128);index;not null;comment:收款地址" json:"address"`
	FromAddress       string     `gorm:"column:from_address;type:varchar(128);not null;default:'';comment:支付地址" json:"from_address"`
	MatchAddress      string     `gorm:"column:match_address;type:varchar(128);not null;default:'';comment:校验地址" json:"match_address"`
	AddressLocked     bool       `gorm:"column:address_locked;not null;default:false;comment:地址锁定 1:独占 0:共享" json:"address_locked"`
	Status            int        `gorm:"column:status;not null;default:1;index;index:idx_order_notify_retry,priority:1;comment:交易状态" json:"status"`
	Name              string     `gorm:"column:name;type:varchar(64);not null;default:'';comment:商品名称" json:"name"`
	ApiType           string     `gorm:"column:api_type;type:varchar(20);not null;default:'smusdt';comment:API类型" json:"api_type"`
	ReturnUrl         string     `gorm:"column:return_url;type:text;not null;default:'';comment:同步地址" json:"return_url"`
	NotifyUrl         string     `gorm:"column:notify_url;type:text;not null;default:'';comment:异步地址" json:"notify_url"`
	NotifyNum         int        `gorm:"column:notify_num;not null;default:0;index:idx_order_notify_retry,priority:3;comment:回调次数" json:"notify_num"`
	NotifyState       int        `gorm:"column:notify_state;not null;default:0;index:idx_order_notify_retry,priority:2;comment:回调状态 1：成功 0：失败" json:"notify_state"`
	NotifyClaimToken  string     `gorm:"column:notify_claim_token;type:varchar(64);not null;default:'';comment:回调领取令牌" json:"-"`
	NotifyClaimUntil  *time.Time `gorm:"column:notify_claim_until;index:idx_order_notify_claim_until;comment:回调领取截止时间" json:"-"`
	RefHash           string     `gorm:"column:ref_hash;type:varchar(128);not null;default:'';index;comment:交易哈希" json:"ref_hash"`
	RefBlockNum       int        `gorm:"column:ref_block_num;not null;default:0;comment:区块索引" json:"ref_block_num"`
	ExpiredAt         time.Time  `gorm:"column:expired_at;not null;comment:失效时间" json:"expired_at"`
	ConfirmedAt       *time.Time `gorm:"column:confirmed_at;not null;comment:交易确认时间" json:"confirmed_at"`
	ClientFingerprint string     `gorm:"column:client_fingerprint;type:varchar(64);not null;default:'';comment:'客户端指纹'" json:"-"`
	AutoTimeAt
}

type MethodItem struct {
	Amount          string `json:"amount"`
	ActualAmount    string `json:"actual_amount"`
	Fiat            string `json:"fiat"`
	ExchangeRate    string `json:"exchange_rate"`
	Currency        string `json:"currency"`
	Network         string `json:"network"`
	TokenNetName    string `json:"token_net_name"`
	TokenCustomName string `json:"token_custom_name"`
	IsPopular       bool   `json:"is_popular"`
	PaymentKind     string `json:"payment_kind"`
	Provider        string `json:"provider"`
	ReceiverLabel   string `json:"receiver_label"`
}

func (o *Order) SetCanceled() error {
	result := Db.Model(&Order{}).
		Where("id = ? AND status = ?", o.ID, OrderStatusWaiting).
		Update("status", OrderStatusCanceled)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("订单 %d 已不再处于待支付状态", o.ID)
	}

	o.Status = OrderStatusCanceled
	return nil
}

// CanReselectPayment 判断订单是否支持重选交易类型
func (o *Order) CanReselectPayment() bool {
	if o.Status != OrderStatusWaiting {
		return false
	}

	if o.ApiType != OrderApiTypeSmusdtOrder && o.ApiType != OrderApiTypeAdmin {
		return false
	}
	if IsExchangeTradeType(o.TradeType) {
		return false
	}

	return true
}

func (o *Order) FingerprintBound() bool {
	return o.ClientFingerprint != ""
}

func (o *Order) MatchFingerprint(fingerprint string) bool {
	return !o.FingerprintBound() || o.ClientFingerprint == fingerprint
}

func (o *Order) SetExpired() error {
	result := Db.Model(&Order{}).
		Where("id = ? AND status = ?", o.ID, OrderStatusWaiting).
		Update("status", OrderStatusExpired)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("订单 %d 已不再处于待支付状态", o.ID)
	}
	o.Status = OrderStatusExpired
	return nil
}

func (o *Order) SetSuccess() error {
	result := Db.Model(&Order{}).
		Where("id = ? AND status = ? AND ref_hash = ?", o.ID, OrderStatusConfirming, o.RefHash).
		Update("status", OrderStatusSuccess)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("订单 %d 未处于交易确认状态：%s", o.ID, o.RefHash)
	}
	o.Status = OrderStatusSuccess
	return nil
}

func (o *Order) SetFailed() error {
	result := Db.Model(&Order{}).
		Where("id = ? AND status = ? AND ref_hash = ?", o.ID, OrderStatusConfirming, o.RefHash).
		Update("status", OrderStatusFailed)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("订单 %d 未处于交易确认状态：%s", o.ID, o.RefHash)
	}
	o.Status = OrderStatusFailed
	return nil
}

func (o *Order) MarkConfirming(blockNum int, from, hash string, at time.Time, amount decimal.Decimal) error {
	return o.applyChainPayment(blockNum, from, hash, at, amount, OrderStatusConfirming)
}

func (o *Order) CompleteChainPayment(blockNum int, from, hash string, at time.Time, amount decimal.Decimal) error {
	return o.applyChainPayment(blockNum, from, hash, at, amount, OrderStatusSuccess)
}

func (o *Order) applyChainPayment(blockNum int, from, hash string, at time.Time, amount decimal.Decimal, status int) error {
	network, ok := paymentNetworkForTradeType(o.TradeType)
	if !ok {
		return fmt.Errorf("不支持的交易类型：%s", o.TradeType)
	}
	hash = NormalizePaymentTransactionReference(network, hash)
	if hash == "" {
		return ErrPaymentTransactionInvalid
	}
	if o.Status == OrderStatusConfirming && NormalizePaymentTransactionReference(network, o.RefHash) != hash {
		return ErrPaymentTransactionAlreadyClaimed
	}

	updates := map[string]interface{}{
		"from_address":  from,
		"confirmed_at":  at,
		"ref_hash":      hash,
		"ref_block_num": blockNum,
		"status":        status,
	}
	if o.AddressLocked {
		rate, err := decimal.NewFromString(o.Rate)
		if err != nil {
			return err
		}
		updates["amount"] = amount.String()
		updates["money"] = rate.Mul(amount).String()
	}

	if err := Db.Transaction(func(tx *gorm.DB) error {
		if err := ClaimPaymentTransactionTx(tx, o, network, hash); err != nil {
			return err
		}

		query := tx.Model(&Order{}).
			Where("id = ?", o.ID).
			Where("(status IN (?) OR (status = ? AND ref_hash = ?))", []uint8{OrderStatusWaiting, OrderStatusExpired}, OrderStatusConfirming, o.RefHash).
			Where("trade_type = ? AND address = ? AND match_address = ? AND address_locked = ? AND rate = ?", o.TradeType, o.Address, o.MatchAddress, o.AddressLocked, o.Rate).
			Where("created_at < ? AND expired_at > ?", at, at)
		if !o.AddressLocked {
			query = query.Where("amount = ?", o.Amount)
		}

		result := query.Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("%w：%d %s", ErrOrderNoLongerReceivable, o.ID, hash)
		}
		return nil
	}); err != nil {
		return err
	}

	o.FromAddress = from
	o.ConfirmedAt = &at
	o.RefHash = hash
	o.RefBlockNum = blockNum
	o.Status = status
	if o.AddressLocked {
		o.Amount = amount.String()
		rate, _ := decimal.NewFromString(o.Rate)
		o.Money = rate.Mul(amount).String()
	}
	return nil
}

func (o *Order) ClaimNotify(force bool) (Order, error) {
	claimToken, err := utils.GenerateTradeId()
	if err != nil {
		return Order{}, fmt.Errorf("生成回调领取令牌失败：%w", err)
	}

	now := time.Now()
	claimUntil := now.Add(notifyClaimDuration)
	query := Db.Model(&Order{}).
		Where("id = ? AND status = ?", o.ID, OrderStatusSuccess).
		Where("notify_claim_until IS NULL OR notify_claim_until < ?", now)
	if !force {
		maxRetry := cast.ToInt(GetC(NotifyMaxRetry))
		if maxRetry <= 0 {
			maxRetry = cast.ToInt(defaultConf[NotifyMaxRetry])
		}
		query = query.
			Where("notify_state = ?", OrderNotifyStateFail).
			Where("notify_num <= ?", maxRetry)
	}

	result := query.Updates(map[string]any{
		"notify_claim_token": claimToken,
		"notify_claim_until": claimUntil,
		"notify_num":         gorm.Expr("notify_num + 1"),
	})
	if result.Error != nil {
		return Order{}, result.Error
	}
	if result.RowsAffected != 1 {
		return Order{}, fmt.Errorf("订单 %d 的回调已被领取或不符合条件", o.ID)
	}

	var claimed Order
	if err := Db.First(&claimed, o.ID).Error; err != nil {
		return Order{}, err
	}
	*o = claimed
	return claimed, nil
}

func (o *Order) CompleteNotify(success bool) error {
	updates := map[string]any{
		"notify_claim_token": "",
		"notify_claim_until": nil,
	}
	if success {
		updates["notify_state"] = OrderNotifyStateSucc
	}

	result := Db.Model(&Order{}).
		Where("id = ? AND notify_claim_token = ?", o.ID, o.NotifyClaimToken).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("订单 %d 的回调领取权已失效", o.ID)
	}

	o.NotifyClaimToken = ""
	o.NotifyClaimUntil = nil
	if success {
		o.NotifyState = OrderNotifyStateSucc
	}
	return nil
}

// MarkNotifyNotRequired marks an internal admin order as completed without a merchant callback.
func (o *Order) MarkNotifyNotRequired() error {
	if o.ApiType != OrderApiTypeAdmin {
		return fmt.Errorf("订单不属于后台自建订单")
	}

	result := Db.Model(&Order{}).
		Where("id = ? AND api_type = ?", o.ID, OrderApiTypeAdmin).
		Updates(map[string]any{
			"notify_state":       OrderNotifyStateSucc,
			"notify_claim_token": "",
			"notify_claim_until": nil,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("订单 %d 不存在或已不是后台自建订单", o.ID)
	}

	o.NotifyState = OrderNotifyStateSucc
	o.NotifyClaimToken = ""
	o.NotifyClaimUntil = nil
	return nil
}

func (o *Order) GetStatusLabel() string {
	label := "⚪️未知状态"
	switch o.Status {
	case OrderStatusSuccess:
		label = "🟢收款成功"
	case OrderStatusConfirming:
		label = "🔵等待确认"
	case OrderStatusFailed:
		label = "🔴确认失败"
	case OrderStatusExpired:
		label = "🔴交易过期"
	case OrderStatusWaiting:
		label = "🟡等待支付"
	case OrderStatusCanceled:
		label = "⚪️订单取消"
	}

	return label
}

func (o *Order) GetStatusEmoji() string {
	label := "⚪️"
	switch o.Status {
	case OrderStatusSuccess:
		label = "🟢"
	case OrderStatusConfirming:
		label = "🔵"
	case OrderStatusFailed, OrderStatusExpired:
		label = "🔴"
	case OrderStatusWaiting:
		label = "🟡"
	case OrderStatusCanceled:
		label = "⚪️"
	}

	return label
}

func (o *Order) GetTxUrl() string {
	if strings.TrimSpace(o.RefHash) == "" || o.RefHash == o.TradeId {
		return ""
	}
	return GetTxUrl(o.TradeType, o.RefHash)
}

func (o *Order) RedirectUrl() string {
	if !utils.IsAllowedHTTPSURL(o.ReturnUrl) {
		return ""
	}

	var redirect = o.ReturnUrl
	if o.Status == OrderStatusSuccess && o.ApiType == OrderApiTypeEpay {
		var err error
		redirect, err = utils.AppendURLQuery(redirect, o.BuildNotifyParams())
		if err != nil {
			return ""
		}
	}

	return redirect
}

func (o *Order) BuildNotifyParams() string {
	var signStr = utils.Md5String(fmt.Sprintf("money=%s&name=%s&out_trade_no=%s&pid=%s&trade_no=%s&trade_status=TRADE_SUCCESS&type=%s",
		cast.ToString(o.Money), o.Name, o.OrderId, conf.Pid, o.TradeId, o.TradeType) + AuthToken())
	var params = fmt.Sprintf("money=%s&name=%s&out_trade_no=%s&pid=%s&trade_no=%s&trade_status=TRADE_SUCCESS&type=%s",
		cast.ToString(o.Money), url.QueryEscape(o.Name), url.QueryEscape(o.OrderId), conf.Pid, o.TradeId, o.TradeType)

	return fmt.Sprintf("%s&sign=%s", params, signStr)
}

func (o *Order) GetMethods(crypto Crypto) []MethodItem {
	var items = make([]MethodItem, 0)
	if o.Status != OrderStatusWaiting {
		return items
	}
	if o.TradeType != "" && !o.CanReselectPayment() {
		return items
	}

	allTrades := GetAllTradeConfig()

	// 解析限定币种
	var whitelist = make(map[string]bool)
	var blacklist = make(map[string]bool)
	if o.CurrencyLimit != "" {
		for _, c := range strings.Split(o.CurrencyLimit, ",") {
			c = strings.TrimSpace(c)
			if strings.HasPrefix(c, "-") {
				blacklist[strings.ToUpper(strings.TrimPrefix(c, "-"))] = true
			} else {
				whitelist[strings.ToUpper(c)] = true
			}
		}
	}

	for tradeTypeStr, typeConf := range allTrades {
		if IsExchangeTradeType(TradeType(tradeTypeStr)) && !IsExchangeProviderEnabled(TradeType(tradeTypeStr)) {
			continue
		}
		// 如果指定了货币，则进行过滤
		if crypto != "" && typeConf.Crypto != crypto {
			continue
		}

		// Check blacklist
		if len(blacklist) > 0 && blacklist[string(typeConf.Crypto)] {
			continue
		}

		// Check whitelist
		if len(whitelist) > 0 && !whitelist[string(typeConf.Crypto)] {
			continue
		}

		// 检查是否有可用钱包
		count := len(GetAvailableWallets(TradeType(tradeTypeStr)))
		if count == 0 {
			continue
		}

		// 获取汇率配置的浮动语法
		syntax := GetK(ConfKey(fmt.Sprintf("rate_float_%s_%s", typeConf.Crypto, o.Fiat)))

		// 获取汇率
		rate, err := GetOrderRate(typeConf.Crypto, o.Fiat, syntax)
		if err != nil {
			log.Error(fmt.Sprintf("GetPaymentMethods: get order rate error: %s", err.Error()))
			continue
		}

		// 计算实际支付金额 (加密货币)
		// Money 是法币金额
		moneyDecimal, _ := decimal.NewFromString(o.Money)

		// 计算精度
		atom, precision := GetAtomicity(TradeType(tradeTypeStr))
		actualAmount := moneyDecimal.DivRound(rate, precision)
		if !moneyDecimal.IsZero() && actualAmount.LessThan(atom) {
			actualAmount = atom
		}

		items = append(items, MethodItem{
			Amount:          o.Money,
			ActualAmount:    actualAmount.String(),
			Fiat:            string(o.Fiat),
			ExchangeRate:    rate.String(),
			Currency:        string(typeConf.Crypto),
			Network:         string(typeConf.Network),
			TokenNetName:    typeConf.NetworkName,
			TokenCustomName: typeConf.NetworkName,
			IsPopular:       false,
			PaymentKind:     paymentKind(TradeType(tradeTypeStr)),
			Provider:        exchangeProvider(TradeType(tradeTypeStr)),
			ReceiverLabel:   receiverLabel(TradeType(tradeTypeStr)),
		})
	}

	// Sort by Currency A-Z
	sort.Slice(items, func(i, j int) bool {
		if items[i].Currency != items[j].Currency {
			return items[i].Currency < items[j].Currency
		}
		return items[i].Network < items[j].Network
	})

	return items
}

func (o *Order) Network() any {
	type network struct {
		Alias         string  `json:"alias"`
		Name          string  `json:"name"`
		Crypto        Crypto  `json:"crypto"`
		Network       Network `json:"network"`
		PaymentKind   string  `json:"payment_kind"`
		Provider      string  `json:"provider"`
		ReceiverLabel string  `json:"receiver_label"`
	}

	var net = network{}
	info, ok := registry[o.TradeType]
	if !ok {
		return net
	}

	net.Name = info.NetworkName
	net.Alias = info.Alias
	net.Crypto = info.Crypto
	net.Network = info.Network
	net.PaymentKind = paymentKind(o.TradeType)
	net.Provider = exchangeProvider(o.TradeType)
	net.ReceiverLabel = receiverLabel(o.TradeType)

	return net
}

func (o *Order) TableName() string {
	return "sm_order"
}

func GetTradeOrder(tradeId string) (Order, bool) {
	var order Order
	res := Db.Where("trade_id = ?", tradeId).Limit(1).Find(&order)

	return order, res.RowsAffected > 0
}

func GetOrderByStatus(status int) ([]Order, error) {
	orders := make([]Order, 0)
	result := Db.Where("status = ?", status).Find(&orders)
	return orders, result.Error
}

func GetNotifyFailedTradeOrders() ([]Order, error) {
	var orders []Order
	maxRetry := cast.ToInt(GetC(NotifyMaxRetry))
	if maxRetry <= 0 {
		maxRetry = cast.ToInt(defaultConf[NotifyMaxRetry])
	}

	res := Db.Where("status = ?", OrderStatusSuccess).
		Where("api_type <> ?", OrderApiTypeAdmin).
		Where("notify_state = ?", OrderNotifyStateFail).
		Where("notify_num <= ?", maxRetry).
		Where("notify_claim_until IS NULL OR notify_claim_until < ?", time.Now()).
		Find(&orders)

	return orders, res.Error
}

// CalcTradeAmount 计算当前实际可用的交易金额
func CalcTradeAmount(wallets []Wallet, rate decimal.Decimal, p OrderParams) (Wallet, string, error) {
	if p.AddressLocked {
		return LockTradeAddress(wallets, p.TradeType)
	}

	var orders []Order
	lock := make(map[string]bool)
	lockedAddresses := make(map[string]bool)
	var result *gorm.DB
	lookback := time.Now().Add(GetLookbackHour())
	if IsExchangeTradeType(p.TradeType) {
		result = Db.Where("status in (?) and trade_type = ? and expired_at > ?", tradeAllocationStatuses(), p.TradeType, lookback).Find(&orders)
	} else {
		status := tradeAllocationStatuses()
		result = Db.Where("status in (?) and trade_type = ? and expired_at > ?", status, p.TradeType, lookback).Find(&orders)
	}
	if result.Error != nil {
		return Wallet{}, "", fmt.Errorf("load active orders: %w", result.Error)
	}
	for _, order := range orders {
		address := order.MatchAddress
		if address == "" {
			address = order.Address
		}
		if address == "" {
			continue
		}
		if order.AddressLocked {
			lockedAddresses[address] = true
			continue
		}
		lock[address+order.Amount] = true
	}

	atom, precision := GetAtomicity(p.TradeType)
	if rate.LessThanOrEqual(decimal.Zero) || precision <= 0 {
		return Wallet{}, "", errors.New(fmt.Sprintf("[%v - %v]支付精度配置异常，联系管理员处理！", atom, precision))
	}

	amount := p.Money.DivRound(rate, precision)
	if amount.LessThan(atom) { // 低于最小原子精度，从最小原子精度开始计算
		amount = atom
	}

	var i = 0
	var m = 100
	for {
		for _, w := range wallets {
			address := w.GetMatchAddr()
			if lockedAddresses[address] {
				continue
			}
			k := address + amount.String()
			if _, ok := lock[k]; ok {
				continue
			}

			return w, amount.String(), nil
		}

		// 已经被占用，每次递增一个原子精度
		amount = amount.Add(atom)
		if i++; i > m {
			return Wallet{}, "", errors.New("计算交易金额异常，联系管理员处理！")
		}
	}
}

// LockTradeAddress 检测交易地址，独占使用
func LockTradeAddress(wallets []Wallet, t TradeType) (Wallet, string, error) {
	zero := decimal.Zero.String()
	status := tradeAllocationStatuses()
	lookback := time.Now().Add(GetLookbackHour())
	for _, w := range wallets {
		var o Order
		address := w.GetMatchAddr()
		result := Db.Where("(match_address = ? or (match_address = '' and address = ?)) and status in (?) and trade_type = ? and expired_at > ?", address, address, status, t, lookback).Order("id desc").Limit(1).Find(&o)
		if result.Error != nil {
			return Wallet{}, zero, fmt.Errorf("load locked address orders: %w", result.Error)
		}
		if o.ID == 0 {
			return w, zero, nil
		}
	}

	return Wallet{}, zero, errors.New("暂无可用钱包地址")
}

func tradeAllocationStatuses() []int {
	return []int{OrderStatusWaiting, OrderStatusExpired, OrderStatusConfirming}
}

const MaxTradeTimeoutSeconds int64 = 86400

// ValidateTradeTimeout validates an explicit API timeout. A zero value keeps the configured default.
func ValidateTradeTimeout(sec, minimum int64) error {
	if sec <= 0 {
		return nil
	}
	if sec < minimum {
		return fmt.Errorf("订单超时时间不能少于 %d 秒", minimum)
	}
	if sec > MaxTradeTimeoutSeconds {
		return fmt.Errorf("订单超时时间不能超过 %d 秒", MaxTradeTimeoutSeconds)
	}
	return nil
}

// CalcTradeExpiredAt calculates an order expiry time. Explicit positive values are used as-is.
func CalcTradeExpiredAt(sec int64) time.Time {
	if sec > 0 {
		return time.Now().Add(time.Duration(sec) * time.Second)
	}

	return time.Now().Add(time.Duration(cast.ToUint64(GetK(PaymentTimeout))) * time.Second)
}

func ExpirationSeconds(at time.Time) uint64 {
	remaining := time.Until(at).Seconds()
	if remaining <= 0 {
		return 0
	}
	return uint64(math.Ceil(remaining))
}

func GetAtomicity(t TradeType) (decimal.Decimal, int32) {
	confKey, ok := GetTradeAtomKey(t)
	if !ok {
		confKey = "atom_usdt"
	}

	atom, _ := decimal.NewFromString(GetK(confKey))

	return atom, cast.ToInt32(math.Abs(float64(atom.Exponent())))
}

func (o *Order) PaymentKind() string {
	return paymentKind(o.TradeType)
}

func (o *Order) PaymentProvider() string {
	return exchangeProvider(o.TradeType)
}

func (o *Order) ReceiverLabel() string {
	return receiverLabel(o.TradeType)
}
