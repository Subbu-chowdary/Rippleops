module github.com/rippleops/rippleops/services/auth

go 1.26.0

toolchain go1.26.11

require (
	github.com/jackc/pgx/v5 v5.13.0
	github.com/rippleops/rippleops/packages/go v0.0.0
	golang.org/x/crypto v0.60.0
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/golang-jwt/jwt/v5 v5.4.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/rippleops/rippleops/packages/go => ../../packages/go
