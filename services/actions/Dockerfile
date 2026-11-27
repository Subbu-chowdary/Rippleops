FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY packages/go /src/packages/go
COPY services/actions /src/services/actions
WORKDIR /src/services/actions
RUN go mod tidy && CGO_ENABLED=0 go build -o /out/actions ./cmd/actions

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/actions /usr/local/bin/actions
ENV RIPPLEOPS_LOG_FORMAT=json ACTIONS_HTTP_ADDR=:8082
EXPOSE 8082
ENTRYPOINT ["/usr/local/bin/actions"]
