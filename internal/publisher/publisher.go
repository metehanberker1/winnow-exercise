package publisher

import (
	"encoding/json"
	"fmt"
	"os"
)

// Publisher interface handles sending notifications
type Publisher interface {
	PublishEvent(action, key string) error
}

// DummyPublisher writes MQTT events to stdout
type DummyPublisher struct{}

// NewDummyPublisher creates a new DummyPublisher
func NewDummyPublisher() *DummyPublisher {
	return &DummyPublisher{}
}

// PublishEvent writes the event in JSON format to stdout
func (p *DummyPublisher) PublishEvent(action, key string) error {
	event := map[string]string{
		"action": action,
		"key":    key,
	}

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	fmt.Fprintf(os.Stdout, "Publishing %s\n", string(data))
	return nil
}
