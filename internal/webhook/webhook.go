package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/lucagerlich/substrate/internal/config"
)

// Event represents a webhook event payload.
type Event struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
	Time time.Time      `json:"time"`
}

// Dispatcher sends events to configured webhook endpoints.
type Dispatcher struct {
	endpoints []config.WebhookEndpoint
	client    *http.Client
}

// New creates a webhook dispatcher for the given endpoints.
func New(endpoints []config.WebhookEndpoint) *Dispatcher {
	return &Dispatcher{
		endpoints: endpoints,
		client:    &http.Client{Timeout: 10 * time.Second},
	}
}

// Dispatch sends an event to all endpoints that subscribe to the event type.
// It is fire-and-forget: errors are logged but don't propagate.
func (d *Dispatcher) Dispatch(ctx context.Context, event Event) {
	if event.Time.IsZero() {
		event.Time = time.Now()
	}

	body, err := json.Marshal(event)
	if err != nil {
		slog.Error("webhook: marshal event", "err", err)
		return
	}

	for _, ep := range d.endpoints {
		if !containsEvent(ep.Events, event.Type) {
			continue
		}
		go d.send(ctx, ep.URL, body)
	}
}

func (d *Dispatcher) send(ctx context.Context, url string, body []byte) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		slog.Error("webhook: create request", "url", url, "err", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		slog.Error("webhook: send", "url", url, "err", err)
		return
	}
	resp.Body.Close()

	if resp.StatusCode >= 400 {
		slog.Warn("webhook: non-success response", "url", url, "status", resp.StatusCode)
	}
}

func containsEvent(events []string, eventType string) bool {
	for _, e := range events {
		if e == eventType {
			return true
		}
	}
	return false
}
