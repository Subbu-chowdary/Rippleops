.PHONY: accept help build dev stop restart status prod-up prod-down workers tidy test test-relate fast test-fast e2e e2e-edge demo demo-down demo-conflict live-check fetch-ffi seed inspect

help:
	@echo "RippleOps make targets:"
	@echo "  make demo         - Relate-backed stack in Docker + demo login (judge path)"
	@echo "  make demo-down    - stop the demo stack"
	@echo "  make live-check   - verify the real Gemini Live key/model (audio reply + tool call)"
	@echo "  make demo-conflict - add two sources that disagree, to demo the blocked work order"
	@echo "  make inspect      - Cypher over the committed Relate store (Q=\"...\" optional)"
	@echo "  make seed         - rebuild data/rippleops-store/demo from the demo plant graph"
	@echo "  make fetch-ffi    - download the Relate native library for this host"
	@echo "  make build        - compile services (Relate when FFI present)"
	@echo "  make test         - unit tests (memory + API + product flow)"
	@echo "  make test-relate  - + Relate integration tests"
	@echo "  make e2e          - smoke against running gateway (./dev.sh first)"
	@echo "  make e2e-edge     - mutation/spoof/clarify edge probes"
	@echo "  make fast         - build+run Rust fast-path (:8087)"
	@echo "  make test-fast    - Rust unit tests"
	@echo "  make dev          - local stack via .env.dev (few workers)"
	@echo "  make stop|restart|status"
	@echo "  make prod-up|prod-down  - compose via .env.production (more workers)"
	@echo "  make workers      - one-shot ingest"

demo:
	./scripts/demo.sh

demo-down:
	./scripts/demo.sh down

demo-conflict:
	./scripts/demo-conflict.sh

live-check:
	./scripts/live-check.sh

fetch-ffi:
	./scripts/fetch-relate-ffi.sh

seed:
	./scripts/seed-demo-store.sh

inspect:
	./scripts/inspect.sh $(Q)

build:
	./scripts/build.sh --all

test:
	./scripts/test.sh

test-relate:
	./scripts/test.sh --relate

dev:
	./dev.sh

stop:
	./scripts/stop.sh

restart:
	./scripts/restart.sh

status:
	./scripts/status.sh

prod-up:
	./prod.sh up

prod-down:
	./prod.sh down

workers:
	./scripts/workers.sh run

fast:
	cd packages/rust/rippleops-fast && cargo run --release

test-fast:
	cd packages/rust/rippleops-fast && cargo test

e2e:
	./scripts/e2e-smoke.sh

e2e-edge:
	./scripts/e2e-edge.sh

tidy:
	cd packages/go && go mod tidy
	cd services/graph && go mod tidy
	cd services/gateway && go mod tidy
	cd services/actions && go mod tidy
	cd services/voice && go mod tidy

accept:
	./scripts/accept.sh
