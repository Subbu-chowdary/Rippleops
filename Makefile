.PHONY: run server workers web ingest otel tidy

run: ## local reminder — prefer docker compose up for full stack
	@echo "Use: docker compose up --build"
	@echo "Pillars: Relate graph DB + Gemini Live voice agent"

server:
	cd server && go run ./cmd/rippleops

workers:
	cd workers && PYTHONPATH=. python -m rippleops_workers.ingest.pipeline

web:
	cd web && npm run dev

ingest:
	./scripts/ingest.sh

otel:
	docker compose up otel-collector jaeger

tidy:
	cd server && go mod tidy
