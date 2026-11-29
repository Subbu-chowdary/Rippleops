package connector

import (
	"context"
	"net/http"
)

// WebhookCapable is optional — CapWebhook means the adapter may implement this.
// Handlers must wake Fetch/ListChanges only; never advance the durable cursor.
type WebhookCapable interface {
	// VerifyWebhook checks signatures (HMAC / GitHub secret / Graph clientState).
	VerifyWebhook(r *http.Request, body []byte) error
	// HandleWebhook returns change events to enqueue; empty means ping/ack only.
	HandleWebhook(ctx context.Context, headers http.Header, body []byte) ([]ChangeEvent, error)
}
