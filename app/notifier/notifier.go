package notifier

import (
	"sync"

	"smusdt/app/model"
	"smusdt/app/utils"
)

const (
	ChannelNone     = "none"
	ChannelWechat   = "wechat"
	ChannelTelegram = "telegram"
)

type Notifier interface {
	Initialize(params string) error          // 初始化
	Success(o model.Order)                   // 交易成功通知
	NotifyFail(o model.Order, reason string) // 订单回调失败通知
	Welcome()                                // 程序启动时的欢迎信息
	Test() error                             // 测试通知是否成功
}

var notifierMap = make(map[string]Notifier)
var notifierMu sync.RWMutex
var confKeys = []model.ConfKey{
	model.NotifierChannel,
	model.NotifierParams,
}

func NewNotifier(channel, params string) (Notifier, error) {
	var key = utils.Md5String(channel + params)
	notifierMu.RLock()
	if n, ok := notifierMap[key]; ok {
		notifierMu.RUnlock()
		return n, nil
	}
	notifierMu.RUnlock()

	var notifier Notifier

	switch channel {
	case ChannelNone:
		notifier = &None{}
	case ChannelWechat:
		notifier = &Wechat{}
	case ChannelTelegram:
		notifier = &Telegram{}
	default:
		notifier = &None{}
	}

	err := notifier.Initialize(params)
	if err != nil {

		return nil, err
	}

	notifierMu.Lock()
	if existing, ok := notifierMap[key]; ok {
		notifierMu.Unlock()
		return existing, nil
	}
	notifierMap[key] = notifier
	notifierMu.Unlock()

	return notifier, nil
}

func getNotifier() (Notifier, error) {
	data := model.GetVs(confKeys)
	return NewNotifier(data[model.NotifierChannel], data[model.NotifierParams])
}

func Success(order model.Order) {
	notifier, err := getNotifier()
	if err != nil {
		return
	}
	go notifier.Success(order)
}

func NotifyFail(order model.Order, reason string) {
	notifier, err := getNotifier()
	if err != nil {
		return
	}
	go notifier.NotifyFail(order, reason)
}

func Welcome() {
	notifier, err := getNotifier()
	if err != nil {
		return
	}

	go notifier.Welcome()
}

func Test() error {
	notifier, err := getNotifier()
	if err != nil {
		return err
	}

	return notifier.Test()
}
