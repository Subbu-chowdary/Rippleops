.PHONY: help build dev stop restart status prod-up prod-down workers tidy test test-relate

help:
	@echo "RippleOps make targets:"
	@echo "  make build        - compile services (Relate when FFI present)"
	@echo "  make test         - unit tests (memory + API)"
	@echo "  make test-relate  - + Relate integration tests"
	@echo "  make dev          - start local microservices + web"
	@echo "  make stop|restart|status"
	@echo "  make prod-up|prod-down"
	@echo "  make workers      - one-shot ingest"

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

tidy:
	cd packages/go && go mod tidy
	cd services/graph && go mod tidy
	cd services/gateway && go mod tidy
	cd services/actions && go mod tidy
	cd services/voice && go mod tidy
