// Package tools implements the Gemini Live function-calling surface (voice agent pillar).
package tools

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rippleops/rippleops/server/internal/logging"
	"github.com/rippleops/rippleops/server/internal/relate"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// Names frozen for hackathon MVP (see docs/PRD_ALIGNMENT.md).
const (
	SearchKnowledge    = "search_knowledge"
	CheckInventory     = "check_inventory"
	ProposeAction      = "propose_action"
	ConfirmAndExecute  = "confirm_and_execute"
	GetRelationships   = "get_relationships" // optional
)

// Gateway routes voice-agent tool calls into Relate and action adapters.
type Gateway struct {
	Store *relate.Store
	Log   *slog.Logger
}

// Dispatch runs a named tool with full trace/log correlation.
func (g *Gateway) Dispatch(ctx context.Context, name string, args map[string]any) (any, error) {
	ctx, span := otel.Tracer("rippleops/tools").Start(ctx, "tools.Dispatch/"+name)
	defer span.End()
	span.SetAttributes(attribute.String("tool.name", name))

	log := logging.WithTrace(ctx, g.Log)
	log.Info("voice tool call", "tool", name)

	switch name {
	case SearchKnowledge:
		return g.searchKnowledge(ctx, args)
	case CheckInventory:
		return g.checkInventory(ctx, args)
	case ProposeAction:
		return map[string]any{"status": "preview", "side_effect": false}, nil
	case ConfirmAndExecute:
		return map[string]any{"status": "stub", "requires": "action adapter"}, nil
	case GetRelationships:
		return map[string]any{"status": "stub"}, nil
	default:
		err := fmt.Errorf("unknown tool: %s", name)
		log.Error("tool rejected", "error", err)
		return nil, err
	}
}

func (g *Gateway) searchKnowledge(ctx context.Context, args map[string]any) (any, error) {
	topK := 10
	if v, ok := args["top_k"].(float64); ok {
		topK = int(v)
	}
	// Embedding is produced upstream by the voice/session layer.
	bundle, err := g.Store.HybridSearch(ctx, nil, topK)
	if err != nil {
		return nil, err
	}
	return bundle, nil
}

func (g *Gateway) checkInventory(ctx context.Context, args map[string]any) (any, error) {
	_, span := otel.Tracer("rippleops/tools").Start(ctx, "tools.check_inventory")
	defer span.End()
	log := logging.WithTrace(ctx, g.Log)
	part, _ := args["part_code"].(string)
	log.Info("check inventory", "part_code", part)
	// TODO: Cypher Part-[:STOCKED_IN]->Bin
	return map[string]any{"part_code": part, "qty": 0, "bin": "", "status": "stub"}, nil
}
