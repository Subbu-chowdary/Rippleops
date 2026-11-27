FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY packages/go /src/packages/go
COPY services/voice /src/services/voice
WORKDIR /src/services/voice
RUN go mod tidy && CGO_ENABLED=0 go build -o /out/voice ./cmd/voice

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/voice /usr/local/bin/voice
ENV RIPPLEOPS_LOG_FORMAT=json VOICE_HTTP_ADDR=:8083
EXPOSE 8083
ENTRYPOINT ["/usr/local/bin/voice"]
