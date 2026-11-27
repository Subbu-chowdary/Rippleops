module github.com/rippleops/rippleops/services/auth

go 1.22

require (
	github.com/jackc/pgx/v5 v5.7.2
	github.com/rippleops/rippleops/packages/go v0.0.0
	golang.org/x/crypto v0.31.0
)

require (
	github.com/golang-jwt/jwt/v5 v5.2.1 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	go.opentelemetry.io/otel v1.32.0 // indirect
	go.opentelemetry.io/otel/trace v1.32.0 // indirect
	golang.org/x/sync v0.10.0 // indirect
	golang.org/x/text v0.21.0 // indirect
)

replace github.com/rippleops/rippleops/packages/go => ../../packages/go
