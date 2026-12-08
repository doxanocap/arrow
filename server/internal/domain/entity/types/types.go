package types

import "errors"

type Delivery string

const (
	DeliveryQueued Delivery = "queued"
	DeliveryRejected Delivery = "rejected"
	DeliveryUnknown Delivery = "unknown"
)

func (d Delivery) ToError() error {
	switch d {
	case DeliveryRejected:
		return errors.New("delivery_rejected")
	case DeliveryUnknown:
		return errors.New("delivery_unknown")
	default:
		return errors.New("send_failed")
	}
}
