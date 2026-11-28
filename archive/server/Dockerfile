FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download || true
COPY . .
RUN CGO_ENABLED=1 go build -o /out/rippleops ./cmd/rippleops

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/rippleops /usr/local/bin/rippleops
ENV RIPPLEOPS_LOG_FORMAT=json
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/rippleops"]
