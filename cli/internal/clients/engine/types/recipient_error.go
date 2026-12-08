package types

type RecipientError string

const (
	RecipientNotFound         RecipientError = "recipient_not_found"
	RecipientDeliveryRejected RecipientError = "delivery_rejected"
	RecipientReplyNotFound    RecipientError = "not found"
	RecipientReplyConflict    RecipientError = "conflict"
)
