package app

import (
	"testing"
	"time"

	"github.com/doxanocap/arrow/cli/internal/clients/engine"
	"github.com/doxanocap/arrow/cli/internal/clients/engine/types"
)

func TestWaitingReason(t *testing.T) {
	now := time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC)
	at := "2026-12-08T12:00:00Z"
	past := "2026-12-08T12:30:00Z"
	unknown, rejected := "unknown", "rejected"

	tests := []struct {
		name string
		msg  engine.Message
		want string
	}{
		{"incoming request not taken", engine.Message{To: "user", Type: types.MessageRequest}, "waits to be taken"},
		{"incoming request taken", engine.Message{To: "user", Type: types.MessageRequest, ReceivedAt: &at}, "waits for result"},
		{"incoming request answered", engine.Message{To: "user", Type: types.MessageRequest, ReceivedAt: &at, RespondedAt: &at}, ""},
		{"incoming response without ack", engine.Message{To: "user", Type: types.MessageResponse}, "waits for ACK"},
		{"incoming response acked", engine.Message{To: "user", Type: types.MessageResponse, AckAt: &at}, ""},
		{"incoming steer", engine.Message{To: "user", Type: types.MessageSteer, DeliveryState: &unknown}, ""},
		{"outgoing request past deadline", engine.Message{From: "user", To: "a", Type: types.MessageRequest, TimeoutAt: &past}, "overdue"},
		{"outgoing request with unknown delivery", engine.Message{From: "user", To: "a", Type: types.MessageRequest, DeliveryState: &unknown}, ""},
		{"outgoing acked response with unknown delivery", engine.Message{From: "user", To: "a", Type: types.MessageResponse, DeliveryState: &unknown, AckAt: &at}, ""},
		{"outgoing steer with unknown delivery", engine.Message{From: "user", To: "a", Type: types.MessageSteer, DeliveryState: &unknown}, ""},
		{"outgoing rejected request", engine.Message{From: "user", To: "a", Type: types.MessageRequest, DeliveryState: &rejected}, "delivery rejected"},
		{"outgoing rejected request taken anyway", engine.Message{From: "user", To: "a", Type: types.MessageRequest, DeliveryState: &rejected, ReceivedAt: &at}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := waitingReason(tt.msg, "user", now); got != tt.want {
				t.Fatalf("waitingReason() = %q, want %q", got, tt.want)
			}
		})
	}
}
