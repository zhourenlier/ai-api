package messaging

import (
	"encoding/json"
	"fmt"
	"time"
)

const eventsExchange = "project.events"

// Event is the stable envelope exchanged through RabbitMQ.
type Event struct {
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	Version       int             `json:"version"`
	OccurredAt    time.Time       `json:"occurredAt"`
	CorrelationID string          `json:"correlationId"`
	Payload       json.RawMessage `json:"payload"`
}

// Validate rejects events that cannot be traced or dispatched reliably.
func (event Event) Validate() error {
	if event.ID == "" || event.Type == "" || event.Version <= 0 || event.OccurredAt.IsZero() {
		return fmt.Errorf("event id, type, positive version, and occurredAt are required")
	}
	return nil
}
