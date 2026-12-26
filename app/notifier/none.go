package notifier

import "smusdt/app/model"

type None struct{}

func (None) Initialize(params string) error {
	return nil
}

func (None) Success(order model.Order) {}

func (None) NotifyFail(order model.Order, reason string) {}

func (None) Welcome() {

}

func (None) Test() error {
	return nil
}
