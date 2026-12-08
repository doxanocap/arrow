package entity

import "github.com/doxanocap/arrow/server/internal/domain/entity/types"

// DeliveryResult is the transport outcome, not a stored aggregate.
type DeliveryResult struct {
	Status types.Delivery
	Code string
}
