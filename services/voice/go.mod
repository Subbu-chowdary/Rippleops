module github.com/rippleops/rippleops/services/voice

go 1.22

require (
	github.com/gorilla/websocket v1.5.3
	github.com/rippleops/rippleops/packages/go v0.0.0
)

require (
	go.opentelemetry.io/otel v1.32.0 // indirect
	go.opentelemetry.io/otel/trace v1.32.0 // indirect
)

replace github.com/rippleops/rippleops/packages/go => ../../packages/go
