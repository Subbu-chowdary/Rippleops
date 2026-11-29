package graph

import "context"

// Store is the single-writer graph API used by the voice tool gateway.
type Store interface {
	Backend() string
	Path() string
	Close(ctx context.Context) error
	Schema(ctx context.Context) (SchemaSummary, error)
	SeedDemo(ctx context.Context) error
	UpsertBatch(ctx context.Context, batch IngestBatch) error
	HybridSearch(ctx context.Context, query string, embedding []float32, topK int) (EvidenceBundle, error)
	CheckInventory(ctx context.Context, partCode string) (StockHit, error)
	CreateWorkOrder(ctx context.Context, wo WorkOrder) (WorkOrder, error)
	CaptureFix(ctx context.Context, machineCode, faultName, description, technician string) (Node, error)
	Lineage(ctx context.Context, seed, direction string, hops int) (LineageBundle, error)
	// Overview returns up to limit of the most connected entities, with the relationships among them.
	Overview(ctx context.Context, limit int) (OverviewBundle, error)
	// RelationshipSummary counts relationships by (source kind, type, target kind) over the whole graph. Chunks are excluded;
	// a document is linked to the kinds its chunks mention with the derived type MENTIONS.
	RelationshipSummary(ctx context.Context) ([]RelationshipGroup, error)
}
