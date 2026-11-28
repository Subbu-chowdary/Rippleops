// Package actions implements mock CMMS adapters (work order create after voice confirmation).
package actions

import (
	"context"
	"log/slog"

	"github.com/rippleops/rippleops/server/internal/logging"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// MockCMMS is the demo backend for confirm_and_execute.
type MockCMMS struct {
	Log *slog.Logger
}

// CreateWorkOrder writes an external WO then expects the caller to upsert graph ActionEvent.
func (m *MockCMMS) CreateWorkOrder(ctx context.Context, machine, assignee, due string, idempotencyKey string) (string, error) {
	ctx, span := otel.Tracer("rippleops/actions").Start(ctx, "actions.CreateWorkOrder")
	defer span.End()
	span.SetAttributes(
		attribute.String("wo.machine", machine),
		attribute.String("wo.assignee", assignee),
		attribute.String("idempotency_key", idempotencyKey),
	)

	log := logging.WithTrace(ctx, m.Log)
	log.Info("mock CMMS create work order",
		"machine", machine,
		"assignee", assignee,
		"due", due,
		"idempotency_key", idempotencyKey,
	)
	return "WO-STUB-0001", nil
}
