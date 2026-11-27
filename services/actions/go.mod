module github.com/rippleops/rippleops/services/actions

go 1.22

require github.com/rippleops/rippleops/packages/go v0.0.0

require (
	go.opentelemetry.io/otel v1.32.0 // indirect
	go.opentelemetry.io/otel/trace v1.32.0 // indirect
)

replace github.com/rippleops/rippleops/packages/go => ../../packages/go
