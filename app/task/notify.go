package task

import (
	"context"
	"time"

	"smusdt/app/log"
	"smusdt/app/model"
	"smusdt/app/notifier"
	"smusdt/app/task/notify"
	"smusdt/app/utils"
)

func init() {
	Register(Task{Duration: time.Second * 3, Callback: notifyRetry})
	Register(Task{Duration: time.Second * 30, Callback: notifyRoll})
}

// notifyRetry 回调失败重试
func notifyRetry(context.Context) {
	tradeOrders, err := model.GetNotifyFailedTradeOrders()
	if err != nil {
		log.Task.Error("待回调订单获取失败", err)

		return
	}

	for _, order := range tradeOrders {
		next := utils.CalcNextNotifyTime(*order.ConfirmedAt, order.NotifyNum)
		if time.Now().Unix() >= next.Unix() {
			go notify.Handle(order)
		}
	}
}

func notifyRoll(context.Context) {
	orders, err := model.GetOrderByStatus(model.OrderStatusWaiting)
	if err != nil {
		log.Task.Error("待通知订单获取失败", err)
		return
	}
	for _, o := range orders {
		notify.Notify(o)
	}
}

// notifyOrderSuccess 统一触发订单成功后的回调与订单通知。
func notifyOrderSuccess(order model.Order) {
	if order.ApiType == model.OrderApiTypeAdmin {
		if err := order.MarkNotifyNotRequired(); err != nil {
			log.Task.Error("后台订单回调状态更新失败：", err)
		}
	} else {
		go notify.Handle(order)
	}
	go notifier.Success(order)
}
