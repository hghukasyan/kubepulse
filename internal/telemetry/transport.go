package telemetry

import (
	"context"

	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/pkg/model"
)

// Payload is the bounded telemetry object a transport may publish.
type Payload struct {
	Snapshot *model.AgentSnapshot
	Summary  *history.Export
}

// Transport publishes and retrieves node telemetry.
// ConfigMaps are the preview implementation. Future transports can implement
// this interface without changing collection or analysis.
type Transport interface {
	Publish(ctx context.Context, namespace, node string, payload Payload) error
	Fetch(ctx context.Context, namespace string) (Bundle, error)
}
