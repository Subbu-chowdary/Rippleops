# Debian trixie, not bookworm: the prebuilt Relate library for x86-64 needs glibc 2.38 or newer (bookworm has 2.36),
# which showed up as "undefined reference to fmod@GLIBC_2.38" when linking on amd64.
FROM golang:1.24-trixie AS build
ARG RELATE_FFI_VERSION=v1.4.0
WORKDIR /src
# Relate native library (arm64 + amd64 Linux resolved by uname inside the build stage)
COPY scripts/fetch-relate-ffi.sh /src/scripts/fetch-relate-ffi.sh
RUN RELATE_FFI_VERSION=${RELATE_FFI_VERSION} /src/scripts/fetch-relate-ffi.sh
COPY packages/go /src/packages/go
COPY services/graph /src/services/graph
WORKDIR /src/services/graph
ENV CGO_ENABLED=1
ENV CGO_CFLAGS=-I/src/third_party/relate-ffi/include
ENV CGO_LDFLAGS="-L/src/third_party/relate-ffi -lrelate_ffi -Wl,-rpath,/opt/relate-ffi"
RUN go mod tidy && go build -tags relate -o /out/graph ./cmd/graph

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl && rm -rf /var/lib/apt/lists/*
COPY --from=build /src/third_party/relate-ffi /opt/relate-ffi
COPY --from=build /out/graph /usr/local/bin/graph
ENV RIPPLEOPS_LOG_FORMAT=json GRAPH_HTTP_ADDR=:8081 LD_LIBRARY_PATH=/opt/relate-ffi
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/graph"]
