FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY packages/go /src/packages/go
COPY services/graph /src/services/graph
WORKDIR /src/services/graph
RUN go mod tidy && CGO_ENABLED=0 go build -o /out/graph ./cmd/graph

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/graph /usr/local/bin/graph
ENV RIPPLEOPS_LOG_FORMAT=json GRAPH_HTTP_ADDR=:8081
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/graph"]
