package task

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"github.com/smallnest/chanx"
	"smusdt/app/log"
	"smusdt/app/model"
	"smusdt/app/task/notify"
)

type transfer struct {
	Network     string          `json:"network"`
	TxHash      string          `json:"tx_hash"`
	Amount      decimal.Decimal `json:"amount"`
	FromAddress string          `json:"from_address"`
	RecvAddress string          `json:"recv_address"`
	Timestamp   time.Time       `json:"timestamp"`
	TradeType   model.TradeType `json:"trade_type"`
	BlockNum    int             `json:"block_num"`
	Final       bool            `json:"final"`
	Source      string          `json:"source"`
	SourceID    string          `json:"source_id"`
}

var transferQueue = chanx.NewUnboundedChan[[]transfer](context.Background(), 30) // 交易转账队列

const batchInterval = time.Second * 1       // 批处理缓解数据库读取压力
const orderCheckInterval = time.Second * 10 // 订单过期检查间隔

func init() {
	Register(Task{Callback: orderTransferHandle})
}

func orderTransferHandle(ctx context.Context) {
	var batch = make([]transfer, 0, 1000)
	var lastCheckTime = time.Now()
	ticker := time.NewTicker(batchInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case transfers, ok := <-transferQueue.Out:
			if !ok {
				return
			}
			batch = append(batch, transfers...)
		case <-ticker.C:
			// 每10秒强制检查一次过期订单，即使没有交易，防止无交易时订单不过期
			var shouldCheck = time.Since(lastCheckTime) >= orderCheckInterval
			if shouldCheck {
				lastCheckTime = time.Now()
			}

			if len(batch) == 0 {
				if shouldCheck {
					expireWaitingOrders()
				}

				continue
			}

			var retry = make([]transfer, 0)
			orders, err := getReceivableOrders(batch)
			if err != nil {
				log.Task.Warn("load receivable orders failed:", err)
				continue
			}

			for _, t := range batch {
				// 判断数额是否在允许范围内
				if t.Source == "" || t.SourceID == "" || !model.IsExchangeTradeType(t.TradeType) || !model.IsAmountValid(t.TradeType, t.Amount) {
					continue
				}

				key := fmt.Sprintf("%s%s", t.RecvAddress, t.TradeType)
				orderList, ok := orders[key]
				if !ok {
					finishUnmatchedExchangeTransfer(t, &retry, false)
					continue
				}

				var matched bool

				var exchangeOrderFound bool
				for i, o := range orderList {
					if !orderTransferMatch(o, t) {
						continue
					}

					exchangeOrderFound = true
					if !t.Final {
						log.Task.Warn("exchange transaction is not final: ", t.Source, "/", t.SourceID)
						continue
					}
					if err := model.CompleteExchangeTransaction(&o, t.Source, t.SourceID, t.BlockNum, t.FromAddress, t.Timestamp, t.Amount); err != nil {
						log.Task.Warn("complete exchange transaction failed:", err)
						retry = append(retry, t)
						break
					}
					notifyOrderSuccess(o)
					// 从内存 map 中移除已匹配订单，防止同批次其他 transfer 重复匹配
					orders[key] = append(orderList[:i], orderList[i+1:]...)
					matched = true
					break
				}

				if !matched {
					finishUnmatchedExchangeTransfer(t, &retry, exchangeOrderFound)
				}
			}

			if len(retry) > 0 {
				transferQueue.In <- retry
			}

			batch = batch[:0]

			if shouldCheck {
				expireWaitingOrders()
			}
		}
	}
}

func finishUnmatchedExchangeTransfer(t transfer, retry *[]transfer, orderFound bool) {
	if orderFound || t.Source == "" || t.SourceID == "" || !t.Final {
		return
	}
	if err := model.MarkExchangeTransactionUnmatched(t.Source, t.SourceID); err != nil {
		log.Task.Warn("mark exchange transaction unmatched failed:", err)
		*retry = append(*retry, t)
	}
}

func orderTransferMatch(o model.Order, t transfer) bool {
	if o.TradeType != t.TradeType || orderMatchAddress(o) != t.RecvAddress {
		return false
	}
	if !o.AddressLocked && !amountMatchForOrder(t.Amount, o.Amount, o.TradeType) {
		return false
	}
	if !o.CreatedAt.Before(t.Timestamp) || !o.ExpiredAt.After(t.Timestamp) {
		return false
	}

	return true
}

func amountMatchForOrder(amount decimal.Decimal, target string, tradeType model.TradeType) bool {
	if model.IsExchangeTradeType(tradeType) {
		expected, err := decimal.NewFromString(target)
		return err == nil && amount.Equal(expected)
	}
	return amountMatch(amount, target, string(tradeType))
}

func orderMatchAddress(o model.Order) string {
	if o.MatchAddress != "" {
		return o.MatchAddress
	}

	return o.Address
}

func receivableOrderStatuses() []int {
	return []int{model.OrderStatusWaiting, model.OrderStatusExpired, model.OrderStatusConfirming}
}

func getReceivableOrders(transfers []transfer) (map[string][]model.Order, error) {
	var orders []model.Order
	db := model.Db.Where("status in (?)", receivableOrderStatuses()).
		Order("created_at asc")
	if len(transfers) > 0 {
		startAt := transfers[0].Timestamp
		endAt := transfers[0].Timestamp
		tradeTypes := make([]model.TradeType, 0)
		seen := make(map[model.TradeType]struct{})
		for _, item := range transfers {
			if item.Timestamp.Before(startAt) {
				startAt = item.Timestamp
			}
			if item.Timestamp.After(endAt) {
				endAt = item.Timestamp
			}
			if _, exists := seen[item.TradeType]; !exists {
				seen[item.TradeType] = struct{}{}
				tradeTypes = append(tradeTypes, item.TradeType)
			}
		}
		db = db.Where("created_at < ? and expired_at > ?", endAt, startAt)
		if len(tradeTypes) > 0 {
			db = db.Where("trade_type in (?)", tradeTypes)
		}
	}
	if err := db.Find(&orders).Error; err != nil {
		return nil, err
	}

	data := make(map[string][]model.Order)
	for _, t := range orders {
		key := orderMatchAddress(t) + string(t.TradeType)
		data[key] = append(data[key], t)
	}

	return data, nil
}

func expireWaitingOrders() {
	orders, err := model.GetOrderByStatus(model.OrderStatusWaiting)
	if err != nil {
		log.Task.Warn("load waiting orders for expiration failed:", err)
		return
	}
	for _, t := range orders {
		if time.Now().Unix() < t.ExpiredAt.Unix() {
			continue
		}

		if err := t.SetExpired(); err != nil {
			log.Task.Warn("expireWaitingOrders SetExpired failed:", err)
			continue
		}
		notify.Notify(t)
	}
}

func amountMatch(amount decimal.Decimal, target, tradeType string) bool {
	mode := model.GetC(model.PaymentMatchMode)
	switch model.MatchMode(mode) {
	case model.Classic:
		return amount.String() == target
	case model.HasPrefix:
		t, err := decimal.NewFromString(target)
		if err != nil {
			log.Warn(err.Error())

			return false
		}

		_, precision := model.GetAtomicity(model.TradeType(tradeType))
		if p := abs(t.Exponent()); p > precision {
			precision = p
		}

		return amount.Truncate(precision).Equal(t)
	case model.RoundOff:
		t, err := decimal.NewFromString(target)
		if err != nil {
			log.Warn(err.Error())

			return false
		}

		_, precision := model.GetAtomicity(model.TradeType(tradeType)) // 标准精度
		precision2 := abs(t.Exponent())                                // 实际精度
		if precision2 != precision {
			precision = precision2
		}

		a := amount.Round(precision)
		t = t.Round(precision)

		return a.Equal(t)
	}

	return false
}

func abs(n int32) int32 {
	if n < 0 {
		return -n
	}
	return n
}
