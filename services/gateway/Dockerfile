FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY packages/go /src/packages/go
COPY services/gateway /src/services/gateway
WORKDIR /src/services/gateway
RUN go mod tidy && CGO_ENABLED=0 go build -o /out/gateway ./cmd/gateway

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/gateway /usr/local/bin/gateway
ENV RIPPLEOPS_LOG_FORMAT=json GATEWAY_HTTP_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/gateway"]
