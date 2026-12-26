package notifier

import (
	"smusdt/app/model"
)

type Wechat struct{}

func (Wechat) Initialize(params string) error {
	return nil
}

func (Wechat) Success(order model.Order) {}

func (Wechat) NotifyFail(order model.Order, reason string) {}

func (Wechat) Welcome() {

}

func (Wechat) Test() error {
	return nil
}
