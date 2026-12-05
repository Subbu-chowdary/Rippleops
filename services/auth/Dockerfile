FROM golang:1.26-alpine AS build
WORKDIR /src
COPY packages/go ./packages/go
COPY services/auth ./services/auth
WORKDIR /src/services/auth
RUN go mod tidy && CGO_ENABLED=0 go build -o /auth ./cmd/auth

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /auth /app/auth
COPY services/auth/migrations /app/migrations
ENV AUTH_MIGRATIONS_PATH=/app/migrations/001_init.sql
EXPOSE 8085
CMD ["/app/auth"]
