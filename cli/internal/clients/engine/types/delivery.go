package types

type Delivery string

const (
	DeliveryQueued   Delivery = "queued"
	DeliveryRejected Delivery = "rejected"
	DeliveryUnknown  Delivery = "unknown"
)
